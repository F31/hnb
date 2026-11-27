import type { ApiClient } from '@hnb/types'

export type StorageAccessMode = 'ReadWriteOnce' | 'ReadWriteMany' | 'ReadOnlyMany'
export type VolumeStatus = 'Available' | 'Bound' | 'Released' | 'Pending' | 'Failed' | string

export interface PersistentVolume {
  name: string
  capacity: string
  status: VolumeStatus
  accessModes: StorageAccessMode[]
  reclaimPolicy: string
  claimName: string
  claimNamespace: string
  service: string
  storageClassName: string
  createdAt: string
  labels: Record<string, string>
}

export interface PersistentVolumeClaim {
  name: string
  uid: string
  namespace: string
  status: VolumeStatus
  capacity: string
  accessModes: StorageAccessMode[]
  storageClassName: string
  volumeName: string
  service: string
  createdAt: string
  labels: Record<string, string>
}

export interface StorageClassInfo {
  name: string
  provisioner: string
  reclaimPolicy: string
  allowVolumeExpansion: boolean
  poolPolicy: string
  createdAt: string
  parameters: Record<string, string>
  labels: Record<string, string>
}

interface K8sListEnvelope {
  items?: unknown[]
}

let apiClient: ApiClient | null = null
const USE_FIXTURES = import.meta.env.VITE_CLUSTER_DETAIL_USE_FIXTURES === 'true'

export function setContainerStorageClient(client: ApiClient): void {
  apiClient = client
}

function client(): ApiClient {
  if (!apiClient) throw new Error('container storage api client is not initialized')
  return apiClient
}

function proxyUrl(clusterId: string, path: string): string {
  return `/api/v1/proxy/${encodeURIComponent(clusterId)}/${path.replace(/^\//, '')}`
}

function record(value: unknown): Record<string, any> {
  return value && typeof value === 'object' ? value as Record<string, any> : {}
}

function labels(value: unknown): Record<string, string> {
  const source = record(value)
  return Object.fromEntries(Object.entries(source).map(([key, item]) => [key, String(item)]))
}

function accessModes(value: unknown): StorageAccessMode[] {
  if (!Array.isArray(value)) return []
  return value.filter((item): item is StorageAccessMode => ['ReadWriteOnce', 'ReadWriteMany', 'ReadOnlyMany'].includes(String(item)))
}

export function mapPersistentVolume(raw: unknown): PersistentVolume {
  const item = record(raw)
  const metadata = record(item.metadata)
  const spec = record(item.spec)
  const status = record(item.status)
  const claimRef = record(spec.claimRef)
  const annotations = record(metadata.annotations)
  return {
    name: String(metadata.name ?? ''),
    capacity: String(record(status.capacity).storage ?? record(spec.capacity).storage ?? '--'),
    status: String(status.phase ?? 'Available'),
    accessModes: accessModes(spec.accessModes),
    reclaimPolicy: String(spec.persistentVolumeReclaimPolicy ?? 'Retain'),
    claimName: String(claimRef.name ?? ''),
    claimNamespace: String(claimRef.namespace ?? ''),
    service: String(annotations['hnb.io/service'] ?? ''),
    storageClassName: String(spec.storageClassName ?? ''),
    createdAt: String(metadata.creationTimestamp ?? ''),
    labels: labels(metadata.labels),
  }
}

export function mapPersistentVolumeClaim(raw: unknown): PersistentVolumeClaim {
  const item = record(raw)
  const metadata = record(item.metadata)
  const spec = record(item.spec)
  const status = record(item.status)
  const annotations = record(metadata.annotations)
  return {
    name: String(metadata.name ?? ''), uid: String(metadata.uid ?? ''),
    namespace: String(metadata.namespace ?? ''),
    status: String(status.phase ?? 'Pending'),
    capacity: String(record(status.capacity).storage ?? record(spec.resources).requests?.storage ?? '--'),
    accessModes: accessModes(spec.accessModes),
    storageClassName: String(spec.storageClassName ?? ''),
    volumeName: String(spec.volumeName ?? ''),
    service: String(annotations['hnb.io/service'] ?? ''),
    createdAt: String(metadata.creationTimestamp ?? ''),
    labels: labels(metadata.labels),
  }
}

