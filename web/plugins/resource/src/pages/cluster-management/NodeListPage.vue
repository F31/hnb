<script setup lang="ts">
/**
 * NodeListPage — 集群详情 > 节点列表（OpenSpec node-management）。
 * 工具栏（搜索字段/关键词/查询/刷新）+ 节点表格（名称可点、
 * 状态圆点）+ 分页；节点名称或「节点详情」进入节点基础配置页。
 */
import { computed, h, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { HNBTable, HNBTableActions, HNBSelectInput, StatusBadge } from '@hnb/ui-kit'
import type { HNBTableColumn, HNBTablePagination, HNBTableAction } from '@hnb/ui-kit'
import { getNodeList } from './api/nodeApi'
import { getCluster, hasClusterPermission, buildManageNodeIntent, type ManageNodeAction } from './api/clusterApi'
import { createOperationPoller } from './api/operationApi'
import ClusterDetailLayout from './components/ClusterDetailLayout.vue'
import AddNodeDrawer from './components/AddNodeDrawer.vue'
import NodeLifecycleDrawer from './components/NodeLifecycleDrawer.vue'
import StaleChallengeDialog from './components/StaleChallengeDialog.vue'
import { useStaleSubmit } from './composables/useStaleSubmit'
import type { ClusterSummary, NodeSummary } from './types/cluster'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()

const clusterId = String(route.params.clusterId ?? '')

const nodes = ref<NodeSummary[]>([])
const loading = ref(true)
const error = ref('')
const keyword = ref('')
const page = ref(1)
const pageSize = ref(10)
const total = ref(0)
const cluster = ref<ClusterSummary | null>(null)
const addNodeOpen = ref(false)
const canAddNode = computed(() => cluster.value?.kind === 'kubernetes' && cluster.value.source === 'created' && hasClusterPermission('cluster:update'))
const canManageNodes = computed(() => cluster.value?.kind === 'kubernetes' && hasClusterPermission('cluster:update'))
const canManageLifecycle = computed(() => canManageNodes.value && cluster.value?.source === 'created')
const lifecycleOpen = ref(false)
const lifecycleMode = ref<'remove' | 'replace'>('remove')
const lifecycleNode = ref<NodeSummary | null>(null)
const actionBusy = ref('')
const actionError = ref('')
const actionOperationID = ref('')
const actionStatus = ref('')
const actionOperationPath = computed(() =>
  actionOperationID.value ? `/resource/operations/${encodeURIComponent(actionOperationID.value)}` : '',
)
const { staleChallenge, staleActionLabel, submit, resolveStaleConfirm } = useStaleSubmit()

const actionPoller = createOperationPoller({
  onUpdate: (detail) => {
    actionStatus.value = detail.status
  },
  onTerminal: (detail) => {
    actionStatus.value = detail.status
    if (detail.status === 'succeeded') {
      load()
    } else {
      actionError.value = t('resource.clusterMgmt.nodeList.failed', { status: detail.status })
    }
  },
})

onBeforeUnmount(() => actionPoller.cancel())

const searchFieldOptions = computed(() => [
  { label: t('resource.clusterMgmt.nodeDetail.pod.keyword'), value: 'name' },
])

const pagination = computed<HNBTablePagination>(() => ({
  page: page.value,
  pageSize: pageSize.value,
  total: total.value,
}))

function statusBadge(node: NodeSummary): { label: string; semantic: `success` | `error` | `default` } {
  const map: Record<string, `success` | `error` | `default`> = {
    running: 'success',
    Ready: 'success',
    NotReady: 'error',
    Unknown: 'default',
  }
  return { label: t(`resource.clusterMgmt.nodeSummary.status.${node.status}`), semantic: map[node.status] ?? 'default' }
}

const columns = computed<HNBTableColumn<NodeSummary>[]>(() => [
  {
    key: 'name',
    title: t('resource.clusterMgmt.col.name'),
    render: (row) => h('button', { type: 'button', class: 'node-name-link', onClick: () => goDetail(row) }, row.name || row.id),
  },
  { key: 'id', title: t('resource.clusterMgmt.nodeSummary.nodeId'), render: (row) => row.id || '--' },
  { key: 'type', title: t('resource.clusterMgmt.nodeList.colType'), render: (row) => row.type || '--' },
  {
    key: 'status',
    title: t('resource.clusterMgmt.nodeList.colStatus'),
    render: (row) => {
      const b = statusBadge(row)
      return h(StatusBadge, { label: b.label, semantic: b.semantic })
    },
  },
  { key: 'managementIp', title: t('resource.clusterMgmt.nodeDetail.field.managementIp'), render: (row) => row.managementIp || '--' },
  { key: 'clusterIp', title: t('resource.clusterMgmt.nodeDetail.field.clusterIp'), render: (row) => row.clusterIp || '--' },
  { key: 'nodeGroup', title: t('resource.clusterMgmt.nodeList.colNodeGroup'), render: (row) => row.nodeGroup || '--' },
  { key: 'createdAt', title: t('resource.clusterMgmt.nodeList.colCreatedAt'), render: (row) => row.createdAt || '--' },
  {
    key: 'actions',
    title: t('resource.clusterMgmt.col.actions'),
    render: (row) => {
      const actions: HNBTableAction[] = [
        { label: t('resource.clusterMgmt.nodeList.action.detail'), key: 'detail' },
      ]
      if (canManageNodes.value) {
        actions.push(
          { label: t('resource.clusterMgmt.nodeList.action.cordon'), key: 'cordon' },
          { label: t('resource.clusterMgmt.nodeList.action.uncordon'), key: 'uncordon' },
          { label: t('resource.clusterMgmt.nodeList.action.drain'), key: 'drain' },
        )
      }
      if (canManageLifecycle.value) {
        actions.push(
          { label: t('resource.clusterMgmt.nodeList.action.remove'), key: 'remove', variant: 'danger' },
          { label: t('resource.clusterMgmt.nodeList.action.replace'), key: 'replace', variant: 'danger' },
        )
      }
      return h(HNBTableActions, {
        actions,
        onAction: (key: string) => {
          if (key === 'detail') {
            goDetail(row)
            return
          }
          if (key === 'remove' || key === 'replace') {
            openLifecycle(row, key)
            return
          }
          void runNodeAction(row, key as ManageNodeAction)
        },
      })
    },
  },
])

function goDetail(node: NodeSummary): void {
  router.push(
    `/resource/clusters/${encodeURIComponent(clusterId)}/nodes/${encodeURIComponent(node.id)}/basic`,
  )
}

async function load(): Promise<void> {
  if (!clusterId) return
  loading.value = true
  error.value = ''
  try {
    const [res, detail] = await Promise.all([
      getNodeList(clusterId, { page: page.value, pageSize: pageSize.value, keyword: keyword.value }),
      getCluster(clusterId).catch(() => null),
    ])
    nodes.value = res.items
    total.value = res.total
    cluster.value = detail
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
    nodes.value = []
    total.value = 0
  } finally {
    loading.value = false
  }
}

function onSearch(): void {
  page.value = 1
  load()
}

function onPage(p: number): void {
  page.value = p
  load()
}

function onPageSize(ps: number): void {
  pageSize.value = ps
  page.value = 1
  load()
}

function openLifecycle(node: NodeSummary, mode: 'remove' | 'replace'): void {
  lifecycleNode.value = node
  lifecycleMode.value = mode
  lifecycleOpen.value = true
}

async function runNodeAction(node: NodeSummary, action: ManageNodeAction): Promise<void> {
  if (actionBusy.value || !cluster.value) return
  const nodeName = node.name || node.id
  if (!nodeName) return
  if (action === 'drain' && !window.confirm(t('resource.clusterMgmt.nodeList.drainConfirm', { name: nodeName }))) {
    return
  }
  actionBusy.value = nodeName
  actionError.value = ''
  actionOperationID.value = ''
  actionStatus.value = ''
  try {
    const envelope = buildManageNodeIntent(cluster.value, nodeName, action)
    const result = await submit(envelope, t(`resource.clusterMgmt.nodeList.action.${action}`))
    if (result === 'cancelled') return
    actionOperationID.value = result.operationId ?? ''
    if (!actionOperationID.value) {
      actionError.value = t('resource.clusterMgmt.nodeList.failed', { status: 'no-operation' })
      return
    }
    actionPoller.cancel()
    actionPoller.start(actionOperationID.value)
  } catch (err) {
    actionError.value = err instanceof Error ? err.message : String(err)
  } finally {
    actionBusy.value = ''
  }
}

onMounted(load)
</script>

<template>
  <ClusterDetailLayout>
    <div class="node-list-page">
      <div class="list-toolbar">
        <div>
          <button v-if="canAddNode" class="primary-button" type="button" @click="addNodeOpen = true">
            {{ t('resource.clusterMgmt.nodeList.action.add') }}
          </button>
        </div>
        <div class="toolbar-right">
          <label class="field-label">
            <span>{{ t('resource.clusterMgmt.nodeList.searchField') }}</span>
            <HNBSelectInput :options="searchFieldOptions" model-value="name" />
          </label>
          <input
            v-model="keyword"
            class="keyword-input"
            type="text"
            :placeholder="t('resource.clusterMgmt.nodeList.keywordPlaceholder')"
            @keyup.enter="onSearch"
          />
          <button class="secondary-button" type="button" @click="onSearch">
            {{ t('resource.clusterMgmt.action.query') }}
          </button>
          <button class="secondary-button" type="button" @click="load">
            {{ t('resource.clusterMgmt.action.refresh') }}
          </button>
        </div>
      </div>

      <p v-if="loading" class="panel-status" role="status">{{ t('resource.clusterMgmt.common.loading') }}</p>
      <div v-else-if="error" class="panel-status error" role="alert">{{ error }}</div>
      <p v-if="actionOperationID" class="panel-status" role="status">
        <span>{{ t('resource.clusterMgmt.nodeList.operation', { id: actionOperationID, status: actionStatus || 'pending' }) }}</span>
        <router-link class="operation-link" :to="actionOperationPath">
          {{ t('resource.clusterMgmt.nodeList.viewOperation') }}
        </router-link>
      </p>
      <p v-if="actionError" class="panel-status error" role="alert">{{ actionError }}</p>
      <HNBTable
        v-else
        :columns="columns"
        :data="nodes"
        :pagination="pagination"
        :empty-title="t('resource.clusterMgmt.nodeList.empty')"
        min-width="1080px"
        :aria-label="t('resource.clusterMgmt.nodeList.title')"
        @update:page="onPage"
        @update:page-size="onPageSize"
      />
    </div>
    <AddNodeDrawer
      v-model="addNodeOpen"
      :cluster="cluster"
      @submitted="load"
    />
    <NodeLifecycleDrawer
      v-model="lifecycleOpen"
      :cluster="cluster"
      :node="lifecycleNode"
      :mode="lifecycleMode"
      @submitted="load"
    />
    <StaleChallengeDialog
      :challenge="staleChallenge"
      :action-label="staleActionLabel"
      @confirm="resolveStaleConfirm(true)"
      @cancel="resolveStaleConfirm(false)"
    />
  </ClusterDetailLayout>
</template>

<style scoped>
.node-list-page { display: flex; flex-direction: column; gap: 10px; }
.list-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
.toolbar-right { display: flex; align-items: flex-end; gap: 8px; flex-wrap: wrap; }
.field-label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--hnb-color-text-secondary, #5b6675); }
.keyword-input {
  padding: 6px 10px;
  border: 1px solid var(--hnb-color-border, #e2e7ef);
  border-radius: var(--hnb-radius-sm, 4px);
  background: var(--hnb-color-bg-elevated, #f6f8fb);
  color: var(--hnb-color-text-primary, #12172a);
  min-width: 200px;
}
.primary-button {
  padding: 7px 14px;
  border: 1px solid var(--hnb-color-primary, #2f6fed);
  border-radius: var(--hnb-radius-sm, 4px);
  background: var(--hnb-color-primary, #2f6fed);
  color: #fff;
  cursor: pointer;
}
.secondary-button {
  padding: 7px 14px;
  border: 1px solid var(--hnb-color-border, #e2e7ef);
  border-radius: var(--hnb-radius-sm, 4px);
  background: transparent;
  color: var(--hnb-color-text-secondary, #5b6675);
  cursor: pointer;
}
.panel-status { color: var(--hnb-color-text-secondary, #5b6675); font-size: 13px; }
.panel-status.error { color: var(--hnb-color-status-danger, #f04438); }
.operation-link { margin-left: 8px; color: var(--hnb-color-primary, #2f6fed); text-decoration: none; }
.operation-link:hover { text-decoration: underline; }
:deep(.node-name-link) {
  border: 0;
  background: transparent;
  color: var(--hnb-color-primary, #2f6fed);
  cursor: pointer;
  font-size: 14px;
  padding: 0;
}
</style>
