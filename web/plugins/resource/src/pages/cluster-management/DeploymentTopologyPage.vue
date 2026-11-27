<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listClusters } from './api/clusterApi'
import { getClusterNodeSummary } from './api/clusterDetailApi'
import type { ClusterSummary, NodeSummary } from './types/cluster'

const { t } = useI18n()
const clusters = ref<ClusterSummary[]>([])
const selectedId = ref('')
const nodes = ref<NodeSummary[]>([])
const loading = ref(false)
const error = ref('')
const nodeError = ref('')

const selected = computed(() => clusters.value.find((cluster) => cluster.clusterId === selectedId.value))
const controlPlaneCount = computed(() => nodes.value.filter((node) => node.role === 'controller' || node.role === 'control-plane').length)
const workerCount = computed(() => nodes.value.filter((node) => node.role === 'worker').length)
const edgeCount = computed(() => nodes.value.filter((node) => node.role === 'edge').length)

async function loadClusters(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const response = await listClusters({ page: 1, pageSize: 200 })
    clusters.value = response.items ?? []
    if (!selectedId.value && clusters.value.length) selectedId.value = clusters.value[0].clusterId
    if (selectedId.value) await loadNodes(selectedId.value)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

async function loadNodes(clusterId: string): Promise<void> {
  nodeError.value = ''
  nodes.value = []
  if (!clusterId) return
  try {
    nodes.value = await getClusterNodeSummary(clusterId)
  } catch (err) {
    nodeError.value = err instanceof Error ? err.message : String(err)
  }
}

async function selectCluster(clusterId: string): Promise<void> {
  selectedId.value = clusterId
  await loadNodes(clusterId)
}

onMounted(loadClusters)
</script>

<template>
  <div class="deployment-topology">
    <header class="page-header">
      <div>
        <h1>{{ t('resource.deploymentTopology.title') }}</h1>
        <p>{{ t('resource.deploymentTopology.desc') }}</p>
      </div>
      <router-link to="/resource/clusters" class="header-link">{{ t('resource.deploymentTopology.manageClusters') }}</router-link>
    </header>

    <p v-if="loading" class="page-status">{{ t('resource.deploymentTopology.loading') }}</p>
    <p v-if="error" class="page-status error" role="alert">{{ error }}</p>

    <div v-if="!loading && !error" class="topology-layout">
      <section class="cluster-column" aria-label="Clusters">
        <button
          v-for="cluster in clusters"
          :key="cluster.clusterId"
          type="button"
          class="cluster-card"
          :class="{ active: cluster.clusterId === selectedId }"
          @click="selectCluster(cluster.clusterId)"
        >
          <div class="cluster-card-main">
            <strong>{{ cluster.displayName || cluster.clusterId }}</strong>
            <span class="kind">{{ cluster.kind }}</span>
          </div>
          <div class="cluster-card-meta">
            <span>{{ cluster.status }}</span>
            <span>{{ cluster.nodeCount }} nodes</span>
            <span>v{{ cluster.runtimeVersion }}</span>
          </div>
        </button>
        <p v-if="clusters.length === 0" class="page-status">{{ t('resource.deploymentTopology.empty') }}</p>
      </section>

      <section v-if="selected" class="detail-panel">
        <div class="detail-heading">
          <div>
            <h2>{{ selected.displayName || selected.clusterId }}</h2>
            <p class="detail-sub">{{ selected.kind }} · {{ selected.status }} · v{{ selected.runtimeVersion }}</p>
          </div>
          <router-link :to="`/resource/clusters/${encodeURIComponent(selected.clusterId)}`" class="header-link">
            {{ t('resource.deploymentTopology.openCluster') }}
          </router-link>
        </div>

        <div class="node-summary">
          <div class="metric"><span>{{ t('resource.deploymentTopology.controlPlane') }}</span><strong>{{ controlPlaneCount }}</strong></div>
          <div class="metric"><span>{{ t('resource.deploymentTopology.worker') }}</span><strong>{{ workerCount }}</strong></div>
          <div class="metric"><span>{{ t('resource.deploymentTopology.edge') }}</span><strong>{{ edgeCount }}</strong></div>
          <div class="metric"><span>{{ t('resource.deploymentTopology.totalNodes') }}</span><strong>{{ selected.nodeCount }}</strong></div>
        </div>

        <p v-if="nodeError" class="page-status warning">{{ t('resource.deploymentTopology.nodeSummaryUnavailable') }}</p>
        <p class="readonly-note">{{ t('resource.deploymentTopology.readonly') }}</p>
        <router-link :to="`/resource/clusters/${encodeURIComponent(selected.clusterId)}/nodes`" class="deep-link">
          {{ t('resource.deploymentTopology.openNodes') }}
        </router-link>
      </section>
    </div>
  </div>
</template>

<style scoped>
.deployment-topology { display: flex; flex-direction: column; gap: 16px; }
.page-header { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
.page-header h1 { margin: 0 0 6px; font-size: 22px; }
.page-header p, .detail-sub, .readonly-note { margin: 0; color: var(--hnb-color-text-secondary); }
.header-link, .deep-link { color: var(--hnb-color-primary); text-decoration: none; white-space: nowrap; }
.page-status { margin: 0; }
.page-status.errors, .page-status.error { color: var(--hnb-color-status-danger); }
.page-status.warning { color: var(--hnb-color-status-warning); }
.topology-layout { display: grid; grid-template-columns: minmax(240px, 340px) 1fr; gap: 16px; }
.cluster-column { display: flex; flex-direction: column; gap: 8px; }
.cluster-card { text-align: left; padding: 12px; border: 1px solid var(--hnb-color-border); border-radius: var(--hnb-radius-md); background: var(--hnb-color-bg-elevated); color: inherit; cursor: pointer; }
.cluster-card.active { border-color: var(--hnb-color-primary); }
.cluster-card-main { display: flex; justify-content: space-between; gap: 12px; }
.cluster-card-main .kind { color: var(--hnb-color-text-tertiary); font-size: 12px; }
.cluster-card-meta { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; color: var(--hnb-color-text-secondary); font-size: 12px; }
.detail-panel { padding: 16px; border: 1px solid var(--hnb-color-border); border-radius: var(--hnb-radius-md); background: var(--hnb-color-bg-elevated); }
.detail-heading { display: flex; justify-content: space-between; gap: 16px; align-items: flex-start; }
.detail-heading h2 { margin: 0 0 4px; font-size: 18px; }
.node-summary { display: grid; grid-template-columns: repeat(4, minmax(100px, 1fr)); gap: 10px; margin: 18px 0; }
.metric { display: flex; flex-direction: column; gap: 4px; padding: 10px; border-left: 3px solid var(--hnb-color-border); }
.metric span { color: var(--hnb-color-text-secondary); font-size: 12px; }
.metric strong { font-size: 18px; }
.readonly-note { margin: 12px 0; font-size: 12px; }
@media (max-width: 900px) {
  .topology-layout { grid-template-columns: 1fr; }
  .node-summary { grid-template-columns: repeat(2, minmax(100px, 1fr)); }
  .detail-heading { flex-direction: column; }
}
</style>
