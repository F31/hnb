import { describe, expect, it, vi } from 'vitest'
import * as storageApi from '../storageApi'

const {
  deletePersistentVolume,
  getStorageTargetHealth,
  listPersistentVolumes,
  mapPersistentVolume,
  mapPersistentVolumeClaim,
  mapStorageClass,
  setContainerStorageClient,
} = storageApi

function mockClient(overrides: Record<string, unknown> = {}) {
  return {
    get: vi.fn(), post: vi.fn(), put: vi.fn(), patch: vi.fn(), delete: vi.fn(), ...overrides,
  } as any
}

describe('storageApi Kubernetes mappers', () => {
  it('maps PersistentVolume status and claim association', () => {
    expect(mapPersistentVolume({
      metadata: { name: 'pv-a', labels: { tier: 'fast' }, annotations: { 'hnb.io/service': 'mysql' }, creationTimestamp: '2026-08-01T00:00:00Z' },
      spec: { capacity: { storage: '20Gi' }, accessModes: ['ReadWriteOnce'], persistentVolumeReclaimPolicy: 'Retain', claimRef: { name: 'data', namespace: 'default' } },
      status: { phase: 'Bound', capacity: { storage: '20Gi' } },
    })).toMatchObject({ name: 'pv-a', capacity: '20Gi', status: 'Bound', claimName: 'data', claimNamespace: 'default', service: 'mysql' })
  })

  it('reports a retained Released volume as still released and associated with its prior claim', () => {
    expect(mapPersistentVolume({
      metadata: { name: 'pv-retained', annotations: { 'hnb.io/service': 'customer-data' } },
      spec: {
        capacity: { storage: '20Gi' },
        persistentVolumeReclaimPolicy: 'Retain',
        claimRef: { name: 'database', namespace: 'production' },
      },
      status: { phase: 'Released' },
    })).toMatchObject({
      name: 'pv-retained',
      status: 'Released',
      reclaimPolicy: 'Retain',
      claimName: 'database',
      claimNamespace: 'production',
      service: 'customer-data',
    })
  })

  it('does not expose a generic PersistentVolume recycle action', () => {
    expect(storageApi).not.toHaveProperty('recyclePersistentVolume')
  })

  it('maps PersistentVolumeClaim storage bindings', () => {
    expect(mapPersistentVolumeClaim({
      metadata: { name: 'data', namespace: 'default' },
      spec: { accessModes: ['ReadWriteMany'], storageClassName: 'sc-nfs', volumeName: 'pv-a', resources: { requests: { storage: '50Gi' } } },
      status: { phase: 'Pending' },
    })).toMatchObject({ name: 'data', namespace: 'default', capacity: '50Gi', storageClassName: 'sc-nfs', volumeName: 'pv-a' })
  })

  it('maps StorageClass expansion and parameters', () => {
    expect(mapStorageClass({
      metadata: { name: 'sc-nfs' }, provisioner: 'nfs.csi.k8s.io', reclaimPolicy: 'Retain', allowVolumeExpansion: true,
      parameters: { poolPolicy: 'ec-4+2' },
    })).toMatchObject({ name: 'sc-nfs', provisioner: 'nfs.csi.k8s.io', allowVolumeExpansion: true, poolPolicy: 'ec-4+2' })
  })

  it('lists PersistentVolumes and submits typed PV deletion', async () => {
    const get = vi.fn()
      .mockResolvedValueOnce({ items: [{ metadata: { name: 'pv-a' }, status: { phase: 'Available' } }] })
      .mockResolvedValueOnce({ metadata: { uid: 'pv-uid' } })
      .mockResolvedValueOnce({ expectedVersion: 7 })
    const post = vi.fn().mockResolvedValue({ operationId: 'op-pv-delete', status: 'pending_approval' })
    setContainerStorageClient(mockClient({ get, post }))

    await expect(listPersistentVolumes('cluster-a')).resolves.toMatchObject([{ name: 'pv-a', status: 'Available' }])
    expect(get).toHaveBeenCalledWith('/api/v1/proxy/cluster-a/api/v1/persistentvolumes')

    await expect(deletePersistentVolume('cluster-a', 'pv-a')).resolves.toMatchObject({ operationId: 'op-pv-delete' })
    expect(get).toHaveBeenCalledWith('/api/v1/proxy/cluster-a/api/v1/persistentvolumes/pv-a')
    expect(get).toHaveBeenCalledWith('/api/v1/resources/clusters/cluster-a')
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'DeletePersistentVolume',
      spec: expect.objectContaining({
        targetId: 'cluster-a', expectedVersion: 7,
        parameters: { action: 'delete', name: 'pv-a', expectedUID: 'pv-uid', dataRetentionAcknowledged: 'true' },
      }),
    }), expect.anything())
  })
})