export function mapStorageClass(raw: unknown): StorageClassInfo {
  const item = record(raw)
  const metadata = record(item.metadata)
  const parameters = labels(item.parameters)
  return {
    name: String(metadata.name ?? ''),
    provisioner: String(item.provisioner ?? ''),
    reclaimPolicy: String(item.reclaimPolicy ?? 'Delete'),
    allowVolumeExpansion: Boolean(item.allowVolumeExpansion),
    poolPolicy: String(parameters.poolPolicy ?? parameters.pool ?? ''),
    createdAt: String(metadata.creationTimestamp ?? ''),
    parameters,
    labels: labels(metadata.labels),
  }
}

export async function listPersistentVolumes(clusterId: string): Promise<PersistentVolume[]> {
  if (USE_FIXTURES) {
    const { persistentVolumesFixture } = await import('./fixtures/storage')
    return persistentVolumesFixture.map((item) => ({ ...item, labels: { ...item.labels } }))
  }
  const data = await client().get<K8sListEnvelope>(proxyUrl(clusterId, 'api/v1/persistentvolumes'))
  return (data.items ?? []).map(mapPersistentVolume)
}

export async function listPersistentVolumeClaims(clusterId: string): Promise<PersistentVolumeClaim[]> {
  if (USE_FIXTURES) {
    const { persistentVolumeClaimsFixture } = await import('./fixtures/storage')
    return persistentVolumeClaimsFixture.map((item) => ({ ...item, labels: { ...item.labels } }))
  }
  const data = await client().get<K8sListEnvelope>(proxyUrl(clusterId, 'api/v1/persistentvolumeclaims'))
  return (data.items ?? []).map(mapPersistentVolumeClaim)
}

export async function listStorageClasses(clusterId: string): Promise<StorageClassInfo[]> {
  if (USE_FIXTURES) {
    const { storageClassesFixture } = await import('./fixtures/storage')
    return storageClassesFixture.map((item) => ({ ...item, labels: { ...item.labels }, parameters: { ...item.parameters } }))
  }
  const data = await client().get<K8sListEnvelope>(proxyUrl(clusterId, 'apis/storage.k8s.io/v1/storageclasses'))
  return (data.items ?? []).map(mapStorageClass)
}


export type StorageHealthState = 'Healthy' | 'Degraded' | 'Unknown' | 'NotApplicable'

export interface StorageTargetHealthSummary {
  healthState: StorageHealthState
  capacityState: StorageHealthState
  smartState: StorageHealthState
  signals: Array<{ resourceKind: string; resourceUid: string; metricKind: string; state: string; source?: string; freshness?: string; reason?: string }>
  degradedResources: string[]
}

const unknownStorageHealth: StorageTargetHealthSummary = {
  healthState: 'Unknown', capacityState: 'Unknown', smartState: 'Unknown', signals: [], degradedResources: [],
}

export async function getStorageTargetHealth(clusterId: string): Promise<StorageTargetHealthSummary> {
  if (USE_FIXTURES) return unknownStorageHealth
  const data = await client().get<{ healthSummary?: StorageTargetHealthSummary }>(`/api/v1/storage/targets/${encodeURIComponent(clusterId)}/metrics`)
  return data.healthSummary ?? unknownStorageHealth
}

export async function createPersistentVolume(clusterId: string, resource: unknown): Promise<PVCExpansionReceipt> {
  if (USE_FIXTURES) {
    const { persistentVolumesFixture } = await import('./fixtures/storage')
    persistentVolumesFixture.unshift({ ...mapPersistentVolume(resource), status: 'Available', createdAt: new Date().toISOString() })
    return { operationId: `fixture-pv-create-${Date.now().toString(36)}`, status: 'pending_approval' }
  }
  const item = record(resource)
  const metadata = record(item.metadata)
  const spec = record(item.spec)
  const nfs = record(spec.nfs)
  const name = String(metadata.name ?? '').trim()
  const capacity = String(record(spec.capacity).storage ?? '').trim()
  const accessModes = Array.isArray(spec.accessModes) ? spec.accessModes.map(String) : []
  const nfsServer = String(nfs.server ?? '').trim()
  const nfsPath = String(nfs.path ?? '').trim()
  if (!name || !capacity || !nfsServer || !nfsPath || accessModes.length !== 1) throw new Error('PV creation requires name, capacity, one access mode, and an NFS source')
  if (nfs.readOnly === true) throw new Error('Read-only NFS PersistentVolumes are not supported by the lifecycle intent')
  const reclaimPolicy = String(spec.persistentVolumeReclaimPolicy ?? 'Retain')
  if (reclaimPolicy !== 'Retain') throw new Error('PersistentVolumes can only be created with Retain reclaim policy')
  const labels = stringRecord(metadata.labels)
  const annotations = stringRecord(metadata.annotations)
  return submitStorageIntent(clusterId, 'CreatePersistentVolume', {
    action: 'create', name, capacity, accessMode: accessModes[0], nfsServer, nfsPath,
  }, {
    ...(Object.keys(labels).length ? { resourceLabels: labels } : {}),
    ...(Object.keys(annotations).length ? { resourceAnnotations: annotations } : {}),
  })
}

