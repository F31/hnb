import type { ApiClient } from '@hnb/types'
import type {
  StorageAlertRule,
  StorageBackendList,
  StorageClassBindingList,
  StorageOverview,
  ProviderBackendSchemaList,
  StorageBackend,
  StorageBackendInput,
  WorkloadStorageOffering,
  WorkloadStorageOfferingInput,
  WorkloadStorageOfferingList,
} from '@hnb/contracts/storage'
import { getClusterApiClient } from '../cluster-management/api/clusterApi'

const STORAGE_PATH = '/api/v1/storage'

function client(): ApiClient {
  return getClusterApiClient()
}

export function getStorageOverview(): Promise<StorageOverview> {
  return client().get<StorageOverview>(`${STORAGE_PATH}/overview`)
}

export function listStorageBackends(): Promise<StorageBackendList> {
  return client().get<StorageBackendList>(`${STORAGE_PATH}/backends`)
}

export function listStorageProviderSchemas(): Promise<ProviderBackendSchemaList> {
  return client().get<ProviderBackendSchemaList>(`${STORAGE_PATH}/provider-schemas`)
}

export function createStorageBackend(input: StorageBackendInput): Promise<StorageBackend> {
  return client().post<StorageBackend>(`${STORAGE_PATH}/backends`, input, {
    headers: { 'Idempotency-Key': crypto.randomUUID() },
  })
}

export function deleteStorageBackend(id: string, version: number): Promise<void> {
  return client().delete<void>(`${STORAGE_PATH}/backends/${encodeURIComponent(id)}`, {
    headers: {
      'If-Match': `"${version}"`,
      'Idempotency-Key': crypto.randomUUID(),
    },
  })
}

export function listStorageOfferings(): Promise<WorkloadStorageOfferingList> {
  return client().get<WorkloadStorageOfferingList>(`${STORAGE_PATH}/offerings`)
}

export function createStorageOffering(input: WorkloadStorageOfferingInput): Promise<WorkloadStorageOffering> {
  return client().post<WorkloadStorageOffering>(`${STORAGE_PATH}/offerings`, input, {
    headers: { 'Idempotency-Key': crypto.randomUUID() },
  })
}

export function deleteStorageBinding(id: string, version: number): Promise<void> {
  return client().delete<void>(`${STORAGE_PATH}/bindings/${encodeURIComponent(id)}`, {
    headers: {
      'If-Match': `"${version}"`,
      'Idempotency-Key': crypto.randomUUID(),
    },
  })
}

export function reconcileStorageBinding(id: string, version: number, targetVersion: number): Promise<unknown> {
  return client().post<unknown>(`${STORAGE_PATH}/bindings/${encodeURIComponent(id)}/intents/reconcile`, { targetVersion }, {
    headers: {
      'If-Match': `"${version}"`,
      'Idempotency-Key': crypto.randomUUID(),
    },
  })
}

export function deleteStorageOffering(id: string, version: number): Promise<void> {
  return client().delete<void>(`${STORAGE_PATH}/offerings/${encodeURIComponent(id)}`, {
    headers: {
      'If-Match': `"${version}"`,
      'Idempotency-Key': crypto.randomUUID(),
    },
  })
}

export interface StorageClassInventoryItem {
  uid: string
  resourceVersion: string
  name: string
  provisioner: string
  isDefault: boolean
  freshness: 'Fresh' | 'Stale' | 'Unknown'
  observedAt: string
}

export interface StorageTargetInventory {
  targetId: string
  freshness: 'Fresh' | 'Stale' | 'Unknown'
  observedAt: string
  storageClasses: StorageClassInventoryItem[]
}

export function getStorageTargetInventory(targetId: string): Promise<StorageTargetInventory> {
  return client().get<StorageTargetInventory>(`${STORAGE_PATH}/targets/${encodeURIComponent(targetId)}/inventory?kind=StorageClass`)
}

export interface ImportStorageClassBindingInput {
  targetId: string
  targetVersion: number
  storageClassName: string
  storageClassUid: string
  storageClassResourceVersion: string
}

export function importStorageClassBinding(offeringId: string, input: ImportStorageClassBindingInput): Promise<unknown> {
  return client().post<unknown>(`${STORAGE_PATH}/offerings/${encodeURIComponent(offeringId)}/bindings/intents/import`, input, {
    headers: { 'Idempotency-Key': crypto.randomUUID() },
  })
}

export function listStorageOfferingBindings(offeringId: string): Promise<StorageClassBindingList> {
  return client().get<StorageClassBindingList>(`${STORAGE_PATH}/offerings/${encodeURIComponent(offeringId)}/bindings`)
}

export interface StorageAlertRuleList {
  schemaVersion: string
  items: StorageAlertRule[]
}

/** 存储告警规则列表：后端 GET /api/v1/storage/alert-rules 为真实实现 */
export function listStorageAlertRules(): Promise<StorageAlertRuleList> {
  return client().get<StorageAlertRuleList>(`${STORAGE_PATH}/alert-rules`)
}
