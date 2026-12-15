<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { getFleetTargets, type FleetTargetsPage } from './api/fleetTargetsApi'

const { t } = useI18n()
const page = ref<FleetTargetsPage | null>(null)
const loading = ref(false)
const error = ref('')

const attentionCount = computed(
  () => page.value?.targets.filter((target) => target.attention.length > 0).length ?? 0,
)

function display(value: string | null | undefined): string {
  return value && value.trim() ? value : '—'
}

async function load(): Promise<void> {
  loading.value = true
  error.value = ''
  try {
    page.value = await getFleetTargets()
  } catch (err) {
    page.value = null
    error.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <section class="fleet-targets-page">
    <header class="page-head">
      <div>
        <h1>{{ t('resource.fleetTargets.title') }}</h1>
        <p class="hint">{{ t('resource.fleetTargets.desc') }}</p>
      </div>
      <button type="button" class="refresh" :disabled="loading" @click="load">
        {{ t('resource.fleetTargets.refresh') }}
      </button>
    </header>

    <div v-if="loading" class="state" data-testid="fleet-loading">
      {{ t('resource.fleetTargets.loading') }}
    </div>

    <div v-else-if="error" class="state error" role="alert" data-testid="fleet-error">
      <span>{{ t('resource.fleetTargets.loadError') }}: {{ error }}</span>
      <button type="button" @click="load">{{ t('resource.fleetTargets.retry') }}</button>
    </div>

    <template v-else-if="page">
      <div
        v-if="page.notModeled.length"
        class="notice not-modeled"
        role="status"
        data-testid="fleet-not-modeled"
      >
        <strong>{{ t('resource.fleetTargets.notModeledTitle') }}</strong>
        <span>{{ t('resource.fleetTargets.notModeledHint') }}</span>
        <ul>
          <li v-for="item in page.notModeled" :key="item">{{ item }}</li>
        </ul>
      </div>
      <div v-else class="notice" role="status" data-testid="fleet-all-modeled">
        {{ t('resource.fleetTargets.allModeled') }}
      </div>

      <div v-if="page.truncated" class="notice warn" role="status" data-testid="fleet-truncated">
        {{ t('resource.fleetTargets.truncated', { limit: page.limit }) }}
      </div>

      <div class="summary">
        <span>{{ t('resource.fleetTargets.count', { count: page.count }) }}</span>
        <span :class="{ warn: attentionCount > 0 }">
          {{ t('resource.fleetTargets.withAttention', { count: attentionCount }) }}
        </span>
      </div>

      <div v-if="!page.targets.length" class="state" data-testid="fleet-empty">
        {{ t('resource.fleetTargets.empty') }}
      </div>

      <div v-else class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>{{ t('resource.fleetTargets.col.name') }}</th>
              <th>{{ t('resource.fleetTargets.col.type') }}</th>
              <th>{{ t('resource.fleetTargets.col.connection') }}</th>
              <th>{{ t('resource.fleetTargets.col.agent') }}</th>
              <th>{{ t('resource.fleetTargets.col.lifecycle') }}</th>
              <th>{{ t('resource.fleetTargets.col.health') }}</th>
              <th>{{ t('resource.fleetTargets.col.connectivity') }}</th>
              <th>{{ t('resource.fleetTargets.col.freshness') }}</th>
              <th>{{ t('resource.fleetTargets.col.nodes') }}</th>
              <th>{{ t('resource.fleetTargets.col.providers') }}</th>
              <th>{{ t('resource.fleetTargets.col.delivery') }}</th>
              <th>{{ t('resource.fleetTargets.col.attention') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="target in page.targets"
              :key="target.id"
              data-testid="fleet-target-row"
            >
              <td>
                <div class="target-name">{{ display(target.displayName || target.name) }}</div>
                <code>{{ target.name }}</code>
              </td>
              <td>{{ display(target.targetType) }}</td>
              <td>{{ display(target.connectionType) }}</td>
              <td>{{ display(target.agentVersion) }}</td>
              <td>{{ display(target.health.lifecycle) }}</td>
              <td>{{ display(target.health.health) }}</td>
              <td>{{ display(target.health.connectivity) }}</td>
              <td>{{ display(target.health.freshness) }}</td>
              <td>
                {{ target.nodes.ready }}/{{ target.nodes.total }}
                <span class="sub">{{ t('resource.fleetTargets.notReady') }} {{ target.nodes.notReady }}</span>
              </td>
              <td>{{ target.providers.degraded }}</td>
              <td>
                {{ target.delivery.ready }}/{{ target.delivery.bindings }}
                <span class="sub">{{ t('resource.fleetTargets.notReady') }} {{ target.delivery.notReady }}</span>
              </td>
              <td>
                <template v-if="target.attention.length">
                  <span
                    v-for="reason in target.attention"
                    :key="reason"
                    class="attention-tag"
                  >{{ reason }}</span>
                </template>
                <template v-else>—</template>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>

<style scoped>
.fleet-targets-page { display: flex; flex-direction: column; gap: 14px; }
.page-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
.page-head h1 { margin: 0 0 6px; font-size: 20px; }
.hint { margin: 0; color: var(--hnb-color-text-secondary, #5b6675); font-size: 13px; }
.refresh, .state button { padding: 6px 12px; border: 1px solid var(--hnb-color-border, #d6dce6); border-radius: 6px; background: var(--hnb-color-bg-surface, #fff); cursor: pointer; }
.state { padding: 20px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 8px; color: var(--hnb-color-text-secondary, #5b6675); }
.state.error { display: flex; gap: 12px; align-items: center; color: var(--hnb-color-danger, #c0392b); border-color: var(--hnb-color-danger, #c0392b); }
.notice { padding: 10px 12px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: 8px; font-size: 13px; }
.notice.not-modeled { border-color: var(--hnb-color-warning, #b54708); background: rgba(181, 71, 8, 0.06); }
.notice.warn { color: var(--hnb-color-warning, #b54708); }
.notice ul { display: flex; flex-wrap: wrap; gap: 8px; margin: 6px 0 0; padding: 0; list-style: none; }
.notice li { padding: 1px 6px; border-radius: 4px; background: rgba(0, 0, 0, 0.06); font-family: monospace; }
.summary { display: flex; gap: 18px; font-size: 13px; color: var(--hnb-color-text-secondary, #5b6675); }
.summary .warn { color: var(--hnb-color-warning, #b54708); }
.table-wrap { overflow-x: auto; }
table { width: 100%; border-collapse: collapse; font-size: 13px; }
th, td { padding: 8px 10px; border-bottom: 1px solid var(--hnb-color-border, #e2e7ef); text-align: left; vertical-align: top; }
th { white-space: nowrap; color: var(--hnb-color-text-secondary, #5b6675); font-weight: 500; }
.target-name { font-weight: 600; }
code { color: var(--hnb-color-text-secondary, #5b6675); }
.sub { display: block; color: var(--hnb-color-text-secondary, #5b6675); font-size: 12px; }
.attention-tag { display: inline-block; margin: 0 4px 4px 0; padding: 1px 6px; border-radius: 4px; background: rgba(192, 57, 43, 0.1); color: var(--hnb-color-danger, #c0392b); white-space: nowrap; }
</style>