export async function createPersistentVolumeClaim(clusterId: string, namespace: string, resource: unknown): Promise<void> {
  if (USE_FIXTURES) {
    const { persistentVolumeClaimsFixture } = await import('./fixtures/storage')
    const item = mapPersistentVolumeClaim(resource)
    persistentVolumeClaimsFixture.unshift({ ...item, namespace, status: 'Pending', createdAt: new Date().toISOString() })
    return
  }
  const item = record(resource)
  const metadata = record(item.metadata)
  const spec = record(item.spec)
  const storageClassName = String(spec.storageClassName ?? '')
  const name = String(metadata.name ?? '')
  const accessModes = Array.isArray(spec.accessModes) ? spec.accessModes.map(String) : []
  const accessMode = accessModes[0] ?? ''
  const requests = record(record(spec.resources).requests)
  const requestedSize = String(requests.storage ?? '')
  if (!name || !storageClassName || !accessMode || !requestedSize) throw new Error('PVC create request is incomplete')
  const classInfo = await client().get<{ metadata?: { uid?: string } }>(proxyUrl(clusterId, `apis/storage.k8s.io/v1/storageclasses/${encodeURIComponent(storageClassName)}`))
  const storageClassUID = classInfo.metadata?.uid ?? ''
  if (!storageClassUID) throw new Error('StorageClass UID is unavailable')
  const cluster = await client().get<{ expectedVersion?: number }>(`/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`)
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) throw new Error('target projection version is unavailable')
  const labels = stringRecord(metadata.labels)
  const annotations = stringRecord(metadata.annotations)
  const correlation = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function' ? crypto.randomUUID() : `pvc-create-${Date.now().toString(36)}`
  await client().post('/api/v1/runtime-intents', {
    apiVersion: 'hnb.io/v1', kind: 'CreatePersistentVolumeClaim',
    metadata: { idempotencyKey: `createpersistentvolumeclaim-${correlation.slice(0, 24)}`, correlationId: correlation },
    spec: {
      targetId: clusterId, targetKind: 'KubernetesTarget', expectedVersion: cluster.expectedVersion,
      storageClassName, storageClassUid: storageClassUID,
      resourceLabels: labels, resourceAnnotations: annotations,
      parameters: { namespace, name, accessMode, requestedSize },
    },
  }, { headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation } })
}

function stringRecord(value: unknown): Record<string, string> {
  const raw = record(value)
  const result: Record<string, string> = {}
  for (const [key, item] of Object.entries(raw)) {
    if (typeof item === 'string') result[key] = item
  }
  return result
}

export async function createStorageClass(clusterId: string, resource: unknown): Promise<void> {
  if (USE_FIXTURES) {
    const { storageClassesFixture } = await import('./fixtures/storage')
    storageClassesFixture.unshift({ ...mapStorageClass(resource), createdAt: new Date().toISOString() })
    return
  }
  const item = record(resource)
  const metadata = record(item.metadata)
  const name = String(metadata.name ?? '').trim()
  const parameters = record(item.parameters)
  const classParameters: Record<string, string> = {}
  for (const [key, value] of Object.entries(parameters)) {
    if (typeof value === 'string') classParameters[key] = value
  }
  await submitStorageClassIntent(clusterId, 'ApplyStorageClass', {
    storageClassName: name,
    storageProvisioner: String(item.provisioner ?? ''),
    storageReclaimPolicy: String(item.reclaimPolicy ?? ''),
    storageVolumeBindingMode: String(item.volumeBindingMode ?? ''),
    storageAllowVolumeExpansion: Boolean(item.allowVolumeExpansion),
    storageClassParameters: classParameters,
  })
}

