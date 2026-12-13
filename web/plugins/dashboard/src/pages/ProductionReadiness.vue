<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { fetchProductionReadiness, type ProductionReadinessResponse } from './productionReadinessApi'

const { t } = useI18n()
const report = ref<ProductionReadinessResponse | null>(null)
const error = ref('')

onMounted(async () => {
  try {
    report.value = await fetchProductionReadiness()
  } catch (err) {
    error.value = err instanceof Error ? err.message : String(err)
  }
})
</script>

<template>
  <div class="readiness-page">
    <h1>{{ t('dashboard.readiness.title') }}</h1>
    <p v-if="error" class="readiness-error">{{ error }}</p>
    <p v-if="!report && !error">{{ t('dashboard.common.loading') }}</p>
    <section v-if="report" class="readiness-body">
      <div class="readiness-verdict" :class="report.productionAuthorized ? 'authorized' : 'unauthorized'">
        <span>{{ t('dashboard.readiness.authorized') }}</span>
        <strong>{{ report.productionAuthorized ? t('dashboard.readiness.yes') : t('dashboard.readiness.no') }}</strong>
      </div>
      <p class="readiness-note">{{ t('dashboard.readiness.note') }}</p>
      <div v-if="report.reasonCodes.length" class="readiness-reasons">
        <h2>{{ t('dashboard.readiness.reasons') }}</h2>
        <ul>
          <li v-for="code in report.reasonCodes" :key="code">{{ code }}</li>
        </ul>
      </div>
      <div class="readiness-gates">
        <h2>{{ t('dashboard.readiness.gates') }}</h2>
        <table>
          <thead>
            <tr>
              <th>{{ t('dashboard.readiness.gate') }}</th>
              <th>{{ t('dashboard.readiness.status') }}</th>
              <th>{{ t('dashboard.readiness.reasonCodes') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="gate in report.gates" :key="gate.id">
              <td>{{ gate.id }}</td>
              <td>{{ gate.certified ? t('dashboard.readiness.certified') : t('dashboard.readiness.notCertified') }}</td>
              <td>{{ gate.reasonCodes.join(', ') || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </section>
  </div>
</template>

<style scoped>
.readiness-page { padding: 1rem; }
.readiness-error { color: #c62828; }
.readiness-verdict { display: flex; gap: 0.5rem; align-items: center; padding: 0.75rem; border-radius: 4px; }
.readiness-verdict.authorized { background: #e8f5e9; }
.readiness-verdict.unauthorized { background: #ffebee; }
.readiness-note { color: #666; font-size: 0.9em; }
.readiness-gates table { border-collapse: collapse; width: 100%; }
.readiness-gates th, .readiness-gates td { border: 1px solid #ddd; padding: 0.4rem 0.6rem; text-align: left; }
</style>
