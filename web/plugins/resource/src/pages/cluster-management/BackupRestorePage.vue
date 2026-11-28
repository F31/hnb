<script setup lang="ts">
/**
 * BackupRestorePage — 资源 > 备份恢复。
 * 四个页签：备份策略管理 / 备份任务管理 / 恢复任务管理 / 备份存储仓库。
 */
import { onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BackupPoliciesTab from './components/BackupPoliciesTab.vue'
import BackupTasksTab from './components/BackupTasksTab.vue'
import RestoreTasksTab from './components/RestoreTasksTab.vue'
import BackupRepositoriesTab from './components/BackupRepositoriesTab.vue'
import { listClusters } from './api/clusterApi'
import { getBackupRepositories, planBackup } from './api/backupApi'
import type { BackupPlan } from './api/backupApi'
import type { BackupRepository } from './types/backup'

const { t } = useI18n()
const activeTab = ref('policies')
const clusters = ref<Array<{ clusterId: string; displayName: string }>>([])
const clusterId = ref('')
const clusterError = ref('')
const planOpen = ref(false)
const planComponents = ref(['etcd', 'postgres', 'nats', 'harbor'])
const planRepository = ref('')
const planRepositories = ref<BackupRepository[]>([])
const planResult = ref<BackupPlan | null>(null)
const planError = ref('')
const planBusy = ref(false)

watch(clusterId, () => {
  planOpen.value = false
  planResult.value = null
  planRepository.value = ''
})

const tabs = [
  { key: 'policies', label: 'backupPolicies' },
  { key: 'tasks', label: 'backupTasks' },
  { key: 'restores', label: 'restoreTasks' },
  { key: 'repositories', label: 'repositories' },
]

async function openPlan(): Promise<void> {
  planOpen.value = true
  planError.value = ''
  planResult.value = null
  try {
    planRepositories.value = await getBackupRepositories(clusterId.value)
    planRepository.value = planRepositories.value.find((repo) => repo.availability === 'available')?.name ?? planRepositories.value[0]?.name ?? ''
  } catch (err) {
    planError.value = err instanceof Error ? err.message : String(err)
  }
}

async function runPlan(): Promise<void> {
  if (!planRepository.value || !planComponents.value.length) {
    planError.value = t('resource.clusterMgmt.backup.plan.required')
    return
  }
  planBusy.value = true
  planError.value = ''
  planResult.value = null
  try {
    planResult.value = await planBackup(clusterId.value, planComponents.value, planRepository.value)
  } catch (err) {
    planError.value = err instanceof Error ? err.message : String(err)
  } finally {
    planBusy.value = false
  }
}

onMounted(async () => {
  try {
    const res = await listClusters({ page: 1, pageSize: 100 })
    clusters.value = res.items.map((item) => ({ clusterId: item.clusterId, displayName: item.displayName }))
    clusterId.value = clusters.value[0]?.clusterId ?? ''
  } catch (err) {
    clusterError.value = err instanceof Error ? err.message : String(err)
  }
})
</script>

<template>
  <div class="backup-restore-page">
    <header class="page-header">
      <h2 class="page-title">{{ t('resource.clusterMgmt.backup.title') }}</h2>
      <div class="page-actions">
        <select v-model="clusterId" class="cluster-select" :aria-label="t('resource.clusterMgmt.backup.selectCluster')">
          <option v-for="cluster in clusters" :key="cluster.clusterId" :value="cluster.clusterId">{{ cluster.displayName }}</option>
        </select>
        <button type="button" class="secondary-button" :disabled="!clusterId" @click="openPlan">{{ t('resource.clusterMgmt.backup.plan.action') }}</button>
      </div>
    </header>
    <p v-if="clusterError" class="page-error" role="alert">{{ clusterError }}</p>
    <section v-if="planOpen" class="plan-panel" :aria-label="t('resource.clusterMgmt.backup.plan.title')">
      <h3>{{ t('resource.clusterMgmt.backup.plan.title') }}</h3>
      <div class="plan-fields">
        <label>{{ t('resource.clusterMgmt.backup.plan.repository') }}
          <select v-model="planRepository">
            <option v-for="repo in planRepositories" :key="repo.name" :value="repo.name">{{ repo.name }} ({{ repo.availability }})</option>
          </select>
        </label>
        <label v-for="component in ['etcd', 'postgres', 'nats', 'harbor']" :key="component" class="plan-check">
          <input v-model="planComponents" type="checkbox" :value="component" />{{ component }}
        </label>
      </div>
      <p v-if="planError" class="page-error" role="alert">{{ planError }}</p>
      <div class="form-actions">
        <button type="button" class="primary-button" :disabled="planBusy" @click="runPlan">{{ t('resource.clusterMgmt.backup.plan.run') }}</button>
        <button type="button" class="secondary-button" @click="planOpen = false">{{ t('resource.clusterMgmt.backup.plan.close') }}</button>
      </div>
      <template v-if="planResult">
        <p class="plan-status" :class="planResult.status">{{ t(`resource.clusterMgmt.backup.plan.${planResult.status}`) }}</p>
        <ul v-for="check in planResult.checks" :key="check.id" class="plan-checks">
          <li :class="check.status">{{ check.message }}</li>
        </ul>
        <ol class="plan-steps">
          <li v-for="step in planResult.steps" :key="step.id"><strong>{{ step.component }}</strong>: {{ step.description }}</li>
        </ol>
      </template>
    </section>

    <nav class="backup-tabs" role="tablist" :aria-label="t('resource.clusterMgmt.backup.title')">
      <button
        v-for="tab in tabs"
        :key="tab.key"
        type="button"
        class="backup-tab"
        :class="{ active: activeTab === tab.key }"
        @click="activeTab = tab.key"
      >
        {{ t(`resource.clusterMgmt.backup.tab.${tab.label}`) }}
      </button>
    </nav>

    <BackupPoliciesTab v-if="activeTab === 'policies'" :cluster-id="clusterId" />
    <BackupTasksTab v-else-if="activeTab === 'tasks'" :cluster-id="clusterId" />
    <RestoreTasksTab v-else-if="activeTab === 'restores'" :cluster-id="clusterId" />
    <BackupRepositoriesTab v-else :cluster-id="clusterId" />
  </div>
</template>

<style scoped>
.backup-restore-page {
  display: flex;
  flex-direction: column;
  gap: 12px;
  background: var(--hnb-color-bg-surface, #fff);
  border: 1px solid var(--hnb-color-border, #e2e7ef);
  border-radius: var(--hnb-radius-md, 6px);
  padding: 18px 20px;
}
.page-header { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.cluster-select { padding: 7px 10px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: var(--hnb-radius-sm, 4px); background: var(--hnb-color-bg-elevated, #f6f8fb); color: var(--hnb-color-text-primary, #12172a); }
.page-actions { display: flex; align-items: center; gap: 8px; }
.page-error { margin: 0; color: var(--hnb-color-danger, #c0392b); font-size: 13px; }
.plan-panel { display: flex; flex-direction: column; gap: 10px; padding: 12px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: var(--hnb-radius-md, 6px); background: var(--hnb-color-bg-elevated, #f6f8fb); }
.plan-panel h3 { margin: 0; font-size: 15px; }
.plan-fields { display: flex; align-items: center; gap: 14px; flex-wrap: wrap; }
.plan-fields label { display: flex; align-items: center; gap: 6px; font-size: 13px; }
.plan-fields select { padding: 6px 8px; border: 1px solid var(--hnb-color-border, #e2e7ef); border-radius: var(--hnb-radius-sm, 4px); }
.plan-check input { accent-color: var(--hnb-color-primary, #2f6fed); }
.plan-status { margin: 0; font-size: 13px; font-weight: 600; }
.plan-status.ready { color: var(--hnb-color-success, #14804a); }
.plan-status.blocked { color: var(--hnb-color-danger, #c0392b); }
.plan-checks { margin: 0; padding-left: 18px; font-size: 13px; }
.plan-checks .blocked { color: var(--hnb-color-danger, #c0392b); }
.plan-steps { margin: 0; padding-left: 20px; font-size: 13px; line-height: 1.6; }
.page-title { margin: 0; font-size: 18px; font-weight: 600; color: var(--hnb-color-text-primary, #12172a); }
.backup-tabs {
  display: flex;
  gap: 4px;
  border-bottom: 1px solid var(--hnb-color-border, #e2e7ef);
  flex-wrap: wrap;
}
.backup-tab {
  position: relative;
  padding: 8px 16px;
  border: 0;
  background: transparent;
  color: var(--hnb-color-text-secondary, #5b6675);
  font-size: 14px;
  cursor: pointer;
}
.backup-tab:hover { color: var(--hnb-color-primary, #2f6fed); }
.backup-tab.active { color: var(--hnb-color-primary, #2f6fed); font-weight: 600; }
.backup-tab.active::after {
  content: '';
  position: absolute;
  left: 8px;
  right: 8px;
  bottom: -1px;
  height: 2px;
  background: var(--hnb-color-primary, #2f6fed);
}
</style>
