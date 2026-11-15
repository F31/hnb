<script setup lang="ts">
/**
 * NodeLifecycleDrawer — 受控 remove/replace。
 *
 * remove/replace 会通过 SSH 停止 kubelet 并删除 Node，因此必须先完成 drain。
 * SSH 私钥只注册为 SecretReference，不进入意图、日志或页面状态。
 */
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import * as api from '../api/clusterApi'
import { createOperationPoller } from '../api/operationApi'
import type { ClusterSummary, NodeSummary, RuntimeIntentRecord } from '../types/cluster'
import type { OperationDetail } from '../types/operation'
import ClusterDrawer from './ClusterDrawer.vue'
import StaleChallengeDialog from './StaleChallengeDialog.vue'
import { useStaleSubmit } from '../composables/useStaleSubmit'

const props = defineProps<{
  modelValue: boolean
  cluster: ClusterSummary | null
  node: NodeSummary | null
  mode: 'remove' | 'replace'
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  submitted: []
}>()

const { t } = useI18n()
const { staleChallenge, staleActionLabel, submit, resolveStaleConfirm } = useStaleSubmit()

const sshPrivateKey = ref('')
const replacementName = ref('')
const replacementUser = ref('ubuntu')
const replacementPort = ref(22)
const busy = ref(false)
const error = ref('')
const operationID = ref('')
const operationStatus = ref('')
const succeeded = ref(false)

const nodeUID = computed(() => props.node?.id ?? '')
const title = computed(() =>
  props.mode === 'replace'
    ? t('resource.clusterMgmt.nodeLifecycle.replaceTitle')
    : t('resource.clusterMgmt.nodeLifecycle.removeTitle'),
)
const nodeNamePattern = /^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$/

function reset(): void {
  sshPrivateKey.value = ''
  replacementName.value = ''
  replacementUser.value = 'ubuntu'
  replacementPort.value = 22
  busy.value = false
  error.value = ''
  operationID.value = ''
  operationStatus.value = ''
  succeeded.value = false
}

