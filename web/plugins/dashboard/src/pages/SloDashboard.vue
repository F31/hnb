<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { fetchSLO, type SLOResponse } from './sloApi'

const { t } = useI18n()
const report = ref<SLOResponse | null>(null)
const error = ref('')

function statusClass(status?: string): string {
  if (status === 'Healthy') return 'slo-status--healthy'
  if (status === 'Warning' || status === 'Degraded') return 'slo-status--warning'
  if (status === 'Expired') return 'slo-status--critical'
  return 'slo-status--unknown'
}

function statusText(status?: string): string {
  return status ? t(`dashboard.slo.status.${status}`) : t('dashboard.slo.status.Unknown')
}

function formatDate(value?: string): string {
  return value ? new Date(value).toLocaleString() : t('dashboard.slo.unknown')
}

onMounted(async () => {
  try {
    report.value = await fetchSLO()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
})
</script>

<template>
  <div class="slo-page">
    <h1>{{ t('dashboard.slo.title') }}</h1>
    <p v-if="error" class="slo-error">{{ error }}</p>
    <p v-if="!report && !error">{{ t('dashboard.common.loading') }}</p>
    <section v-if="report" class="slo-grid">
      <article class="slo-card">
        <header>
          <h2>{{ t('dashboard.slo.operations') }}</h2>
          <span :class="statusClass(report.operations.status)">{{ statusText(report.operations.status) }}</span>
        </header>
        <dl>
          <dt>{{ t('dashboard.slo.active') }}</dt><dd>{{ report.operations.active }}</dd>
          <dt>{{ t('dashboard.slo.stalled') }}</dt><dd>{{ report.operations.stalled }}</dd>
          <dt>{{ t('dashboard.slo.currentCompliance') }}</dt>
          <dd>{{ report.operations.compliancePercent === undefined ? t('dashboard.slo.unknown') : `${report.operations.compliancePercent}%` }}</dd>
          <dt>{{ t('dashboard.slo.errorBudget') }}</dt>
          <dd>{{ report.operations.rollingErrorBudgetPercent === undefined ? t('dashboard.slo.unknown') : `${report.operations.rollingErrorBudgetPercent}%` }}</dd>
          <dt>{{ t('dashboard.slo.samples') }}</dt><dd>{{ report.operations.rollingSamples }}</dd>
          <dt>{{ t('dashboard.slo.threshold') }}</dt><dd>{{ report.operations.threshold }}</dd>
        </dl>
      </article>
      <article class="slo-card">
        <header>
          <h2>{{ t('dashboard.slo.capacity') }}</h2>
          <span :class="statusClass(report.capacity.status)">{{ statusText(report.capacity.status) }}</span>
        </header>
        <dl>
          <dt>{{ t('dashboard.slo.targets') }}</dt><dd>{{ report.capacity.targets }}</dd>
          <dt>{{ t('dashboard.slo.knownCapacity') }}</dt><dd>{{ report.capacity.knownCapacity }}</dd>
          <dt>{{ t('dashboard.slo.notReported') }}</dt><dd>{{ report.capacity.notReported }}</dd>
          <dt>{{ t('dashboard.slo.observedAt') }}</dt><dd>{{ formatDate(report.capacity.observedAt) }}</dd>
        </dl>
      </article>
      <article class="slo-card">
        <header>
          <h2>{{ t('dashboard.slo.certificates') }}</h2>
          <span :class="statusClass(report.certificates.status)">{{ statusText(report.certificates.status) }}</span>
        </header>
        <dl>
          <dt>{{ t('dashboard.slo.daysRemaining') }}</dt>
          <dd>{{ report.certificates.daysRemaining === undefined ? t('dashboard.slo.unknown') : report.certificates.daysRemaining }}</dd>
          <dt>{{ t('dashboard.slo.earliestExpiry') }}</dt><dd>{{ formatDate(report.certificates.earliestExpiry) }}</dd>
        </dl>
      </article>
    </section>
    <p v-if="report" class="slo-generated">{{ t('dashboard.slo.generatedAt', { time: formatDate(report.generatedAt) }) }}</p>
  </div>
</template>

<style scoped>
.slo-page { padding: 24px; }
.slo-page h1 { margin: 0 0 20px; font-size: 20px; }
.slo-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(260px, 1fr)); gap: 16px; }
.slo-card { border: 1px solid var(--hnb-border, #d9dde7); border-radius: 8px; padding: 16px; background: var(--hnb-surface, #fff); }
.slo-card header { display: flex; justify-content: space-between; align-items: center; gap: 12px; }
.slo-card h2 { margin: 0; font-size: 15px; }
.slo-card dl { display: grid; grid-template-columns: 1fr auto; gap: 8px; margin: 16px 0 0; }
.slo-card dt { color: var(--hnb-text-secondary, #667085); }
.slo-card dd { margin: 0; font-weight: 600; }
.slo-status--healthy { color: #14804a; }
.slo-status--warning { color: #b54708; }
.slo-status--critical { color: #b42318; }
.slo-status--unknown { color: #667085; }
.slo-error { color: #b42318; }
.slo-generated { margin-top: 16px; color: #667085; font-size: 12px; }
</style>
