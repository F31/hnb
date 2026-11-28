<script setup lang="ts">
/**
 * AddNodeDrawer — 向已有自建 KubernetesTarget 加入 worker。
 *
 * 只提交 AddNodesRuntimeTarget；SSH 私钥先注册为 SecretReference，意图中不出现
 * 明文。节点名称同时是 SSH 地址和 kubelet 节点名，因此要求 RFC-1123 且可解析。
 */
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '../api/clusterApi'
import { createOperationPoller } from '../api/operationApi'
import type { ClusterSummary, RuntimeIntentRecord } from '../types/cluster'
import type { OperationDetail } from '../types/operation'
import ClusterDrawer from './ClusterDrawer.vue'
import StaleChallengeDialog from './StaleChallengeDialog.vue'
import { useStaleSubmit } from '../composables/useStaleSubmit'

const props = defineProps<{
  modelValue: boolean
  cluster: ClusterSummary | null
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  submitted: []
}>()

const { t } = useI18n()
const { staleChallenge, staleActionLabel, submit, resolveStaleConfirm } = useStaleSubmit()

const rawNodes = ref('')
const zone = ref('')
const workloadHost = ref(false)
const rawTaints = ref('')
const sshPrivateKey = ref('')
const busy = ref(false)
const error = ref('')
const operationID = ref('')
const operationStatus = ref('')
const succeeded = ref(false)

const nodeNames = computed(() => {
  const seen = new Set<string>()
  return rawNodes.value
    .split(/[\n,]+/)
    .map((value) => value.trim())
    .filter((value) => {
      if (!value || seen.has(value)) return false
      seen.add(value)
      return true
    })
})

const nodeNamePattern = /^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$/

function reset(): void {
  rawNodes.value = ''
  zone.value = ''
  workloadHost.value = false
  rawTaints.value = ''
  sshPrivateKey.value = ''
  busy.value = false
  error.value = ''
  operationID.value = ''
  operationStatus.value = ''
  succeeded.value = false
}

watch(
  () => props.modelValue,
  (open) => {
    if (open) reset()
  },
)

const poller = createOperationPoller({
  onUpdate: (detail: OperationDetail) => {
    operationStatus.value = detail.status
  },
  onTerminal: (detail: OperationDetail) => {
    operationStatus.value = detail.status
    if (detail.status === 'succeeded') {
      succeeded.value = true
      emit('submitted')
    }
  },
})

onBeforeUnmount(() => poller.cancel())

function validate(): string {
  if (!props.cluster) return t('resource.clusterMgmt.nodeList.addNode.clusterRequired')
  if (!props.cluster.expectedVersion || props.cluster.expectedVersion < 1) {
    return t('resource.clusterMgmt.nodeList.addNode.versionRequired')
  }
  if (nodeNames.value.length === 0) return t('resource.clusterMgmt.nodeList.addNode.namesRequired')
  for (const name of nodeNames.value) {
    if (name.length > 253 || !nodeNamePattern.test(name)) {
      return t('resource.clusterMgmt.nodeList.addNode.nameInvalid', { name })
    }
  }
  if (!sshPrivateKey.value.trim().startsWith('-----BEGIN')) {
    return t('resource.clusterMgmt.nodeList.addNode.sshKeyInvalid')
  }
  return ''
}