watch(
  () => [props.modelValue, props.mode, props.node?.id],
  () => {
    if (props.modelValue) reset()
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
  if (!props.cluster) return t('resource.clusterMgmt.nodeLifecycle.clusterRequired')
  if (!props.cluster.expectedVersion) return t('resource.clusterMgmt.nodeLifecycle.versionRequired')
  if (!props.node || !nodeUID.value) return t('resource.clusterMgmt.nodeLifecycle.nodeRequired')
  if (!sshPrivateKey.value.trim().startsWith('-----BEGIN')) {
    return t('resource.clusterMgmt.nodeLifecycle.sshKeyInvalid')
  }
  if (props.mode === 'replace') {
    const name = replacementName.value.trim()
    if (!name) return t('resource.clusterMgmt.nodeLifecycle.replacementRequired')
    if (name.length > 253 || !nodeNamePattern.test(name)) {
      return t('resource.clusterMgmt.nodeLifecycle.replacementInvalid', { name })
    }
    if (name === props.node.name) return t('resource.clusterMgmt.nodeLifecycle.sameNode')
    if (replacementPort.value < 1 || replacementPort.value > 65535) {
      return t('resource.clusterMgmt.nodeLifecycle.portInvalid')
    }
  }
  return ''
}

async function submitLifecycle(): Promise<void> {
  if (busy.value || succeeded.value) return
  const problem = validate()
  if (problem) {
    error.value = problem
    return
  }
  const cluster = props.cluster
  const node = props.node
  if (!cluster || !node) return
  busy.value = true
  error.value = ''
  operationID.value = ''
  operationStatus.value = ''
  try {
    const scope = api.currentClusterScope()
    const registration = await api.registerClusterSecret({
      purpose: 'ssh',
      scope,
      name: `${cluster.displayName}-node-${props.mode}-${Date.now()}`,
      value: api.base64Encode(sshPrivateKey.value),
    })
    const sshRef = api.toSecretReference(registration)
    const envelope =
      props.mode === 'replace'
        ? api.buildNodeReplaceIntent(cluster, node.name, nodeUID.value, sshRef, {
            name: replacementName.value,
            user: replacementUser.value,
            port: replacementPort.value,
          })
        : api.buildNodeRemoveIntent(cluster, node.name, nodeUID.value, sshRef)
    const result = await submit(envelope, title.value)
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
    :title="title"
    :busy="busy"
    @update:model-value="emit('update:modelValue', $event)"
    @confirm="submitLifecycle"
  >
    <div class="lifecycle-form">
      <p class="hint">{{ t('resource.clusterMgmt.nodeLifecycle.desc') }}</p>
      <p class="warning">{{ t('resource.clusterMgmt.nodeLifecycle.warning', { name: node?.name || '--' }) }}</p>
      <dl class="node-meta">
        <dt>{{ t('resource.clusterMgmt.nodeLifecycle.nodeName') }}</dt>
        <dd>{{ node?.name || '--' }}</dd>
        <dt>{{ t('resource.clusterMgmt.nodeLifecycle.nodeUID') }}</dt>
        <dd class="mono">{{ nodeUID || '--' }}</dd>
      </dl>
      <label v-if="mode === 'replace'" class="field">
        <span>{{ t('resource.clusterMgmt.nodeLifecycle.replacementName') }}</span>
        <input v-model="replacementName" type="text" :placeholder="t('resource.clusterMgmt.nodeLifecycle.replacementPlaceholder')" />
      </label>
      <div v-if="mode === 'replace'" class="field-row">
        <label class="field">
          <span>{{ t('resource.clusterMgmt.nodeLifecycle.replacementUser') }}</span>
          <input v-model="replacementUser" type="text" />
        </label>
        <label class="field">
          <span>{{ t('resource.clusterMgmt.nodeLifecycle.replacementPort') }}</span>
          <input v-model.number="replacementPort" type="number" min="1" max="65535" />
        </label>
      </div>
      <label class="field">
        <span>{{ t('resource.clusterMgmt.nodeLifecycle.sshKey') }}</span>
        <textarea v-model="sshPrivateKey" rows="8" autocomplete="off" spellcheck="false" :placeholder="t('resource.clusterMgmt.nodeLifecycle.sshKeyPlaceholder')" />
        <small>{{ t('resource.clusterMgmt.nodeLifecycle.sshKeyHint') }}</small>
      </label>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="operationID" class="operation" role="status">
        {{ t('resource.clusterMgmt.nodeLifecycle.operation', { id: operationID, status: operationStatus || 'pending' }) }}
      </p>
      <p v-if="succeeded" class="success" role="status">{{ t('resource.clusterMgmt.nodeLifecycle.succeeded') }}</p>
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
.lifecycle-form { display: flex; flex-direction: column; gap: 14px; }
.hint { margin: 0; color: var(--hnb-color-text-secondary, #5b6675); font-size: 13px; line-height: 1.6; }
.warning { margin: 0; padding: 10px 12px; border-radius: 6px; background: #fff7ed; color: #9a3412; font-size: 13px; line-height: 1.5; }
.node-meta { display: grid; grid-template-columns: max-content 1fr; gap: 6px 16px; margin: 0; font-size: 13px; }
.node-meta dt { color: var(--hnb-color-text-secondary, #5b6675); }
.node-meta dd { margin: 0; }
.mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; word-break: break-all; }
.field-row { display: flex; gap: 12px; }
.field { display: flex; flex: 1; flex-direction: column; gap: 6px; font-size: 13px; }
.field input, .field textarea { width: 100%; box-sizing: border-box; padding: 8px 10px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 4px; background: var(--hnb-color-bg-elevated, #f6f8fb); }
.field textarea { resize: vertical; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; font-size: 12px; }
.field small { color: var(--hnb-color-text-secondary, #5b6675); font-size: 12px; }
.error { color: var(--hnb-color-status-danger, #f04438); font-size: 13px; margin: 0; }
.operation { color: var(--hnb-color-text-secondary, #5b6675); font-size: 12px; margin: 0; }
.success { color: var(--hnb-color-status-success, #12b76a); font-size: 13px; margin: 0; }
</style>
