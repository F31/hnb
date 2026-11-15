<script setup lang="ts">
/**
 * BindStorageClassDialog — imports one observed StorageClass into an offering.
 *
 * The dialog never invents a StorageClass UID/resourceVersion: it reads the
 * target inventory, requires a Fresh observation, and submits the pinned
 * ImportStorageClassBinding intent. Kubelet/console does not patch the target.
 */
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { HNBButton, HNBDialog } from '@hnb/ui-kit'
import { listClusters } from '../cluster-management/api/clusterApi'
import type { ClusterSummary } from '../cluster-management/types/cluster'
import {
  getStorageTargetInventory,
  importStorageClassBinding,
  type StorageClassInventoryItem,
  type StorageTargetInventory,
} from './storageApi'
import type { WorkloadStorageOffering } from '@hnb/contracts/storage'

const props = defineProps<{
  modelValue: boolean
  offering: WorkloadStorageOffering | null
}>()

const emit = defineEmits<{
  'update:modelValue': [value: boolean]
  bound: []
}>()

const { t } = useI18n()
const targets = ref<ClusterSummary[]>([])
const targetId = ref('')
const inventory = ref<StorageTargetInventory | null>(null)
const selectedUID = ref('')
const loadingTargets = ref(false)
const loadingInventory = ref(false)
const busy = ref(false)
const error = ref('')

const selectedTarget = computed(() => targets.value.find((item) => item.clusterId === targetId.value) ?? null)
const selectedClass = computed<StorageClassInventoryItem | null>(() =>
  inventory.value?.storageClasses.find((item) => item.uid === selectedUID.value) ?? null,
)
const canSubmit = computed(() =>
  Boolean(
    props.offering &&
    selectedClass.value &&
    selectedClass.value.freshness === 'Fresh' &&
    selectedTarget.value?.expectedVersion &&
    !busy.value,
  ),
)

async function loadTargets(): Promise<void> {
  loadingTargets.value = true
  error.value = ''
  try {
    const result = await listClusters({ page: 1, pageSize: 100 })
    targets.value = result.items.filter((item) => item.kind === 'kubernetes')
    if (!targetId.value && targets.value.length > 0) targetId.value = targets.value[0].clusterId
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loadingTargets.value = false
  }
}

async function loadInventory(): Promise<void> {
  if (!targetId.value) {
    inventory.value = null
    return
  }
  loadingInventory.value = true
  selectedUID.value = ''
  error.value = ''
  try {
    inventory.value = await getStorageTargetInventory(targetId.value)
  } catch (err) {
    inventory.value = null
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loadingInventory.value = false
  }
}

watch(
  () => props.modelValue,
  async (open) => {
    if (!open) return
    busy.value = false
    inventory.value = null
    selectedUID.value = ''
    targetId.value = ''
    await loadTargets()
    await loadInventory()
  },
)

watch(targetId, () => {
  if (props.modelValue) void loadInventory()
})

async function submit(): Promise<void> {
  const target = selectedTarget.value
  const storageClass = selectedClass.value
  if (!props.offering || !target || !storageClass || !target.expectedVersion || busy.value) return
  if (storageClass.freshness !== 'Fresh') {
    error.value = t('resource.storage.bindDialog.stale')
    return
  }
  busy.value = true
  error.value = ''
  try {
    await importStorageClassBinding(props.offering.id, {
      targetId: target.clusterId,
      targetVersion: target.expectedVersion,
      storageClassName: storageClass.name,
      storageClassUid: storageClass.uid,
      storageClassResourceVersion: storageClass.resourceVersion,
    })
    emit('bound')
    emit('update:modelValue', false)
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

function close(): void {
  if (!busy.value) emit('update:modelValue', false)
}
</script>

<template>
  <HNBDialog
    :model-value="modelValue"
    :title="t('resource.storage.bindDialog.title')"
    :description="t('resource.storage.bindDialog.desc', { name: offering?.name ?? '' })"
    :busy="busy"
    :error="error"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <div class="bind-form">
      <label>
        <span>{{ t('resource.storage.bindDialog.target') }}</span>
        <select v-model="targetId" :disabled="loadingTargets || busy">
          <option v-if="targets.length === 0" value="">{{ t('resource.storage.bindDialog.noTargets') }}</option>
          <option v-for="target in targets" :key="target.clusterId" :value="target.clusterId">
            {{ target.displayName }} ({{ target.clusterId }})
          </option>
        </select>
      </label>
      <label>
        <span>{{ t('resource.storage.bindDialog.storageClass') }}</span>
        <select v-model="selectedUID" :disabled="loadingInventory || busy || !inventory">
          <option value="">{{ t('resource.storage.bindDialog.selectClass') }}</option>
          <option v-for="storageClass in inventory?.storageClasses ?? []" :key="storageClass.uid" :value="storageClass.uid">
            {{ storageClass.name }} · {{ storageClass.provisioner }} · {{ storageClass.freshness }}
          </option>
        </select>
      </label>
      <p v-if="loadingInventory" class="hint">{{ t('resource.storage.bindDialog.loadingInventory') }}</p>
      <p v-else-if="inventory && inventory.storageClasses.length === 0" class="hint">
        {{ t('resource.storage.bindDialog.emptyInventory') }}
      </p>
      <p v-else-if="inventory" class="hint">
        {{ t('resource.storage.bindDialog.inventoryFreshness', { freshness: inventory.freshness, observedAt: inventory.observedAt }) }}
      </p>
      <p v-if="selectedTarget && !selectedTarget.expectedVersion" class="warning" role="alert">
        {{ t('resource.storage.bindDialog.versionRequired') }}
      </p>
      <p v-if="selectedClass && selectedClass.freshness !== 'Fresh'" class="warning" role="alert">
        {{ t('resource.storage.bindDialog.stale') }}
      </p>
    </div>
    <template #footer>
      <HNBButton variant="secondary" :disabled="busy" @click="close">{{ t('resource.storage.bindDialog.cancel') }}</HNBButton>
      <HNBButton variant="primary" :disabled="!canSubmit" :loading="busy" @click="submit">
        {{ t('resource.storage.bindDialog.submit') }}
      </HNBButton>
    </template>
  </HNBDialog>
</template>

<style scoped>
.bind-form { display: flex; flex-direction: column; gap: var(--hnb-space-md); }
.bind-form label { display: flex; flex-direction: column; gap: 4px; font-size: 13px; color: var(--hnb-color-text-secondary); }
.bind-form select { min-height: 34px; padding: 0 var(--hnb-space-sm); color: var(--hnb-color-text-primary); background: var(--hnb-color-bg-surface); border: 1px solid var(--hnb-color-border); border-radius: var(--hnb-radius-md); }
.hint { margin: 0; color: var(--hnb-color-text-secondary); font-size: 12px; }
.warning { margin: 0; color: var(--hnb-color-status-warning, #b54708); font-size: 12px; }
</style>
