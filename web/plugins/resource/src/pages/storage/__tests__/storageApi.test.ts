import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'
import { setClusterApiClient } from '../../cluster-management/api/clusterApi'
import {
  getStorageOverview,
  createStorageBackend,
  createStorageOffering,
  getStorageTargetInventory,
  importStorageClassBinding,
  deleteStorageBackend,
  deleteStorageBinding,
  reconcileStorageBinding,
  deleteStorageOffering,
  listStorageAlertRules,
  listStorageBackends,
  listStorageOfferingBindings,
  listStorageOfferings,
  listStorageProviderSchemas,
} from '../storageApi'
import { formatCapacity } from '../storagePresentation'

describe('storage read adapter', () => {
  const get = vi.fn<ApiClient['get']>()
  const post = vi.fn<ApiClient['post']>()
  const del = vi.fn<ApiClient['delete']>()

  beforeEach(() => {
    get.mockReset()
    get.mockResolvedValue({})
    post.mockReset()
    post.mockResolvedValue({})
    del.mockReset()
    del.mockResolvedValue(undefined)
    setClusterApiClient({ get, post, delete: del } as unknown as ApiClient)
  })

  it('uses only the dedicated storage overview and collection endpoints', async () => {
    await Promise.all([
      getStorageOverview(),
      listStorageBackends(),
      listStorageProviderSchemas(),
      listStorageOfferings(),
      listStorageAlertRules(),
      listStorageOfferingBindings('offering/a'),
    ])

    expect(get.mock.calls.map(([path]) => path)).toEqual([
      '/api/v1/storage/overview',
      '/api/v1/storage/backends',
      '/api/v1/storage/provider-schemas',
      '/api/v1/storage/offerings',
      '/api/v1/storage/alert-rules',
      '/api/v1/storage/offerings/offering%2Fa/bindings',
    ])
  })

  it('submits only typed configuration and SecretReference metadata', async () => {
    await createStorageBackend({
      providerType: 'nfs',
      providerSchemaVersion: '1.0.0',
      backendId: 'primary',
      displayName: 'Primary NFS',
      secretReference: { provider: 'platform-secrets', scope: 'tenant:tenant-a', name: 'nfs-primary' },
      attributes: { server: 'nfs.internal', exportPath: '/workloads', readOnly: false },
    })

    expect(post).toHaveBeenCalledOnce()
    const [path, payload, config] = post.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/backends')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
    expect(JSON.stringify(payload)).not.toMatch(/secretValue|password|token/)
  })

  it('reads a target StorageClass inventory and imports a pinned binding', async () => {
    await getStorageTargetInventory('target/a')
    expect(get).toHaveBeenCalledWith('/api/v1/storage/targets/target%2Fa/inventory?kind=StorageClass')

    await importStorageClassBinding('offering/a', {
      targetId: 'target-a',
      targetVersion: 9,
      storageClassName: 'fast',
      storageClassUid: 'uid-a',
      storageClassResourceVersion: '42',
    })
    expect(post).toHaveBeenCalledOnce()
    const [path, payload, config] = post.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/offerings/offering%2Fa/bindings/intents/import')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
    expect(payload).toMatchObject({ targetId: 'target-a', targetVersion: 9, storageClassUid: 'uid-a' })
  })

  it('deletes a backend with If-Match and an idempotency key', async () => {
    await deleteStorageBackend('backend/a', 4)

    expect(del).toHaveBeenCalledOnce()
    const [path, config] = del.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/backends/backend%2Fa')
    expect(config.headers['If-Match']).toBe('"4"')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
  })

  it('creates an offering with typed fields and an idempotency key', async () => {
    await createStorageOffering({
      name: 'fast-block',
      serviceMode: 'Block',
      consumptionModel: 'KubernetesPersistentVolume',
      accessModes: ['ReadWriteOnce'],
      volumeExpansion: 'Supported',
      snapshots: 'Supported',
      clones: 'Unknown',
      protectionClass: 'standard',
    })

    expect(post).toHaveBeenCalledOnce()
    const [path, payload, config] = post.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/offerings')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
    expect(payload).toMatchObject({ name: 'fast-block', consumptionModel: 'KubernetesPersistentVolume' })
  })

  it('deletes a binding with If-Match and an idempotency key', async () => {
    await deleteStorageBinding('binding/a', 3)
    expect(del).toHaveBeenCalledOnce()
    const [path, config] = del.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/bindings/binding%2Fa')
    expect(config.headers['If-Match']).toBe('"3"')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
  })

  it('reconciles a binding with If-Match, targetVersion and an idempotency key', async () => {
    await reconcileStorageBinding('binding/a', 3, 11)
    expect(post).toHaveBeenCalledOnce()
    const [path, payload, config] = post.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/bindings/binding%2Fa/intents/reconcile')
    expect(config.headers['If-Match']).toBe('"3"')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
    expect(payload).toEqual({ targetVersion: 11 })
  })

  it('deletes an offering with If-Match and an idempotency key', async () => {
    await deleteStorageOffering('offering/a', 2)

    expect(del).toHaveBeenCalledOnce()
    const [path, config] = del.mock.calls[0]!
    expect(path).toBe('/api/v1/storage/offerings/offering%2Fa')
    expect(config.headers['If-Match']).toBe('"2"')
    expect(config.headers['Idempotency-Key']).toBeTruthy()
  })
})

describe('capacity presentation', () => {
  it('formats known byte values without changing their meaning', () => {
    expect(formatCapacity('Known', 2 * 1024 ** 4)).toBe('2 TiB')
    expect(formatCapacity('Known', 0)).toBe('0 B')
  })

  it.each(['Elastic', 'Unknown', 'NotReported'] as const)(
    'preserves the %s state instead of displaying zero',
    (status) => {
      expect(formatCapacity(status, 0)).toBe(status)
    },
  )

  it('does not invent a value for an incomplete Known report', () => {
    expect(formatCapacity('Known')).toBe('Known')
  })
})