describe('PVC expansion intent', () => {
  it('reads PVC UID and target version before submitting an expansion intent', async () => {
    const get = vi.fn()
      .mockResolvedValueOnce({ metadata: { uid: 'pvc-uid' } })
      .mockResolvedValueOnce({ expectedVersion: 9 })
    const post = vi.fn().mockResolvedValue({ operationId: 'op-1', status: 'pending_approval' })
    setContainerStorageClient(mockClient({ get, post }))
    const receipt = await storageApi.expandPersistentVolumeClaim('cluster-a', 'default', 'data', '20Gi')
    expect(receipt.operationId).toBe('op-1')
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'ExpandPersistentVolumeClaim',
      spec: expect.objectContaining({
        targetId: 'cluster-a', expectedVersion: 9,
        parameters: expect.objectContaining({ action: 'expand', namespace: 'default', name: 'data', expectedUID: 'pvc-uid', requestedSize: '20Gi' }),
      }),
    }), expect.anything())
  })
})

describe('VolumeSnapshot lifecycle', () => {
  it('maps snapshots and submits create with source PVC UID', async () => {
    const get = vi.fn()
      .mockResolvedValueOnce({ items: [{ metadata: { name: 'daily', namespace: 'default', uid: 'snap-uid', creationTimestamp: '2026-11-24T00:00:00Z' }, spec: { source: { persistentVolumeClaimName: 'data' }, volumeSnapshotClassName: 'csi-snap' }, status: { readyToUse: true, restoreSize: '20Gi' } }] })
      .mockResolvedValueOnce({ metadata: { uid: 'pvc-uid' } })
      .mockResolvedValueOnce({ expectedVersion: 4 })
    const post = vi.fn().mockResolvedValue({ operationId: 'op-snap', status: 'pending_approval' })
    setContainerStorageClient(mockClient({ get, post }))
    await expect(storageApi.listVolumeSnapshots('cluster-a')).resolves.toMatchObject([{ name: 'daily', sourcePVC: 'data', ready: true, restoreSize: '20Gi' }])
    await storageApi.createVolumeSnapshotIntent('cluster-a', 'default', 'daily', 'data', 'csi-snap')
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'CreateVolumeSnapshot',
      spec: expect.objectContaining({ parameters: expect.objectContaining({ expectedPVCUID: 'pvc-uid', sourcePVC: 'data' }) }),
    }), expect.anything())
  })
})

describe('StorageClass lifecycle intents', () => {
  it('submits apply/delete through typed runtime intents', async () => {
    const get = vi.fn()
      .mockResolvedValueOnce({ expectedVersion: 7 })
      .mockResolvedValueOnce({ metadata: { uid: 'sc-uid' } })
      .mockResolvedValueOnce({ expectedVersion: 7 })
    const post = vi.fn().mockResolvedValue({ operationId: 'op-sc', status: 'pending_approval' })
    setContainerStorageClient(mockClient({ get, post }))
    await storageApi.createStorageClass('cluster-a', {
      metadata: { name: 'hnb-fast' }, provisioner: 'topolvm.io', reclaimPolicy: 'Retain',
      volumeBindingMode: 'WaitForFirstConsumer', allowVolumeExpansion: true, parameters: { fsType: 'xfs' },
    })
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'ApplyStorageClass',
      spec: expect.objectContaining({
        targetId: 'cluster-a', expectedVersion: 7, storageClassName: 'hnb-fast', storageProvisioner: 'topolvm.io',
        storageReclaimPolicy: 'Retain', storageVolumeBindingMode: 'WaitForFirstConsumer', storageAllowVolumeExpansion: true,
        storageClassParameters: { fsType: 'xfs' },
      }),
    }), expect.anything())

    await storageApi.deleteStorageClass('cluster-a', 'hnb-fast')
    expect(get).toHaveBeenCalledWith('/api/v1/proxy/cluster-a/apis/storage.k8s.io/v1/storageclasses/hnb-fast')
    expect(post).toHaveBeenLastCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'DeleteStorageClass',
      spec: expect.objectContaining({ storageClassName: 'hnb-fast', storageClassUid: 'sc-uid', expectedVersion: 7 }),
    }), expect.anything())
  })
})

