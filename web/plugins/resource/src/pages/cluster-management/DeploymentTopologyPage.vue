<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { listClusters } from './api/clusterApi'
import { getClusterNodeSummary } from './api/clusterDetailApi'
import type { ClusterSummary, NodeSummary } from './types/cluster'
import AddNodeDrawer from './components/AddNodeDrawer.vue'
import { applyTopology, getTopologyPlan, getTopologyPreflight, getTopologySpec, saveTopologySpec, type TopologyApplyResult, type TopologyKind, type TopologyPlanResult, type TopologyPreflightResult, type TopologySpec } from './api/topologyApi'

const { t } = useI18n()
const clusters = ref<ClusterSummary[]>([])
const selectedId = ref('')
const nodes = ref<NodeSummary[]>([])
const loading = ref(false)
const error = ref('')
const nodeError = ref('')
const topology = ref<TopologyKind>('ha3n')
const minWorkers = ref(2)
const preflight = ref<TopologyPreflightResult | null>(null)
const preflightError = ref('')
const spec = ref<TopologySpec | null>(null)
const specVersion = ref(0)
const specSaving = ref(false)
const specError = ref('')
const specNotice = ref('')
const plan = ref<TopologyPlanResult | null>(null)
const planError = ref('')
const addOpen = ref(false)
const applyResult = ref<TopologyApplyResult | null>(null)
const applyError = ref('')

const selected = computed(() => clusters.value.find((cluster) => cluster.clusterId === selectedId.value))
const controlPlaneCount = computed(() => nodes.value.filter((node) => node.role === 'controller' || node.role === 'control-plane').length)
const workerCount = computed(() => nodes.value.filter((node) => node.role === 'worker').length)
const edgeCount = computed(() => nodes.value.filter((node) => node.role === 'edge').length)
const fusedCount = computed(() => nodes.value.filter((node) => node.fused).length)
const zoneCount = computed(() => new Set(nodes.value.map((node) => node.zone).filter(Boolean)).size)

async function loadSpec(): Promise<void> {
  specError.value = ''
  specNotice.value = ''
  if (!selectedId.value) return
  try {
    spec.value = await getTopologySpec(selectedId.value)
    specVersion.value = spec.value.specVersion
    if (spec.value.persisted) {
      topology.value = spec.value.topology
      minWorkers.value = spec.value.minWorkers
    }
  } catch (err) {
    specError.value = err instanceof Error ? err.message : String(err)
  }
}

async function saveSpec(): Promise<void> {
  if (!selectedId.value) return
  specSaving.value = true
  specError.value = ''
  specNotice.value = ''
  try {
    spec.value = await saveTopologySpec(selectedId.value, topology.value, minWorkers.value, specVersion.value)
    specVersion.value = spec.value.specVersion
    specNotice.value = t('resource.deploymentTopology.spec.saved', { version: spec.value.specVersion })
    await loadPreflight()
    await loadPlan()
  } catch (err) {
    specError.value = err instanceof Error ? err.message : String(err)
  } finally {
    specSaving.value = false
  }
}

async function applySpec(): Promise<void> {
  if (!selectedId.value) return
  applyError.value = ''
  applyResult.value = null
  await saveSpec()
  if (specError.value) return
  try {
    applyResult.value = await applyTopology(selectedId.value)
    if (applyResult.value.status === 'bound') addOpen.value = true
  } catch (err) {
    applyError.value = err instanceof Error ? err.message : String(err)
  }
}

async function loadPlan(): Promise<void> {
  planError.value = ''
  plan.value = null
  if (!selectedId.value) return
  try {
    plan.value = await getTopologyPlan(selectedId.value, topology.value, minWorkers.value)
  } catch (err) {
    planError.value = err instanceof Error ? err.message : String(err)
  }
}

async function loadPreflight(): Promise<void> {
  preflightError.value = ''
  preflight.value = null
  if (!selectedId.value) return
  try {
    preflight.value = await getTopologyPreflight(selectedId.value, topology.value, minWorkers.value)
  } catch (err) {
    preflightError.value = err instanceof Error ? err.message : String(err)
  }
}

async function loadClusters(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    const response = await listClusters({ page: 1, pageSize: 200 })
    clusters.value = response.items ?? []
    if (!selectedId.value && clusters.value.length) selectedId.value = clusters.value[0].clusterId
    if (selectedId.value) { await loadNodes(selectedId.value); await loadSpec(); await loadPreflight(); await loadPlan() }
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
  await loadSpec()
  await loadPreflight()
  await loadPlan()
}

async function applyPreflight(): Promise<void> {
  await loadPreflight()
  await loadPlan()
}

function openAddWorkers(): void {
  if (selected.value) addOpen.value = true
}

