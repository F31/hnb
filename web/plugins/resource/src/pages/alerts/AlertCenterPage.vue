<script setup lang="ts">
import { computed, h, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { HNBButton, HNBTable, StatusBadge } from '@hnb/ui-kit'
import type { HNBTableColumn } from '@hnb/ui-kit'
import ClusterDrawer from '../cluster-management/components/ClusterDrawer.vue'
import { acknowledgeAlert, claimAlert, listAlertDeliveries, listAlerts, silenceAlert, type AlertDelivery, type AlertEvent } from './alertApi'

const { t } = useI18n()
const alerts = ref<AlertEvent[]>([])
const loading = ref(true)
const error = ref('')
const severity = ref('')
const status = ref('')
const selected = ref<AlertEvent | null>(null)
const drawerOpen = ref(false)
const busy = ref(false)
const silenceMinutes = ref(60)
const silenceReason = ref('')
const deliveries = ref<AlertDelivery[]>([])
const deliveriesLoading = ref(false)
const deliveriesError = ref('')

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    alerts.value = await listAlerts({ severity: severity.value || undefined, status: status.value || undefined })
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

function semantic(event: AlertEvent): 'success' | 'error' | 'warning' | 'default' {
  if (event.status === 'resolved') return 'success'
  if (event.severity === 'critical') return 'error'
  if (event.severity === 'warning') return 'warning'
  return 'default'
}

async function open(event: AlertEvent): Promise<void> {
  selected.value = event
  drawerOpen.value = true
  deliveries.value = []
  deliveriesError.value = ''
  deliveriesLoading.value = true
  try {
    deliveries.value = await listAlertDeliveries(event.id)
  } catch (err) {
    deliveriesError.value = err instanceof Error ? err.message : String(err)
  } finally {
    deliveriesLoading.value = false
  }
}

async function claim(): Promise<void> {
  if (!selected.value) return
  busy.value = true
  error.value = ''
  try {
    await claimAlert(selected.value.id)
    drawerOpen.value = false
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

async function silence(): Promise<void> {
  if (!selected.value || !silenceReason.value.trim()) return
  busy.value = true
  error.value = ''
  try {
    await silenceAlert(selected.value.id, silenceMinutes.value, silenceReason.value.trim())
    drawerOpen.value = false
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

async function acknowledge(): Promise<void> {
  if (!selected.value) return
  busy.value = true
  error.value = ''
  try {
    await acknowledgeAlert(selected.value.id)
    drawerOpen.value = false
    await load()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    busy.value = false
  }
}

const targetId = computed(() => selected.value?.resource_ref || selected.value?.labels?.target_id || selected.value?.labels?.cluster_id || '')
const operationId = computed(() => selected.value?.operation_id || selected.value?.labels?.operation_id || '')
const runbook = computed(() => selected.value?.runbook_ref || selected.value?.annotations?.runbook_url || '')

const columns = computed<HNBTableColumn<AlertEvent>[]>(() => [
  { key: 'severity', title: t('resource.alerts.column.severity'), render: (row) => h(StatusBadge, { label: t(`resource.alerts.severity.${row.severity}`), semantic: semantic(row) }) },
  { key: 'status', title: t('resource.alerts.column.status'), render: (row) => h(StatusBadge, { label: t(`resource.alerts.status.${row.status}`), semantic: semantic(row) }) },
  { key: 'message', title: t('resource.alerts.column.message'), render: (row) => row.message },
  { key: 'resource', title: t('resource.alerts.column.resource'), render: (row) => row.labels?.target_id ?? row.labels?.cluster_id ?? '--' },
  { key: 'started', title: t('resource.alerts.column.started'), render: (row) => formatDate(row.started_at) },
  { key: 'ack', title: t('resource.alerts.column.acknowledgedBy'), render: (row) => row.acknowledged_by ?? '--' },
  { key: 'assignee', title: t('resource.alerts.column.assignee'), render: (row) => row.assignee_id ?? '--' },
  { key: 'actions', title: t('resource.alerts.column.actions'), render: (row) => h('button', { type: 'button', class: 'alert-open', onClick: () => open(row) }, t('resource.alerts.open')) },
])

function formatDate(value: string): string {
  if (!value) return '--'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function linksRows(record: Record<string, string> | undefined): Array<[string, string]> {
  return Object.entries(record ?? {})
}

onMounted(load)
</script>

<template>
  <section class="alert-center">
    <header class="alert-header">
      <div><h2>{{ t('resource.alerts.title') }}</h2><p>{{ t('resource.alerts.subtitle') }}</p></div>
      <HNBButton :loading="loading" @click="load">{{ t('resource.alerts.refresh') }}</HNBButton>
    </header>
    <div class="alert-filters">
      <label>{{ t('resource.alerts.severityLabel') }}<select v-model="severity" @change="load"><option value="">{{ t('resource.alerts.any') }}</option><option value="critical">critical</option><option value="warning">warning</option><option value="info">info</option></select></label>
      <label>{{ t('resource.alerts.statusLabel') }}<select v-model="status" @change="load"><option value="">{{ t('resource.alerts.any') }}</option><option value="firing">firing</option><option value="acknowledged">acknowledged</option><option value="resolved">resolved</option></select></label>
    </div>
    <p v-if="error" class="alert-error" role="alert">{{ error }}</p>
    <HNBTable :columns="columns" :data="alerts" :loading="loading" :empty-title="t('resource.alerts.empty')" />

    <ClusterDrawer v-model="drawerOpen" :title="selected?.message || t('resource.alerts.title')" :busy="busy" :error="error" hide-confirm @confirm="acknowledge">
      <div v-if="selected" class="alert-detail">
        <div class="detail-grid">
          <span>{{ t('resource.alerts.column.severity') }}</span><strong>{{ t(`resource.alerts.severity.${selected.severity}`) }}</strong>
          <span>{{ t('resource.alerts.column.status') }}</span><strong>{{ t(`resource.alerts.status.${selected.status}`) }}</strong>
          <span>{{ t('resource.alerts.column.started') }}</span><strong>{{ formatDate(selected.started_at) }}</strong>
          <span>{{ t('resource.alerts.rule') }}</span><strong>{{ selected.rule_name || selected.rule_id || '--' }}</strong>
        </div>
        <div class="detail-links">
          <a v-if="targetId" :href="`/resource/clusters/${targetId}`">{{ t('resource.alerts.openResource') }}</a>
          <a v-if="targetId" :href="`/resource/clusters/${targetId}/monitoring`">{{ t('resource.alerts.openMetrics') }}</a>
          <a v-if="targetId" :href="`/container/instances/logs?clusterId=${encodeURIComponent(targetId)}`">{{ t('resource.alerts.openLogs') }}</a>
          <a v-if="operationId" :href="`/resource/operations/${operationId}`">{{ t('resource.alerts.openOperation') }}</a>
          <a v-if="runbook" :href="runbook" target="_blank" rel="noopener noreferrer">{{ t('resource.alerts.openRunbook') }}</a>
        </div>
        <h4>{{ t('resource.alerts.labels') }}</h4>
        <table class="key-value"><tr v-for="[key, value] in linksRows(selected.labels)" :key="key"><td>{{ key }}</td><td>{{ value }}</td></tr></table>
        <h4>{{ t('resource.alerts.annotations') }}</h4>
        <table class="key-value"><tr v-for="[key, value] in linksRows(selected.annotations)" :key="key"><td>{{ key }}</td><td>{{ value }}</td></tr></table>
        <h4>{{ t('resource.alerts.deliveries') }}</h4>
        <p v-if="deliveriesLoading">{{ t('common.loading', 'Loading') }}</p>
        <p v-else-if="deliveriesError" class="alert-error">{{ deliveriesError }}</p>
        <p v-else-if="!deliveries.length">{{ t('resource.alerts.deliveryEmpty') }}</p>
        <table v-else class="key-value">
          <thead><tr><th>#</th><th>{{ t('resource.alerts.deliveryDestination') }}</th><th>{{ t('resource.alerts.column.status') }}</th><th>{{ t('resource.alerts.deliveryAttempts') }}</th><th>{{ t('resource.alerts.deliveryError') }}</th></tr></thead>
          <tr v-for="delivery in deliveries" :key="delivery.id">
            <td>{{ delivery.channelType }}</td><td>{{ delivery.destinationMasked }}</td>
            <td>{{ t(`resource.alerts.deliveryState.${delivery.state}`) }}</td><td>{{ delivery.attemptCount }}</td><td>{{ delivery.lastErrorClass || '--' }}</td>
          </tr>
        </table>
        <div v-if="selected.status === 'firing'" class="silence-form">
          <label>{{ t('resource.alerts.silenceDuration') }}<input v-model.number="silenceMinutes" type="number" min="1" max="10080"></label>
          <label>{{ t('resource.alerts.silenceReason') }}<input v-model.trim="silenceReason" type="text"></label>
        </div>
        <div class="detail-actions">
          <HNBButton v-if="selected.status === 'firing'" :loading="busy" @click="claim">{{ t('resource.alerts.claim') }}</HNBButton>
          <HNBButton v-if="selected.status === 'firing'" :loading="busy" @click="acknowledge">{{ t('resource.alerts.acknowledge') }}</HNBButton>
          <HNBButton v-if="selected.status === 'firing'" :loading="busy" :disabled="!silenceReason.trim()" @click="silence">{{ t('resource.alerts.silence') }}</HNBButton>
        </div>
      </div>
    </ClusterDrawer>
  </section>
</template>

<style scoped>
.alert-center { display: flex; flex-direction: column; gap: 16px; padding: 20px; }
.alert-header { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
.alert-header h2 { margin: 0; font-size: 20px; }
.alert-header p { margin: 4px 0 0; color: var(--hnb-color-text-secondary); }
.alert-filters { display: flex; gap: 16px; }
.alert-filters label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; }
.alert-filters select { min-width: 160px; padding: 6px 8px; }
.alert-error { color: var(--hnb-color-status-danger); }
.detail-grid { display: grid; grid-template-columns: 140px 1fr; gap: 8px; }
.detail-links { display: flex; flex-wrap: wrap; gap: 12px; margin: 16px 0; }
.key-value { width: 100%; border-collapse: collapse; font-size: 12px; }
.key-value td { padding: 4px 8px; border-bottom: 1px solid var(--hnb-color-border); word-break: break-all; }
.alert-open { padding: 2px 8px; border: 1px solid var(--hnb-color-border); border-radius: 4px; background: #fff; cursor: pointer; }
.detail-actions { display: flex; gap: 8px; margin-top: 16px; }
.silence-form { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-top: 16px; }
.silence-form label { display: flex; flex-direction: column; gap: 4px; font-size: 12px; }
</style>
