<script setup lang="ts">
/**
 * GatewayPoliciesTab — 真实 GatewayClass/Gateway/HTTPRoute/NetworkPolicy 清单，
 * Gateway/HTTPRoute 写操作统一走 RuntimeIntent → Operation 审批。
 */
import { computed, h, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { HNBTable, StatusBadge } from '@hnb/ui-kit'
import type { HNBTableColumn } from '@hnb/ui-kit'
import { listClusters } from '../api/clusterApi'
import { deleteNetworkProvider, getNetworkInventory, listNetworkProviders, traceNetworkPolicy, upsertNetworkProvider } from '../api/networkApi'
import { applyGatewayIntent, applyHTTPRouteIntent, deleteGatewayIntent, rollbackGatewayIntent } from '../api/gatewayIntentApi'
import { applyClusterwidePolicyIntent, deleteClusterwidePolicyIntent } from '../api/clusterwidePolicyIntentApi'
import type { NetworkClusterwidePolicy, NetworkDiagnostic, NetworkGateway, NetworkGatewayClass, NetworkHTTPRoute, NetworkInventory, NetworkPolicySummary, NetworkProviderBinding } from '../types/network'

const { t } = useI18n()
const router = useRouter()
const clusters = ref<Array<{ clusterId: string; displayName: string; name?: string }>>([])
const clusterId = ref('')
const inventory = ref<NetworkInventory | null>(null)
const providerBindings = ref<NetworkProviderBinding[]>([])
const providerError = ref('')
const providerBusy = ref(false)
const providerForm = ref({ provider: 'cilium', version: 'v1.20.1' })
const providerVersions: Record<string, string> = { calico: 'v3.32.1', cilium: 'v1.20.1', 'kube-ovn': 'v1.16.2' }
const loading = ref(true)
const error = ref('')
const busy = ref(false)
const notice = ref('')
const formKind = ref<'gateway' | 'httpRoute' | null>(null)
const formError = ref('')
const clusterwideFormOpen = ref(false)
const clusterwideForm = ref({ name: '', policy: '{\n  "endpointSelector": { "matchLabels": { "app": "web" } },\n  "ingress": []\n}' })
const clusterwideError = ref('')
const traceFormOpen = ref(false)
const traceForm = ref({ source: 'app=web', destination: 'app=db', direction: 'egress' })
const traceError = ref('')
const traceResult = ref('')


const gatewayForm = ref({ namespace: 'default', name: '', gatewayClassName: '', protocol: 'HTTP' as 'HTTP' | 'HTTPS', port: 80, hostname: '', certificateRef: '', description: '' })
const routeForm = ref({ namespace: 'default', name: '', parentName: '', sectionName: '', hostname: '', serviceName: '', servicePort: 80, description: '' })

async function load(): Promise<void> {
  if (!clusterId.value) return
  loading.value = true
  error.value = ''
  providerError.value = ''
  try {
    inventory.value = await getNetworkInventory(clusterId.value)
    try {
      providerBindings.value = await listNetworkProviders(clusterId.value)
    } catch (err) {
      providerBindings.value = []
      providerError.value = err instanceof Error ? err.message : String(err)
    }
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
    inventory.value = null
  } finally {
    loading.value = false
  }
}

async function initialize(): Promise<void> {
  loading.value = true
  try {
    const res = await listClusters({ page: 1, pageSize: 100 })
    clusters.value = res.items.map((item) => ({ clusterId: item.clusterId, displayName: item.displayName }))
    const preferred = res.items.find((item) => item.displayName === 'host-cluster')
    clusterId.value = (preferred ?? res.items[0])?.clusterId ?? ''
    if (clusterId.value) await load()
    else loading.value = false
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
    loading.value = false
  }
}

function yesNo(value: boolean): { label: string; semantic: 'success' | 'error' } {
  return value
    ? { label: t('resource.clusterMgmt.network.inventory.yes'), semantic: 'success' }
    : { label: t('resource.clusterMgmt.network.inventory.no'), semantic: 'error' }
}

function badge(value: boolean) {
  const state = yesNo(value)
  return h(StatusBadge, state)
}

const acceptedClasses = computed(() => inventory.value?.gatewayApi.gatewayClasses.filter((item) => item.accepted) ?? [])
const routeParents = computed(() => inventory.value?.gatewayApi.gateways.filter((item) => item.namespace === routeForm.value.namespace) ?? [])

const classColumns = computed<HNBTableColumn<NetworkGatewayClass>[]>(() => [
  { key: 'name', title: t('resource.clusterMgmt.network.inventory.colName'), render: (row) => row.name || '--' },
  { key: 'controller', title: t('resource.clusterMgmt.network.inventory.colController'), render: (row) => row.controllerName || '--' },
  { key: 'accepted', title: t('resource.clusterMgmt.network.inventory.colAccepted'), render: (row) => badge(row.accepted) },
])

function rowActions(kind: 'Gateway' | 'HTTPRoute', row: NetworkGateway | NetworkHTTPRoute) {
  if (!row.managed) return '--'
  const buttons = []
  if (row.rollbackAvailable) {
    buttons.push(h('button', { type: 'button', class: 'row-action', onClick: () => rollbackResource(kind, row.namespace, row.name) }, t('resource.clusterMgmt.network.inventory.action.rollback')))
  }
  buttons.push(h('button', { type: 'button', class: 'row-action danger', onClick: () => removeResource(kind, row.namespace, row.name) }, t('resource.clusterMgmt.network.inventory.action.delete')))
  return h('div', { class: 'row-actions' }, buttons)
}

const gatewayColumns = computed<HNBTableColumn<NetworkGateway>[]>(() => [
  { key: 'name', title: t('resource.clusterMgmt.network.inventory.colName'), render: (row) => `${row.namespace}/${row.name}` },
  { key: 'class', title: t('resource.clusterMgmt.network.inventory.colClass'), render: (row) => row.gatewayClassName || '--' },
  { key: 'programmed', title: t('resource.clusterMgmt.network.inventory.colProgrammed'), render: (row) => badge(row.programmed) },
  { key: 'addresses', title: t('resource.clusterMgmt.network.inventory.colAddress'), render: (row) => row.addresses.join(', ') || '--' },
  { key: 'actions', title: t('resource.clusterMgmt.network.inventory.colActions'), render: (row) => rowActions('Gateway', row) },
])

const routeColumns = computed<HNBTableColumn<NetworkHTTPRoute>[]>(() => [
  { key: 'name', title: t('resource.clusterMgmt.network.inventory.colName'), render: (row) => `${row.namespace}/${row.name}` },
  { key: 'hosts', title: t('resource.clusterMgmt.network.inventory.colHostnames'), render: (row) => row.hostnames.join(', ') || '--' },
  { key: 'parents', title: t('resource.clusterMgmt.network.inventory.colParents'), render: (row) => row.parentRefs.join(', ') || '--' },
  { key: 'backends', title: t('resource.clusterMgmt.network.inventory.colBackends'), render: (row) => row.backendRefs.join(', ') || '--' },
  { key: 'accepted', title: t('resource.clusterMgmt.network.inventory.colAccepted'), render: (row) => badge(row.accepted && row.resolvedRefs) },
  { key: 'actions', title: t('resource.clusterMgmt.network.inventory.colActions'), render: (row) => rowActions('HTTPRoute', row) },
])

function phaseBadge(phase: NetworkProviderBinding['phase']) {
  const semantic = phase === 'ready' ? 'success' : phase === 'degraded' ? 'error' : phase === 'uninstalling' ? 'default' : 'warning'
  return h(StatusBadge, { label: t(`resource.clusterMgmt.network.inventory.provider.phase.${phase}`), semantic })
}

const providerColumns = computed<HNBTableColumn<NetworkProviderBinding>[]>(() => [
  { key: 'provider', title: t('resource.clusterMgmt.network.inventory.provider.provider'), render: (row) => row.provider },
  { key: 'version', title: t('resource.clusterMgmt.network.inventory.provider.version'), render: (row) => row.version || '--' },
  { key: 'phase', title: t('resource.clusterMgmt.network.inventory.provider.phaseLabel'), render: (row) => phaseBadge(row.phase) },
  { key: 'error', title: 'Error', render: (row) => row.last_error || '--' },
  { key: 'actions', title: t('resource.clusterMgmt.network.inventory.provider.colActions'), render: (row) => row.phase === 'uninstalling'
      ? '--'
      : h('button', { type: 'button', class: 'row-action danger', onClick: () => removeProvider(row.provider) }, t('resource.clusterMgmt.network.inventory.provider.uninstall')) },
])

function selectProvider(): void {
  providerForm.value.version = providerVersions[providerForm.value.provider] ?? ''
}

async function submitProvider(): Promise<void> {
  if (!clusterId.value || !providerForm.value.provider || !providerForm.value.version.trim()) return
  providerBusy.value = true
  providerError.value = ''
  try {
    await upsertNetworkProvider(clusterId.value, providerForm.value.provider, providerForm.value.version.trim())
    notice.value = t('resource.clusterMgmt.network.inventory.provider.installed')
    await load()
  } catch (err) {
    providerError.value = err instanceof Error ? err.message : String(err)
  } finally {
    providerBusy.value = false
  }
}

async function removeProvider(provider: string): Promise<void> {
  if (!clusterId.value || !window.confirm(`${t('resource.clusterMgmt.network.inventory.provider.uninstall')} ${provider}?`)) return
  providerBusy.value = true
  providerError.value = ''
  try {
    await deleteNetworkProvider(clusterId.value, provider)
    notice.value = t('resource.clusterMgmt.network.inventory.provider.uninstalled')
    await load()
  } catch (err) {
    providerError.value = err instanceof Error ? err.message : String(err)
  } finally {
    providerBusy.value = false
  }
}

const policyColumns = computed<HNBTableColumn<NetworkPolicySummary>[]>(() => [
  { key: 'name', title: t('resource.clusterMgmt.network.inventory.colName'), render: (row) => `${row.namespace}/${row.name}` },
  { key: 'selector', title: t('resource.clusterMgmt.network.inventory.colSelector'), render: (row) => Object.entries(row.podSelector).map(([key, value]) => `${key}=${value}`).join(', ') || t('resource.clusterMgmt.network.inventory.allPods') },
  { key: 'types', title: t('resource.clusterMgmt.network.inventory.colPolicyTypes'), render: (row) => row.policyTypes.join(', ') || '--' },
  { key: 'rules', title: t('resource.clusterMgmt.network.inventory.colRules'), render: (row) => `${row.ingressRules}/${row.egressRules}` },
])

const clusterwideColumns = computed<HNBTableColumn<NetworkClusterwidePolicy>[]>(() => [
  { key: 'name', title: t('resource.clusterMgmt.network.inventory.colName'), render: (row) => row.name },
  { key: 'selector', title: t('resource.clusterMgmt.network.inventory.colSelector'), render: (row) => Object.entries(row.endpointSelector).map(([key, value]) => `${key}=${value}`).join(', ') || t('resource.clusterMgmt.network.inventory.allPods') },
  { key: 'rules', title: t('resource.clusterMgmt.network.inventory.colRules'), render: (row) => `${row.ingressRules}/${row.egressRules}` },
  { key: 'managed', title: t('resource.clusterMgmt.network.inventory.colManaged'), render: (row) => badge(row.managed) },
  { key: 'actions', title: t('resource.clusterMgmt.network.inventory.colActions'), render: (row) => row.managed
      ? h('button', { type: 'button', class: 'row-action danger', onClick: () => removeClusterwide(row.name, row.uid) }, t('resource.clusterMgmt.network.inventory.action.delete'))
      : '--' },
])

function openTrace(): void {
  traceFormOpen.value = true
  traceError.value = ''
  traceResult.value = ''
}

function parseTracePairs(value: string): Record<string, string> | null {
  const result: Record<string, string> = {}
  for (const part of value.split(',')) {
    const trimmed = part.trim()
    if (!trimmed) continue
    const index = trimmed.indexOf('=')
    if (index <= 0) return null
    result[trimmed.slice(0, index).trim()] = trimmed.slice(index + 1).trim()
  }
  return Object.keys(result).length ? result : null
}

async function submitTrace(): Promise<void> {
  const source = parseTracePairs(traceForm.value.source)
  const destination = parseTracePairs(traceForm.value.destination)
  if (!source || !destination || !traceForm.value.direction) {
    traceError.value = t('resource.clusterMgmt.network.inventory.trace.invalid')
    return
  }
  traceError.value = ''
  traceResult.value = ''
  busy.value = true
  try {
    const result = await traceNetworkPolicy(clusterId.value, { source, destination, direction: traceForm.value.direction })
    traceResult.value = `${result.verdict}${result.log ? ': ' + result.log : ''}`
    traceFormOpen.value = false
  } catch (err) {
    traceError.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

function openClusterwide(): void {
  clusterwideFormOpen.value = true
  clusterwideError.value = ''
  clusterwideForm.value = { name: '', policy: '{\n  "endpointSelector": { "matchLabels": { "app": "web" } },\n  "ingress": []\n}' }
}

async function submitClusterwide(): Promise<void> {
  if (!clusterwideForm.value.name.trim()) {
    clusterwideError.value = t('resource.clusterMgmt.network.inventory.form.required')
    return
  }
  let policy: Record<string, unknown>
  try {
    const parsed = JSON.parse(clusterwideForm.value.policy)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('policy must be an object')
    policy = parsed as Record<string, unknown>
  } catch (err) {
    clusterwideError.value = err instanceof Error ? err.message : String(err)
    return
  }
  busy.value = true
  clusterwideError.value = ''
  try {
    const receipt = await applyClusterwidePolicyIntent(clusterId.value, clusterwideForm.value.name.trim(), policy)
    showSubmitted(receipt.operationId)
    clusterwideFormOpen.value = false
    await load()
  } catch (err) {
    clusterwideError.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

async function removeClusterwide(name: string, uid: string): Promise<void> {
  if (!window.confirm(`${t('resource.clusterMgmt.network.inventory.action.delete')} ${name}?`)) return
  try {
    const receipt = await deleteClusterwidePolicyIntent(clusterId.value, name, uid)
    showSubmitted(receipt.operationId)
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

function diagnosticSemantic(item: NetworkDiagnostic): 'success' | 'error' | 'warning' | 'default' {
  return item.severity === 'blocked' ? 'error' : item.severity === 'warning' ? 'warning' : 'default'
}

function openGateway(): void {
  formKind.value = 'gateway'
  formError.value = ''
  const first = acceptedClasses.value[0]
  gatewayForm.value = { namespace: 'default', name: '', gatewayClassName: first?.name ?? '', protocol: 'HTTP', port: 80, hostname: '', certificateRef: '', description: '' }
}

function openHTTPRoute(): void {
  formKind.value = 'httpRoute'
  formError.value = ''
 routeForm.value = { namespace: 'default', name: '', parentName: routeParents.value[0]?.name ?? '', sectionName: '', hostname: '', serviceName: '', servicePort: 80, description: '' }
}

function closeForm(): void {
  formKind.value = null
  formError.value = ''
}

async function submitGateway(): Promise<void> {
  const form = gatewayForm.value
  if (!form.name || !form.namespace || !form.gatewayClassName || !form.port) {
    formError.value = t('resource.clusterMgmt.network.inventory.form.required')
    return
  }
  if (form.protocol === 'HTTPS' && !form.certificateRef) {
    formError.value = t('resource.clusterMgmt.network.inventory.form.required')
    return
  }
  busy.value = true
  formError.value = ''
  try {
    const receipt = await applyGatewayIntent(clusterId.value, {
      namespace: form.namespace,
      name: form.name,
      gatewayClassName: form.gatewayClassName,
      description: form.description || undefined,
      listeners: [{ name: `${form.protocol.toLowerCase()}`, port: form.port, protocol: form.protocol, hostname: form.hostname || undefined, certificateRef: form.certificateRef || undefined }],
    })
    showSubmitted(receipt.operationId)
    closeForm()
    await load()
  } catch (err) {
    formError.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

async function submitHTTPRoute(): Promise<void> {
  const form = routeForm.value
  if (!form.name || !form.namespace || !form.parentName || !form.serviceName || !form.servicePort) {
    formError.value = t('resource.clusterMgmt.network.inventory.form.required')
    return
  }
  busy.value = true
  formError.value = ''
  try {
    const receipt = await applyHTTPRouteIntent(clusterId.value, {
      namespace: form.namespace,
      name: form.name,
      description: form.description || undefined,
      parentRefs: [{ name: form.parentName, ...(form.sectionName ? { sectionName: form.sectionName } : {}) }],
      hostnames: form.hostname ? [form.hostname] : [],
      rules: [{ path: '/', pathType: 'PathPrefix', backendRefs: [{ name: form.serviceName, port: form.servicePort }] }],
    })
    showSubmitted(receipt.operationId)
    closeForm()
    await load()
  } catch (err) {
    formError.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

function showSubmitted(operationId: string): void {
  notice.value = t('resource.clusterMgmt.network.inventory.notice.submitted', { id: operationId })
  void router.push(`/resource/operations/${operationId}`)
}

async function removeResource(kind: 'Gateway' | 'HTTPRoute', namespace: string, name: string): Promise<void> {
  if (!window.confirm(`${t('resource.clusterMgmt.network.inventory.action.delete')} ${namespace}/${name}?`)) return
  try {
    const receipt = await deleteGatewayIntent(clusterId.value, kind, namespace, name)
    showSubmitted(receipt.operationId)
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

async function rollbackResource(kind: 'Gateway' | 'HTTPRoute', namespace: string, name: string): Promise<void> {
  if (!window.confirm(`${t('resource.clusterMgmt.network.inventory.action.rollback')} ${namespace}/${name}?`)) return
  try {
    const receipt = await rollbackGatewayIntent(clusterId.value, kind, namespace, name)
    showSubmitted(receipt.operationId)
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
}

onMounted(initialize)
</script>


<template>
  <section class="gateway-policies" :aria-label="t('resource.clusterMgmt.network.inventory.title')">
    <div class="inventory-toolbar">
      <label>
        <span>{{ t('resource.clusterMgmt.network.inventory.cluster') }}</span>
        <select v-model="clusterId" @change="load">
          <option v-for="cluster in clusters" :key="cluster.clusterId" :value="cluster.clusterId">{{ cluster.displayName }}</option>
        </select>
      </label>
      <button class="secondary-button" type="button" :disabled="!clusterId || loading" @click="load">
        {{ t('resource.clusterMgmt.action.refresh') }}
      </button>
      <span v-if="inventory" class="observed-at">{{ t('resource.clusterMgmt.network.inventory.observedAt') }}: {{ inventory.observedAt }}</span>
    </div>

    <p v-if="notice" class="panel-status notice" role="status">{{ notice }}</p>
    <p v-if="loading" class="panel-status" role="status">{{ t('resource.clusterMgmt.common.loading') }}</p>
    <div v-else-if="error" class="panel-status error" role="alert">{{ error }}</div>
    <p v-else-if="!clusterId" class="panel-status">{{ t('resource.clusterMgmt.network.inventory.noCluster') }}</p>
    <template v-else-if="inventory">
      <div v-if="inventory.diagnostics.length" class="diagnostics">
        <div v-for="item in inventory.diagnostics" :key="`${item.code}-${item.resource}`" class="diagnostic-row">
          <StatusBadge :label="item.severity" :semantic="diagnosticSemantic(item)" />
          <span class="diagnostic-code">{{ item.code }}</span>
          <span>{{ item.resource ? `${item.resource}: ` : '' }}{{ item.message }}</span>
        </div>
      </div>

      <section class="inventory-block">
        <div class="inventory-heading">
          <h3>{{ t('resource.clusterMgmt.network.inventory.provider.title') }}</h3>
        </div>
        <form class="provider-form" @submit.prevent="submitProvider">
          <label>{{ t('resource.clusterMgmt.network.inventory.provider.provider') }}
            <select v-model="providerForm.provider" @change="selectProvider">
              <option value="cilium">Cilium</option><option value="calico">Calico</option><option value="kube-ovn">Kube-OVN</option>
            </select>
          </label>
          <label>{{ t('resource.clusterMgmt.network.inventory.provider.version') }}<input v-model.trim="providerForm.version" required placeholder="v1.20.1" /></label>
          <button type="submit" class="primary-button" :disabled="providerBusy || !clusterId">{{ t('resource.clusterMgmt.network.inventory.provider.install') }}</button>
        </form>
        <p v-if="providerError" class="panel-status error" role="alert">{{ providerError }}</p>
        <HNBTable :columns="providerColumns" :data="providerBindings" :empty-title="t('resource.clusterMgmt.network.inventory.provider.empty')" />
      </section>

      <form v-if="traceFormOpen" class="intent-form" @submit.prevent="submitTrace">
        <h3>{{ t('resource.clusterMgmt.network.inventory.trace.title') }}</h3>
        <label>{{ t('resource.clusterMgmt.network.inventory.trace.source') }}<input v-model.trim="traceForm.source" placeholder="app=web" /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.trace.destination') }}<input v-model.trim="traceForm.destination" placeholder="app=db" /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.trace.direction') }}
          <select v-model="traceForm.direction"><option value="ingress">ingress</option><option value="egress">egress</option></select>
        </label>
        <p v-if="traceError" class="panel-status error" role="alert">{{ traceError }}</p>
        <div class="form-actions">
          <button type="submit" class="primary-button" :disabled="busy">{{ t('resource.clusterMgmt.network.inventory.action.submit') }}</button>
          <button type="button" class="secondary-button" @click="traceFormOpen = false">{{ t('resource.clusterMgmt.network.inventory.action.cancel') }}</button>
        </div>
      </form>

      <form v-if="clusterwideFormOpen" class="intent-form" @submit.prevent="submitClusterwide">
        <h3>{{ t('resource.clusterMgmt.network.inventory.clusterwidePolicies') }}</h3>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.name') }}<input v-model.trim="clusterwideForm.name" required /></label>
        <label class="clusterwide-policy-json">{{ t('resource.clusterMgmt.network.inventory.form.policyJson') }}<textarea v-model="clusterwideForm.policy" rows="8" spellcheck="false" /></label>
        <p v-if="clusterwideError" class="panel-status error" role="alert">{{ clusterwideError }}</p>
        <div class="form-actions">
          <button type="submit" class="primary-button" :disabled="busy">{{ t('resource.clusterMgmt.network.inventory.action.submit') }}</button>
          <button type="button" class="secondary-button" @click="clusterwideFormOpen = false">{{ t('resource.clusterMgmt.network.inventory.action.cancel') }}</button>
        </div>
      </form>

      <form v-if="formKind === 'gateway'" class="intent-form" @submit.prevent="submitGateway">
        <h3>{{ t('resource.clusterMgmt.network.inventory.action.newGateway') }}</h3>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.name') }}<input v-model.trim="gatewayForm.name" required /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.namespace') }}<input v-model.trim="gatewayForm.namespace" required /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.className') }}
          <select v-model="gatewayForm.gatewayClassName" required>
            <option v-for="item in acceptedClasses" :key="item.name" :value="item.name">{{ item.name }}</option>
          </select>
        </label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.protocol') }}
          <select v-model="gatewayForm.protocol">
            <option value="HTTP">HTTP</option><option value="HTTPS">HTTPS</option>
          </select>
        </label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.port') }}<input v-model.number="gatewayForm.port" type="number" min="1" max="65535" required /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.hostname') }}<input v-model.trim="gatewayForm.hostname" /></label>
        <label v-if="gatewayForm.protocol === 'HTTPS'">{{ t('resource.clusterMgmt.network.inventory.form.certificate') }}<input v-model.trim="gatewayForm.certificateRef" required /></label>
        <p v-if="formError" class="panel-status error" role="alert">{{ formError }}</p>
        <div class="form-actions">
          <button type="submit" class="primary-button" :disabled="busy">{{ t('resource.clusterMgmt.network.inventory.action.submit') }}</button>
          <button type="button" class="secondary-button" @click="closeForm">{{ t('resource.clusterMgmt.network.inventory.action.cancel') }}</button>
        </div>
      </form>

      <form v-if="formKind === 'httpRoute'" class="intent-form" @submit.prevent="submitHTTPRoute">
        <h3>{{ t('resource.clusterMgmt.network.inventory.action.newHTTPRoute') }}</h3>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.name') }}<input v-model.trim="routeForm.name" required /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.namespace') }}<input v-model.trim="routeForm.namespace" required /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.parent') }}
          <select v-model="routeForm.parentName" required>
            <option v-for="item in routeParents" :key="item.name" :value="item.name">{{ item.name }}</option>
          </select>
        </label>
        <p v-if="!routeParents.length" class="panel-status error">{{ t('resource.clusterMgmt.network.inventory.form.noGateway') }}</p>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.section') }}<input v-model.trim="routeForm.sectionName" /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.hostname') }}<input v-model.trim="routeForm.hostname" /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.service') }}<input v-model.trim="routeForm.serviceName" required /></label>
        <label>{{ t('resource.clusterMgmt.network.inventory.form.servicePort') }}<input v-model.number="routeForm.servicePort" type="number" min="1" max="65535" required /></label>
        <p v-if="formError" class="panel-status error" role="alert">{{ formError }}</p>
        <div class="form-actions">
          <button type="submit" class="primary-button" :disabled="busy">{{ t('resource.clusterMgmt.network.inventory.action.submit') }}</button>
          <button type="button" class="secondary-button" @click="closeForm">{{ t('resource.clusterMgmt.network.inventory.action.cancel') }}</button>
        </div>
      </form>

      <section class="inventory-block">
        <div class="inventory-heading">
          <h3>{{ t('resource.clusterMgmt.network.inventory.gatewayClasses') }}</h3>
        </div>
        <p v-if="!inventory.gatewayApi.available" class="panel-status error">{{ inventory.gatewayApi.error }}</p>
        <HNBTable v-else :columns="classColumns" :data="inventory.gatewayApi.gatewayClasses" :empty-title="t('resource.clusterMgmt.network.inventory.empty')" />
      </section>
      <section class="inventory-block">
        <div class="inventory-heading">
          <h3>{{ t('resource.clusterMgmt.network.inventory.gateways') }}</h3>
          <button type="button" class="secondary-button" :disabled="!acceptedClasses.length" @click="openGateway">{{ t('resource.clusterMgmt.network.inventory.action.newGateway') }}</button>
        </div>
        <HNBTable v-if="inventory.gatewayApi.available" :columns="gatewayColumns" :data="inventory.gatewayApi.gateways" :empty-title="t('resource.clusterMgmt.network.inventory.empty')" />
      </section>
      <section class="inventory-block">
        <div class="inventory-heading">
          <h3>{{ t('resource.clusterMgmt.network.inventory.httpRoutes') }}</h3>
          <button type="button" class="secondary-button" :disabled="!routeParents.length" @click="openHTTPRoute">{{ t('resource.clusterMgmt.network.inventory.action.newHTTPRoute') }}</button>
        </div>
        <HNBTable v-if="inventory.gatewayApi.available" :columns="routeColumns" :data="inventory.gatewayApi.httpRoutes" :empty-title="t('resource.clusterMgmt.network.inventory.empty')" />
      </section>
      <section class="inventory-block">
        <div class="inventory-heading">
          <h3>{{ t('resource.clusterMgmt.network.inventory.networkPolicies') }}</h3>
          <button type="button" class="secondary-button" @click="openTrace">{{ t('resource.clusterMgmt.network.inventory.trace.action') }}</button>
        </div>
        <p v-if="traceResult" class="panel-status notice">{{ traceResult }}</p>
        <p v-if="!inventory.networkPolicies.available" class="panel-status error">{{ inventory.networkPolicies.error }}</p>
        <HNBTable v-else :columns="policyColumns" :data="inventory.networkPolicies.items" :empty-title="t('resource.clusterMgmt.network.inventory.empty')" />
      </section>
      <section class="inventory-block">
        <div class="inventory-heading">
          <h3>{{ t('resource.clusterMgmt.network.inventory.clusterwidePolicies') }}</h3>
          <button type="button" class="secondary-button" @click="openClusterwide">{{ t('resource.clusterMgmt.network.inventory.action.newClusterwidePolicy') }}</button>
        </div>
        <p v-if="!inventory.clusterwidePolicies.available" class="panel-status warning">{{ inventory.clusterwidePolicies.error || t('resource.clusterMgmt.network.inventory.clusterwideUnavailable') }}</p>
        <HNBTable v-else :columns="clusterwideColumns" :data="inventory.clusterwidePolicies.items" :empty-title="t('resource.clusterMgmt.network.inventory.empty')" />
      </section>
    </template>
  </section>