export async function deletePersistentVolume(clusterId: string, name: string): Promise<PVCExpansionReceipt> {
  if (USE_FIXTURES) {
    const { persistentVolumesFixture } = await import('./fixtures/storage')
    const index = persistentVolumesFixture.findIndex((item) => item.name === name)
    if (index >= 0) persistentVolumesFixture.splice(index, 1)
    return { operationId: `fixture-pv-delete-${Date.now().toString(36)}`, status: 'pending_approval' }
  }
  const uid = await resourceUID(clusterId, `api/v1/persistentvolumes/${encodeURIComponent(name)}`)
  return submitStorageIntent(clusterId, 'DeletePersistentVolume', {
    action: 'delete', name, expectedUID: uid, dataRetentionAcknowledged: 'true',
  })
}

export async function deletePersistentVolumeClaim(clusterId: string, namespace: string, name: string): Promise<void> {
  if (USE_FIXTURES) {
    const { persistentVolumeClaimsFixture } = await import('./fixtures/storage')
    const index = persistentVolumeClaimsFixture.findIndex((item) => item.namespace === namespace && item.name === name)
    if (index >= 0) persistentVolumeClaimsFixture.splice(index, 1)
    return
  }
  await client().delete(proxyUrl(clusterId, `api/v1/namespaces/${encodeURIComponent(namespace)}/persistentvolumeclaims/${encodeURIComponent(name)}`))
}

export async function deleteStorageClass(clusterId: string, name: string): Promise<void> {
  if (USE_FIXTURES) {
    const { storageClassesFixture } = await import('./fixtures/storage')
    const index = storageClassesFixture.findIndex((item) => item.name === name)
    if (index >= 0) storageClassesFixture.splice(index, 1)
    return
  }
  const existing = await client().get<{ metadata?: { uid?: string } }>(proxyUrl(clusterId, `apis/storage.k8s.io/v1/storageclasses/${encodeURIComponent(name)}`))
  const uid = existing.metadata?.uid ?? ''
  if (!uid) throw new Error('StorageClass UID is unavailable')
  await submitStorageClassIntent(clusterId, 'DeleteStorageClass', { storageClassName: name, storageClassUid: uid })
}

async function submitStorageClassIntent(clusterId: string, kind: 'ApplyStorageClass' | 'DeleteStorageClass', spec: Record<string, unknown>): Promise<void> {
  const cluster = await client().get<{ expectedVersion?: number }>(`/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`)
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) throw new Error('target projection version is unavailable')
  const correlation = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function' ? crypto.randomUUID() : `storage-class-${Date.now().toString(36)}`
  await client().post('/api/v1/runtime-intents', {
    apiVersion: 'hnb.io/v1', kind,
    metadata: { idempotencyKey: `${kind.toLowerCase()}-${correlation.slice(0, 24)}`, correlationId: correlation },
    spec: { targetId: clusterId, targetKind: 'KubernetesTarget', expectedVersion: cluster.expectedVersion, ...spec },
  }, { headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation } })
}

export type StorageResourceKind = 'pv' | 'pvc' | 'storageClass'

export async function updateStorageLabels(
  clusterId: string,
  kind: StorageResourceKind,
  name: string,
  resourceLabels: Record<string, string>,
  namespace = '',
): Promise<void> {
  if (USE_FIXTURES) {
    const fixtures = await import('./fixtures/storage')
    const items: Array<PersistentVolume | PersistentVolumeClaim | StorageClassInfo> = kind === 'pv'
      ? fixtures.persistentVolumesFixture
      : kind === 'pvc'
        ? fixtures.persistentVolumeClaimsFixture
        : fixtures.storageClassesFixture
    const item = items.find((candidate) => candidate.name === name && (kind !== 'pvc' || ('namespace' in candidate && candidate.namespace === namespace)))
    if (item) item.labels = { ...resourceLabels }
    return
  }
  const path = kind === 'pv'
    ? `api/v1/persistentvolumes/${encodeURIComponent(name)}`
    : kind === 'pvc'
      ? `api/v1/namespaces/${encodeURIComponent(namespace)}/persistentvolumeclaims/${encodeURIComponent(name)}`
      : `apis/storage.k8s.io/v1/storageclasses/${encodeURIComponent(name)}`
  await client().patch(
    proxyUrl(clusterId, path),
    { metadata: { labels: resourceLabels } },
    { headers: { 'Content-Type': 'application/merge-patch+json' } },
  )
}

export interface PVCExpansionReceipt {
  operationId: string
  status: string
  intentId?: string
}