describe('PVC creation intent', () => {
  it('submits typed PVC creation and preserves labels/annotations', async () => {
    const get = vi.fn()
      .mockResolvedValueOnce({ metadata: { uid: 'sc-uid' } })
      .mockResolvedValueOnce({ expectedVersion: 6 })
    const post = vi.fn().mockResolvedValue({ operationId: 'op-pvc', status: 'pending_approval' })
    setContainerStorageClient(mockClient({ get, post }))
    await storageApi.createPersistentVolumeClaim('cluster-a', 'default', {
      metadata: { name: 'data', labels: { app: 'db' }, annotations: { 'hnb.io/alias': 'database' } },
      spec: { storageClassName: 'hnb-fast', accessModes: ['ReadWriteOnce'], resources: { requests: { storage: '10Gi' } } },
    })
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'CreatePersistentVolumeClaim',
      spec: expect.objectContaining({
        targetId: 'cluster-a', expectedVersion: 6, storageClassName: 'hnb-fast', storageClassUid: 'sc-uid',
        resourceLabels: { app: 'db' }, resourceAnnotations: { 'hnb.io/alias': 'database' },
        parameters: { namespace: 'default', name: 'data', accessMode: 'ReadWriteOnce', requestedSize: '10Gi' },
      }),
    }), expect.anything())
  })
})

describe('Storage target health', () => {
  it('reads the real target metrics health summary', async () => {
    const get = vi.fn().mockResolvedValue({
      healthSummary: { healthState: 'Degraded', capacityState: 'Known', smartState: 'Unknown', signals: [], degradedResources: ['NodeDisk/disk-1'] },
    })
    setContainerStorageClient(mockClient({ get }))
    await expect(getStorageTargetHealth('cluster-a')).resolves.toMatchObject({ healthState: 'Degraded', smartState: 'Unknown' })
    expect(get).toHaveBeenCalledWith('/api/v1/storage/targets/cluster-a/metrics')
  })
})

describe('PV creation intent', () => {
  it('submits typed NFS PV creation with ownership-safe metadata', async () => {
    const get = vi.fn().mockResolvedValue({ expectedVersion: 7 })
    const post = vi.fn().mockResolvedValue({ operationId: 'op-pv-create', status: 'pending_approval' })
    setContainerStorageClient(mockClient({ get, post }))
    await storageApi.createPersistentVolume('cluster-a', {
      metadata: { name: 'pv-data', labels: { app: 'db' }, annotations: { 'hnb.io/alias': 'database' } },
      spec: {
        capacity: { storage: '10Gi' }, accessModes: ['ReadWriteOnce'], persistentVolumeReclaimPolicy: 'Retain',
        nfs: { server: 'nfs.example.test', path: '/exports/data' },
      },
    })
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'CreatePersistentVolume',
      spec: expect.objectContaining({
        targetId: 'cluster-a', expectedVersion: 7,
        resourceLabels: { app: 'db' }, resourceAnnotations: { 'hnb.io/alias': 'database' },
        parameters: { action: 'create', name: 'pv-data', capacity: '10Gi', accessMode: 'ReadWriteOnce', nfsServer: 'nfs.example.test', nfsPath: '/exports/data' },
      }),
    }), expect.anything())
  })
})