</template>

<style scoped>
.gateway-policies { display: flex; flex-direction: column; gap: 16px; }
.provider-form { display: flex; align-items: flex-end; gap: 12px; flex-wrap: wrap; }
.inventory-toolbar { display: flex; align-items: flex-end; gap: 12px; flex-wrap: wrap; }
.inventory-toolbar label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; color: var(--hnb-color-text-secondary, #5b6675); }
.inventory-toolbar select { min-width: 220px; padding: 6px 10px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 4px; background: var(--hnb-color-bg-surface, #fff); }
.observed-at { font-size: 12px; color: var(--hnb-color-text-secondary, #5b6675); }
.panel-status { color: var(--hnb-color-text-secondary, #5b6675); font-size: 13px; }
.panel-status.notice { color: var(--hnb-color-status-success, #067647); }
.panel-status.error { color: var(--hnb-color-status-danger, #f04438); }
.diagnostics { display: flex; flex-direction: column; gap: 6px; padding: 10px 12px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 6px; background: var(--hnb-color-bg-elevated, #f6f8fb); }
.diagnostic-row { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; font-size: 13px; }
.diagnostic-code { font-family: monospace; color: var(--hnb-color-text-secondary, #5b6675); }
.inventory-block { display: flex; flex-direction: column; gap: 8px; }
.inventory-heading { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.inventory-heading h3, .inventory-block h3 { margin: 0; font-size: 14px; font-weight: 600; }
.secondary-button, .primary-button { padding: 6px 12px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 4px; background: var(--hnb-color-bg-surface, #fff); cursor: pointer; }
.primary-button { background: var(--hnb-color-primary, #2f6fed); color: #fff; border-color: var(--hnb-color-primary, #2f6fed); }
.secondary-button:disabled, .primary-button:disabled { opacity: .5; cursor: not-allowed; }
.intent-form { display: grid; grid-template-columns: repeat(auto-fit, minmax(160px, 1fr)); gap: 10px; padding: 14px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 6px; background: var(--hnb-color-bg-elevated, #f6f8fb); }
.intent-form h3 { grid-column: 1 / -1; margin: 0; font-size: 14px; }
.intent-form label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; }
.intent-form input, .intent-form select, .intent-form textarea { padding: 6px 8px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 4px; font-family: monospace; }
.clusterwide-policy-json { grid-column: 1 / -1; }
.form-actions { grid-column: 1 / -1; display: flex; gap: 8px; }
.row-actions { display: flex; gap: 8px; }
.row-action { padding: 2px 6px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 4px; background: #fff; cursor: pointer; }
.row-action.danger { color: var(--hnb-color-status-danger, #f04438); }
</style>