export async function expandPersistentVolumeClaim(
  clusterId: string,
  namespace: string,
  name: string,
  requestedSize: string,
): Promise<PVCExpansionReceipt> {
  if (USE_FIXTURES) {
    const item = (await import('./fixtures/storage')).persistentVolumeClaimsFixture.find((pvc) => pvc.name === name && pvc.namespace === namespace)
    if (!item) throw new Error('PVC fixture was not found')
    item.capacity = requestedSize
    return { operationId: 'fixture-pvc-expand', status: 'succeeded' }
  }
  const existing = await client().get<{ metadata?: { uid?: string } }>(proxyUrl(clusterId, `api/v1/namespaces/${encodeURIComponent(namespace)}/persistentvolumeclaims/${encodeURIComponent(name)}`))
  const uid = existing.metadata?.uid ?? ''
  if (!uid) throw new Error('PVC UID is unavailable')
  const cluster = await client().get<{ expectedVersion?: number }>(`/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`)
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) throw new Error('target projection version is unavailable')
  const correlation = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function' ? crypto.randomUUID() : `pvc-${Date.now().toString(36)}`
  const response = await client().post<{
    operationId?: string
    status?: string
    intentId?: string
    data?: { operationId?: string; status?: string; intentId?: string }
  }>('/api/v1/runtime-intents', {
    apiVersion: 'hnb.io/v1',
    kind: 'ExpandPersistentVolumeClaim',
    metadata: { idempotencyKey: `pvc-expand-${correlation.slice(0, 24)}`, correlationId: correlation },
    spec: {
      targetId: clusterId,
      targetKind: 'KubernetesTarget',
      expectedVersion: cluster.expectedVersion,
      parameters: { action: 'expand', namespace, name, expectedUID: uid, requestedSize },
    },
  }, { headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation } })
  const receipt = response.data ?? response
  if (!receipt.operationId) throw new Error('Operation was not created for PVC expansion')
  return { operationId: receipt.operationId, status: receipt.status ?? 'operationCommitted', intentId: receipt.intentId }
}

export interface VolumeSnapshot {
  name: string
  namespace: string
  uid: string
  sourcePVC: string
  className: string
  ready: boolean
  restoreSize: string
  createdAt: string
}

export interface VolumeSnapshotClassInfo {
  name: string
  driver: string
}

function storageIntentReceipt(response: { operationId?: string; status?: string; intentId?: string; data?: { operationId?: string; status?: string; intentId?: string } }): PVCExpansionReceipt {
  const receipt = response.data ?? response
  if (!receipt.operationId) throw new Error('Operation was not created for the storage intent')
  return { operationId: receipt.operationId, status: receipt.status ?? 'operationCommitted', intentId: receipt.intentId }
}

async function submitStorageIntent(clusterId: string, kind: string, parameters: Record<string, unknown>, metadata?: { resourceLabels?: Record<string, string>; resourceAnnotations?: Record<string, string> }): Promise<PVCExpansionReceipt> {
  if (USE_FIXTURES) throw new Error('storage lifecycle intents are unavailable in fixture mode')
  const cluster = await client().get<{ expectedVersion?: number }>(`/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`)
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) throw new Error('target projection version is unavailable')
  const correlation = typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function' ? crypto.randomUUID() : `storage-${Date.now().toString(36)}`
  const response = await client().post<{ operationId?: string; status?: string; intentId?: string; data?: { operationId?: string; status?: string; intentId?: string } }>('/api/v1/runtime-intents', {
    apiVersion: 'hnb.io/v1',
    kind,
    metadata: { idempotencyKey: `${kind.toLowerCase()}-${correlation.slice(0, 24)}`, correlationId: correlation },
    spec: { targetId: clusterId, targetKind: 'KubernetesTarget', expectedVersion: cluster.expectedVersion, parameters, ...metadata },
  }, { headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation } })
  return storageIntentReceipt(response)
}

async function resourceUID(clusterId: string, path: string): Promise<string> {
  const existing = await client().get<{ metadata?: { uid?: string } }>(proxyUrl(clusterId, path))
  const uid = existing.metadata?.uid ?? ''
  if (!uid) throw new Error('resource UID is unavailable')
  return uid
}