async function onAddSubmitted(): Promise<void> {
  addOpen.value = false
  await loadNodes(selectedId.value)
  await loadPreflight()
  await loadPlan()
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
          <div class="metric"><span>{{ t('resource.deploymentTopology.fused') }}</span><strong>{{ fusedCount }}</strong></div>
          <div class="metric"><span>{{ t('resource.deploymentTopology.zones') }}</span><strong>{{ zoneCount || '--' }}</strong></div>
          <div class="metric"><span>{{ t('resource.deploymentTopology.totalNodes') }}</span><strong>{{ selected.nodeCount }}</strong></div>
        </div>

        <p v-if="nodeError" class="page-status warning">{{ t('resource.deploymentTopology.nodeSummaryUnavailable') }}</p>

        <section class="spec-panel">
          <div class="preflight-heading">
            <h3>{{ t('resource.deploymentTopology.spec.title') }}</h3>
            <span>v{{ specVersion }}</span>
            <button type="button" :disabled="specSaving" @click="saveSpec">{{ t('resource.deploymentTopology.spec.save') }}</button>
            <button type="button" :disabled="specSaving || !spec?.persisted" @click="applySpec">{{ t('resource.deploymentTopology.spec.apply') }}</button>
          </div>
          <p v-if="specNotice" class="page-status success" role="status">{{ specNotice }}</p>
          <p v-if="specError" class="page-status error" role="alert">{{ specError }}</p>
          <p v-if="applyError" class="page-status error" role="alert">{{ applyError }}</p>
          <p v-if="applyResult" class="page-status" :class="applyResult.status === 'blocked' ? 'error' : 'success'" role="status">
            {{ applyResult.status }}<template v-if="applyResult.binding"> · {{ t('resource.deploymentTopology.spec.bound', { count: applyResult.binding.count }) }}</template>
            <template v-else-if="applyResult.message"> · {{ applyResult.message }}</template>
          </p>
        </section>

        <section class="plan-panel">
          <div class="preflight-heading">
            <h3>{{ t('resource.deploymentTopology.plan.title') }}</h3>
            <button v-if="plan?.actions.some((action) => action.executable && action.kind === 'add-workers')" type="button" @click="openAddWorkers">{{ t('resource.deploymentTopology.plan.addWorkers') }}</button>
          </div>
          <p v-if="planError" class="page-status error" role="alert">{{ planError }}</p>
          <div v-if="plan" class="preflight-body">
            <strong :class="`preflight-${plan.status}`">{{ plan.status }}</strong>
            <ul v-if="plan.actions.length">
              <li v-for="action in plan.actions" :key="action.id" :class="action.executable ? 'preflight-warning' : 'preflight-unknown'">
                <span>{{ action.kind }}</span> × {{ action.count }}: {{ action.description }}
              </li>
            </ul>
            <p v-else class="readonly-note">{{ t('resource.deploymentTopology.plan.noActions') }}</p>
          </div>
        </section>

        <section class="preflight-panel" :aria-label="t('resource.deploymentTopology.preflight.title')">
          <div class="preflight-heading">
            <h3>{{ t('resource.deploymentTopology.preflight.title') }}</h3>
            <select v-model="topology" @change="applyPreflight">
              <option value="separated">separated</option>
              <option value="fused3">fused3</option>
              <option value="ha3n">ha3n</option>
            </select>
            <label v-if="topology === 'ha3n'">
              minWorkers
              <input v-model.number="minWorkers" type="number" min="2" max="64" @change="applyPreflight" />
            </label>
          </div>
          <p v-if="preflightError" class="page-status error" role="alert">{{ preflightError }}</p>
          <div v-if="preflight" class="preflight-body">
            <strong :class="`preflight-${preflight.status}`">{{ preflight.status }}</strong>
            <ul>
              <li v-for="check in preflight.checks" :key="check.id" :class="`preflight-${check.status}`">
                <span>{{ check.id }}</span>: {{ check.message }}
              </li>
            </ul>
          </div>
        </section>
        <p class="readonly-note">{{ t('resource.deploymentTopology.readonly') }}</p>
        <router-link :to="`/resource/clusters/${encodeURIComponent(selected.clusterId)}/nodes`" class="deep-link">
          {{ t('resource.deploymentTopology.openNodes') }}
        </router-link>
        <AddNodeDrawer v-if="addOpen && selected" v-model="addOpen" :cluster="selected" @submitted="onAddSubmitted" />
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
.spec-panel, .plan-panel { margin: 16px 0 0; padding: 12px; border: 1px dashed var(--hnb-color-border); border-radius: var(--hnb-radius-md); }
.page-status.success { color: var(--hnb-color-status-success); }
.preflight-panel { margin: 16px 0; padding: 12px; border: 1px solid var(--hnb-color-border); border-radius: var(--hnb-radius-md); }
.preflight-heading { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
.preflight-heading h3 { margin: 0; font-size: 14px; }
.preflight-body { margin-top: 8px; }
.preflight-pass { color: var(--hnb-color-status-success); }
.preflight-warning, .preflight-unknown { color: var(--hnb-color-status-warning); }
.preflight-blocked { color: var(--hnb-color-status-danger); }
.preflight-body ul { margin: 8px 0 0; padding-left: 18px; font-size: 12px; }
@media (max-width: 900px) {
  .topology-layout { grid-template-columns: 1fr; }
  .node-summary { grid-template-columns: repeat(2, minmax(100px, 1fr)); }
  .detail-heading { flex-direction: column; }
}
</style>