async function submitNodeAdd(): Promise<void> {
  if (busy.value || succeeded.value) return
  const problem = validate()
  if (problem) {
    error.value = problem
    return
  }
  const cluster = props.cluster
  if (!cluster) return
  busy.value = true
  error.value = ''
  operationID.value = ''
  operationStatus.value = ''
  try {
    const scope = api.currentClusterScope()
    const registration = await api.registerClusterSecret({
      purpose: 'ssh',
      scope,
      name: `${cluster.displayName}-node-add-${Date.now()}`,
      value: api.base64Encode(sshPrivateKey.value),
    })
    const labels = {
      ...(zone.value.trim() ? { 'topology.kubernetes.io/zone': zone.value.trim() } : {}),
      ...(workloadHost.value ? { 'hnb.io/workload-host': 'true' } : {}),
    }
    const taints = rawTaints.value.split(/[,\n]+/).map((value) => value.trim()).filter(Boolean)
    const envelope = api.buildAddNodesIntent(
      cluster,
      api.toSecretReference(registration),
      nodeNames.value,
      labels,
      taints,
    )
    const result = await submit(envelope, t('resource.clusterMgmt.nodeList.action.add'))
    if (result === 'cancelled') return
    const record = result as RuntimeIntentRecord
    operationID.value = record.operationId ?? ''
    if (operationID.value) poller.start(operationID.value)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

function close(): void {
  if (busy.value) return
  emit('update:modelValue', false)
}
</script>

<template>
  <ClusterDrawer
    :model-value="modelValue"
    :title="t('resource.clusterMgmt.nodeList.addNode.title')"
    :busy="busy"
    @update:model-value="emit('update:modelValue', $event)"
    @confirm="submitNodeAdd"
  >
    <div class="add-node-form">
      <p class="hint">{{ t('resource.clusterMgmt.nodeList.addNode.desc') }}</p>
      <label class="field">
        <span>{{ t('resource.clusterMgmt.nodeList.addNode.names') }}</span>
        <textarea
          v-model="rawNodes"
          rows="4"
          :placeholder="t('resource.clusterMgmt.nodeList.addNode.namesPlaceholder')"
        />
        <small>{{ t('resource.clusterMgmt.nodeList.addNode.namesHint') }}</small>
      </label>
      <label class="field">
        <span>{{ t('resource.clusterMgmt.nodeList.addNode.zone') }}</span>
        <input v-model.trim="zone" :placeholder="t('resource.clusterMgmt.nodeList.addNode.zonePlaceholder')" />
      </label>
      <label class="field checkbox-field">
        <input v-model="workloadHost" type="checkbox" />
        <span>{{ t('resource.clusterMgmt.nodeList.addNode.workloadHost') }}</span>
      </label>
      <label class="field">
        <span>{{ t('resource.clusterMgmt.nodeList.addNode.taints') }}</span>
        <input v-model.trim="rawTaints" :placeholder="t('resource.clusterMgmt.nodeList.addNode.taintsPlaceholder')" />
      </label>
      <label class="field">
        <span>{{ t('resource.clusterMgmt.nodeList.addNode.sshKey') }}</span>
        <textarea
          v-model="sshPrivateKey"
          rows="8"
          autocomplete="off"
          spellcheck="false"
          :placeholder="t('resource.clusterMgmt.nodeList.addNode.sshKeyPlaceholder')"
        />
        <small>{{ t('resource.clusterMgmt.nodeList.addNode.sshKeyHint') }}</small>
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="operationID" class="operation" role="status">
        {{ t('resource.clusterMgmt.nodeList.addNode.operation', { id: operationID, status: operationStatus || 'pending' }) }}
      </p>
      <p v-if="succeeded" class="success" role="status">{{ t('resource.clusterMgmt.nodeList.addNode.succeeded') }}</p>
    </div>
  </ClusterDrawer>
  <StaleChallengeDialog
    :challenge="staleChallenge"
    :action-label="staleActionLabel"
    @confirm="resolveStaleConfirm(true)"
    @cancel="resolveStaleConfirm(false)"
  />
</template>

<style scoped>
.add-node-form { display: flex; flex-direction: column; gap: 14px; }
.hint { margin: 0; color: var(--hnb-color-text-secondary, #5b6675); font-size: 13px; line-height: 1.6; }
.field { display: flex; flex-direction: column; gap: 6px; font-size: 13px; color: var(--hnb-color-text-primary, #12172a); }
.field textarea {
  width: 100%;
  resize: vertical;
  padding: 8px 10px;
  border: 1px solid var(--hnb-color-border, #e2e7ef);
  border-radius: var(--hnb-radius-sm, 4px);
  background: var(--hnb-color-bg-elevated, #f6f8fb);
  color: var(--hnb-color-text-primary, #12172a);
  font-family: ui-monospace, SFMono-Regular, Menlo, monospace;
  font-size: 12px;
}
.field small { color: var(--hnb-color-text-secondary, #5b6675); font-size: 12px; }
.error { color: var(--hnb-color-status-danger, #f04438); font-size: 13px; margin: 0; }
.operation { color: var(--hnb-color-text-secondary, #5b6675); font-size: 12px; margin: 0; }
.success { color: var(--hnb-color-status-success, #12b76a); font-size: 13px; margin: 0; }
</style>