export function mapVolumeSnapshot(raw: unknown): VolumeSnapshot {
  const item = record(raw)
  const metadata = record(item.metadata)
  const spec = record(item.spec)
  const status = record(item.status)
  return {
    name: String(metadata.name ?? ''), namespace: String(metadata.namespace ?? ''), uid: String(metadata.uid ?? ''),
    sourcePVC: String(record(spec.source).persistentVolumeClaimName ?? ''), className: String(spec.volumeSnapshotClassName ?? ''),
    ready: Boolean(status.readyToUse), restoreSize: String(status.restoreSize ?? ''), createdAt: String(metadata.creationTimestamp ?? ''),
  }
}

export async function listVolumeSnapshots(clusterId: string): Promise<VolumeSnapshot[]> {
  if (USE_FIXTURES) return []
  const data = await client().get<{ items?: unknown[] }>(proxyUrl(clusterId, 'apis/snapshot.storage.k8s.io/v1/volumesnapshots'))
  return (data.items ?? []).map(mapVolumeSnapshot)
}

export async function listVolumeSnapshotClasses(clusterId: string): Promise<VolumeSnapshotClassInfo[]> {
  if (USE_FIXTURES) return []
  const data = await client().get<{ items?: unknown[] }>(proxyUrl(clusterId, 'apis/snapshot.storage.k8s.io/v1/volumesnapshotclasses'))
  return (data.items ?? []).map((raw) => ({ name: String(record(record(raw).metadata).name ?? ''), driver: String(record(raw).driver ?? '') }))
}

export async function createVolumeSnapshotIntent(clusterId: string, namespace: string, name: string, sourcePVC: string, snapshotClassName: string): Promise<PVCExpansionReceipt> {
  const sourceUID = await resourceUID(clusterId, `api/v1/namespaces/${encodeURIComponent(namespace)}/persistentvolumeclaims/${encodeURIComponent(sourcePVC)}`)
  return submitStorageIntent(clusterId, 'CreateVolumeSnapshot', { action: 'create', namespace, name, sourcePVC, snapshotClassName, expectedPVCUID: sourceUID })
}

export async function restoreVolumeSnapshotIntent(clusterId: string, namespace: string, snapshotName: string, name: string, storageClassName: string, size?: string): Promise<PVCExpansionReceipt> {
  const snapshotUID = await resourceUID(clusterId, `apis/snapshot.storage.k8s.io/v1/namespaces/${encodeURIComponent(namespace)}/volumesnapshots/${encodeURIComponent(snapshotName)}`)
  return submitStorageIntent(clusterId, 'RestoreVolumeSnapshot', { action: 'restore', namespace, snapshotName, name, storageClassName, expectedSnapshotUID: snapshotUID, ...(size ? { size } : {}) })
}

export async function deleteVolumeSnapshotIntent(clusterId: string, namespace: string, name: string): Promise<PVCExpansionReceipt> {
  const uid = await resourceUID(clusterId, `apis/snapshot.storage.k8s.io/v1/namespaces/${encodeURIComponent(namespace)}/volumesnapshots/${encodeURIComponent(name)}`)
  return submitStorageIntent(clusterId, 'DeleteVolumeSnapshot', { action: 'delete', namespace, name, expectedUID: uid })
}

export async function clonePersistentVolumeClaimIntent(clusterId: string, namespace: string, sourcePVC: string, name: string, storageClassName: string, size?: string): Promise<PVCExpansionReceipt> {
  const sourceUID = await resourceUID(clusterId, `api/v1/namespaces/${encodeURIComponent(namespace)}/persistentvolumeclaims/${encodeURIComponent(sourcePVC)}`)
  return submitStorageIntent(clusterId, 'ClonePersistentVolumeClaim', { action: 'clone', namespace, name, sourcePVC, storageClassName, expectedPVCUID: sourceUID, ...(size ? { size } : {}) })
}

export async function deletePersistentVolumeClaimIntent(clusterId: string, namespace: string, name: string, mode: 'retain' | 'delete', dataCleanupAuthorized: boolean): Promise<PVCExpansionReceipt> {
  const uid = await resourceUID(clusterId, `api/v1/namespaces/${encodeURIComponent(namespace)}/persistentvolumeclaims/${encodeURIComponent(name)}`)
  return submitStorageIntent(clusterId, 'DeletePersistentVolumeClaim', { action: 'delete', namespace, name, expectedUID: uid, mode, ...(mode === 'delete' && dataCleanupAuthorized ? { dataCleanupAuthorized: 'true' } : {}) })
}
