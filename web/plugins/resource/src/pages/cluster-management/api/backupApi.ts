/**
 * 备份恢复 service adapter。
 * 页面只依赖 typed 函数；列表读取 BFF read model，备份/恢复 plan 只生成 dry-run，写操作仍未开放。
 */
import type {
  BackupPolicy,
  BackupRepository,
  BackupTask,
  RestoreTask,
} from '../types/backup'
import {
  backupPoliciesFixture,
  backupRepositoriesFixture,
  backupTasksFixture,
  restoreTasksFixture,
} from './fixtures/backup'
import { getClusterApiClient } from './clusterApi'
import { pluginT } from './pluginI18n'

const USE_FIXTURES = import.meta.env.VITE_CLUSTER_DETAIL_USE_FIXTURES === 'true'

// ---------------------------------------------------------------------------
// 备份策略
// ---------------------------------------------------------------------------

async function listBackupItems<T>(clusterId: string, resource: string, keyword?: string): Promise<T[]> {
  const payload = await getClusterApiClient().get<{ items?: T[]; data?: { items?: T[] } }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/backups/${resource}`,
    keyword ? { params: { keyword } } : undefined,
  )
  return payload.data?.items ?? payload.items ?? []
}

export async function getBackupPolicies(
  clusterId: string,
  params: { keyword?: string } = {},
): Promise<BackupPolicy[]> {
  if (!USE_FIXTURES) return listBackupItems<BackupPolicy>(clusterId, 'policies', params.keyword)
  const kw = params.keyword?.trim().toLowerCase() ?? ''
  if (!kw) return backupPoliciesFixture
  return backupPoliciesFixture.filter((p) => p.name.toLowerCase().includes(kw))
}

export async function createBackupPolicy(_clusterId: string, payload: BackupPolicy): Promise<void> {
  if (USE_FIXTURES) {
    backupPoliciesFixture.push(payload)
    return
  }
  throw new Error(pluginT('resource.clusterMgmt.error.backupUnavailable'))
}

export async function executeBackup(_clusterId: string, _policyName: string): Promise<void> {
  if (USE_FIXTURES) return
  throw new Error(pluginT('resource.clusterMgmt.error.backupUnavailable'))
}

export async function updateBackupPolicy(
  _clusterId: string,
  _policyName: string,
  _payload: BackupPolicy,
): Promise<void> {
  if (USE_FIXTURES) return
  throw new Error(pluginT('resource.clusterMgmt.error.backupUnavailable'))
}

export async function deleteBackupPolicy(_clusterId: string, policyName: string): Promise<void> {
  if (USE_FIXTURES) {
    const idx = backupPoliciesFixture.findIndex((p) => p.name === policyName)
    if (idx >= 0) backupPoliciesFixture.splice(idx, 1)
    return
  }
  throw new Error(pluginT('resource.clusterMgmt.error.backupUnavailable'))
}

// ---------------------------------------------------------------------------
// 备份任务
// ---------------------------------------------------------------------------

export async function getBackupTasks(
  clusterId: string,
  params: { keyword?: string } = {},
): Promise<BackupTask[]> {
  if (!USE_FIXTURES) return listBackupItems<BackupTask>(clusterId, 'tasks', params.keyword)
  const kw = params.keyword?.trim().toLowerCase() ?? ''
  if (!kw) return backupTasksFixture
  return backupTasksFixture.filter((t) => t.backupFileName.toLowerCase().includes(kw))
}

// ---------------------------------------------------------------------------
// 恢复任务
// ---------------------------------------------------------------------------

export async function getRestoreTasks(
  clusterId: string,
  params: { keyword?: string } = {},
): Promise<RestoreTask[]> {
  if (!USE_FIXTURES) return listBackupItems<RestoreTask>(clusterId, 'restores', params.keyword)
  const kw = params.keyword?.trim().toLowerCase() ?? ''
  if (!kw) return restoreTasksFixture
  return restoreTasksFixture.filter((t) => t.name.toLowerCase().includes(kw))
}

export async function createRestoreTask(_clusterId: string, payload: RestoreTask): Promise<void> {
  if (USE_FIXTURES) {
    restoreTasksFixture.push(payload)
    return
  }
  throw new Error(pluginT('resource.clusterMgmt.error.backupUnavailable'))
}

// ---------------------------------------------------------------------------
// 备份存储仓库
// ---------------------------------------------------------------------------

export async function getBackupRepositories(
  clusterId: string,
  params: { keyword?: string } = {},
): Promise<BackupRepository[]> {
  if (!USE_FIXTURES) return listBackupItems<BackupRepository>(clusterId, 'repositories', params.keyword)
  const kw = params.keyword?.trim().toLowerCase() ?? ''
  if (!kw) return backupRepositoriesFixture
  return backupRepositoriesFixture.filter((r) => r.name.toLowerCase().includes(kw))
}

export async function createBackupRepository(
  _clusterId: string,
  payload: BackupRepository,
): Promise<void> {
  if (USE_FIXTURES) {
    backupRepositoriesFixture.push(payload)
    return
  }
  throw new Error(pluginT('resource.clusterMgmt.error.backupUnavailable'))
}

export interface BackupPlanStep {
  id: string
  component: string
  action: string
  description: string
}

export interface BackupPlanCheck {
  id: string
  status: 'pass' | 'blocked' | string
  message: string
}

export interface BackupPlan {
  status: 'ready' | 'blocked' | string
  components: string[]
  repository: BackupRepository
  steps: BackupPlanStep[]
  checks: BackupPlanCheck[]
}

export async function planBackup(clusterId: string, components: string[], repository: string): Promise<BackupPlan> {
  const payload = await getClusterApiClient().post<BackupPlan & { data?: BackupPlan }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/backups/plan`,
    { components, repository },
  )
  return payload.data ?? payload
}

export interface BackupRestorePlan {
  status: 'ready' | 'blocked' | string
  backupFile: string
  sourceCluster: string
  targetNamespace: string
  components: string[]
  steps: BackupPlanStep[]
  checks: BackupPlanCheck[]
}

export async function planRestore(
  clusterId: string,
  backupFile: string,
  components: string[],
  targetNamespace: string,
): Promise<BackupRestorePlan> {
  const payload = await getClusterApiClient().post<BackupRestorePlan & { data?: BackupRestorePlan }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/backups/restore-plan`,
    { backupFile, components, targetNamespace },
  )
  return payload.data ?? payload
}
