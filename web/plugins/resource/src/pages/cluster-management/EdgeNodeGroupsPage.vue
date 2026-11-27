<script setup lang="ts">
/**
 * EdgeNodeGroupsPage — 集群详情 > 边缘节点组（OpenSpec edge-node-group）。
 * 真实租户级 EdgeGroup 列表；支持名称筛选、策略更新和退役。
 * 空列表时保留工具栏与表头，表体居中显示"暂无数据"，不显示无意义分页。
 */
import { computed, h, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { HNBTable, StatusBadge, HNBTableActions } from '@hnb/ui-kit'
import type { HNBTableColumn, HNBTableAction } from '@hnb/ui-kit'
import ClusterDrawer from './components/ClusterDrawer.vue'
import { listEdgeGroups as getEdgeNodeGroups, retireEdgeGroup, updateEdgeGroupPolicy, type EdgeGroupRecord } from './api/edgeGroupApi'
import ClusterDetailLayout from './components/ClusterDetailLayout.vue'


const { t } = useI18n()

const groups = ref<EdgeGroupRecord[]>([])
const loading = ref(true)
const error = ref('')
const keyword = ref('')

function statusBadge(g: EdgeGroupRecord): { label: string; semantic: `success` | `error` | `default` } {
  if (g.retiredAt) return { label: t('resource.clusterMgmt.edgeGroup.status.retired'), semantic: 'default' }
  return { label: t('resource.clusterMgmt.edgeGroup.status.active'), semantic: 'success' }
}

const policyOpen = ref(false)
const policyGroup = ref<EdgeGroupRecord | null>(null)
const policyGrace = ref(300)
const policyCache = ref<'retain' | 'purge'>('retain')
const policyBusy = ref(false)
const policyError = ref('')

function openPolicy(group: EdgeGroupRecord): void {
  policyGroup.value = group
  policyGrace.value = group.offlineGraceSeconds
  policyCache.value = group.cachePolicy
  policyError.value = ''
  policyOpen.value = true
}

async function savePolicy(): Promise<void> {
  if (!policyGroup.value) return
  policyBusy.value = true
  policyError.value = ''
  try {
    await updateEdgeGroupPolicy(policyGroup.value.id, policyGrace.value, policyCache.value)
    policyOpen.value = false
    await load()
  } catch (err) {
    policyError.value = err instanceof Error ? err.message : String(err)
  } finally {
    policyBusy.value = false
  }
}

async function retire(group: EdgeGroupRecord): Promise<void> {
  if (group.retiredAt || !window.confirm(t('resource.clusterMgmt.edgeGroup.retireConfirm', { name: group.name }))) return
  try {
    await retireEdgeGroup(group.id)
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

const columns = computed<HNBTableColumn<EdgeGroupRecord>[]>(() => [
  { key: 'name', title: t('resource.clusterMgmt.edgeGroup.colName'), render: (row) => row.name || '--' },
  {
    key: 'status',
    title: t('resource.clusterMgmt.edgeGroup.colStatus'),
    render: (row) => {
      const b = statusBadge(row)
      return h(StatusBadge, { label: b.label, semantic: b.semantic })
    },
  },
  { key: 'memberCount', title: t('resource.clusterMgmt.edgeGroup.colNodes'), render: (row) => String(row.memberCount) },
  { key: 'generation', title: t('resource.clusterMgmt.edgeGroup.colGeneration'), render: (row) => String(row.generation) },
  { key: 'offlineGrace', title: t('resource.clusterMgmt.edgeGroup.colOfflineGrace'), render: (row) => `${row.offlineGraceSeconds}s` },
  { key: 'cachePolicy', title: t('resource.clusterMgmt.edgeGroup.colCachePolicy'), render: (row) => t(`resource.clusterMgmt.edgeGroup.cachePolicy.${row.cachePolicy}`) },
  {
    key: 'actions',
    title: t('resource.clusterMgmt.col.actions'),
    render: (row) => {
      const actions: HNBTableAction[] = [{ label: t('resource.clusterMgmt.edgeGroup.action.policy'), key: 'policy' }]
      if (!row.retiredAt) actions.push({ label: t('resource.clusterMgmt.edgeGroup.action.retire'), key: 'retire', variant: 'danger' })
      return h(HNBTableActions, {
        actions,
        onAction: (key: string) => {
          if (key === 'policy') openPolicy(row)
          if (key === 'retire') void retire(row)
        },
      })
    },
  },
])

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const items = await getEdgeNodeGroups()
    const needle = keyword.value.trim().toLowerCase()
    groups.value = needle ? items.filter((item) => item.name.toLowerCase().includes(needle)) : items
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
    groups.value = []
  } finally {
    loading.value = false
  }
}

function onSearch(): void {
  load()
}

onMounted(load)
</script>

<template>
  <ClusterDetailLayout>
    <div class="edge-group-page">
      <div class="page-toolbar">
        <div class="toolbar-left">
          <input
            v-model="keyword"
            class="keyword-input"
            type="text"
            :placeholder="t('resource.clusterMgmt.edgeGroup.keywordPlaceholder')"
            @keyup.enter="onSearch"
          />
          <button class="secondary-button" type="button" @click="onSearch">
            {{ t('resource.clusterMgmt.action.query') }}
          </button>
          <button class="secondary-button" type="button" @click="load">
            {{ t('resource.clusterMgmt.action.refresh') }}
          </button>
          <p class="panel-status">{{ t('resource.clusterMgmt.edgeGroup.scopeHint') }}</p>
        </div>
      </div>

      <p v-if="loading" class="panel-status" role="status">{{ t('resource.clusterMgmt.common.loading') }}</p>
      <div v-else-if="error" class="panel-status error" role="alert">{{ error }}</div>
      <HNBTable
        v-else
        :columns="columns"
        :data="groups"
        :empty-title="t('resource.clusterMgmt.edgeGroup.empty')"
        min-width="760px"
        :aria-label="t('resource.clusterMgmt.edgeGroup.title')"
      />
    </div>
    <ClusterDrawer v-model="policyOpen" :title="t('resource.clusterMgmt.edgeGroup.policyTitle', { name: policyGroup?.name ?? '' })" :busy="policyBusy" :error="policyError" @confirm="savePolicy">
      <div class="policy-form">
        <label>{{ t('resource.clusterMgmt.edgeGroup.colOfflineGrace') }}<input v-model.number="policyGrace" type="number" min="0" max="86400"></label>
        <label>{{ t('resource.clusterMgmt.edgeGroup.colCachePolicy') }}<select v-model="policyCache"><option value="retain">{{ t('resource.clusterMgmt.edgeGroup.cachePolicy.retain') }}</option><option value="purge">{{ t('resource.clusterMgmt.edgeGroup.cachePolicy.purge') }}</option></select></label>
      </div>
    </ClusterDrawer>
  </ClusterDetailLayout>
</template>

<style scoped>
.edge-group-page { display: flex; flex-direction: column; gap: 10px; }
.page-toolbar { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.toolbar-left { display: flex; gap: 8px; flex-wrap: wrap; }
.keyword-input {
  padding: 6px 10px;
  border: 1px solid var(--hnb-color-border, #e2e7ef);
  border-radius: var(--hnb-radius-sm, 4px);
  background: var(--hnb-color-bg-elevated, #f6f8fb);
  color: var(--hnb-color-text-primary, #12172a);
  min-width: 220px;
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
.policy-form { display: flex; flex-direction: column; gap: 12px; }
.policy-form label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; }
.policy-form input, .policy-form select { padding: 7px 10px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 4px; }
</style>
