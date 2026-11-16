import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  applyNetworkPolicyIntent,
  deleteNetworkPolicyIntent,
  rollbackNetworkPolicyIntent,
  previewNetworkPolicy,
  setNetworkPolicyIntentClient,
} from '../networkPolicyIntentApi'

const policy = {
  name: 'allow-web',
  namespace: 'default',
  description: 'web',
  podSelector: { app: 'web' },
  policyTypes: ['Ingress'] as Array<'Ingress' | 'Egress'>,
  ingress: [{ namespace: 'frontend', port: 8080, protocol: 'TCP' as const }],
  egress: [],
}

describe('network policy intent api', () => {
  const get = vi.fn()
  const post = vi.fn()

  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    setNetworkPolicyIntentClient({ get, post, put: vi.fn(), patch: vi.fn(), delete: vi.fn() } as never)
  })

  it('previews through the BFF', async () => {
    post.mockResolvedValue({ data: { policyTypes: ['Ingress'], warnings: [], existing: false, ownership: 'none', digest: 'sha256:x' } })
    const preview = await previewNetworkPolicy('cluster-a', policy)
    expect(preview.ownership).toBe('none')
    expect(post).toHaveBeenCalledWith('/api/v1/resources/clusters/cluster-a/network-policies:preview', expect.objectContaining({
      namespace: 'default', name: 'allow-web', podSelector: { app: 'web' },
    }))
  })

  it('previews then submits a typed apply intent', async () => {
    get.mockResolvedValue({ expectedVersion: 7 })
    post
      .mockResolvedValueOnce({ data: { policyTypes: ['Ingress'], warnings: [], existing: false, ownership: 'none', digest: 'sha256:x' } })
      .mockResolvedValueOnce({ operationId: 'op-1', status: 'operationCommitted' })
    const receipt = await applyNetworkPolicyIntent('cluster-a', policy)
    expect(receipt.operationId).toBe('op-1')
    expect(post.mock.calls[1][0]).toBe('/api/v1/runtime-intents')
    expect(post.mock.calls[1][1]).toMatchObject({ kind: 'ApplyNetworkPolicy', spec: { targetId: 'cluster-a', expectedVersion: 7 } })
  })

  it('fetches the UID then submits a rollback intent', async () => {
    get.mockResolvedValueOnce({ metadata: { uid: 'uid-1' } }).mockResolvedValueOnce({ expectedVersion: 7 })
    post.mockResolvedValue({ operationId: 'op-3', status: 'operationCommitted' })
    const receipt = await rollbackNetworkPolicyIntent('cluster-a', 'default', 'allow-web')
    expect(receipt.operationId).toBe('op-3')
    expect(post.mock.calls[0][1]).toMatchObject({ kind: 'RollbackNetworkPolicy', spec: { parameters: { action: 'rollback', expectedUID: 'uid-1' } } })
  })

  it('fetches the UID then submits a delete intent', async () => {
    get.mockResolvedValueOnce({ metadata: { uid: 'uid-1' } }).mockResolvedValueOnce({ expectedVersion: 7 })
    post.mockResolvedValue({ operationId: 'op-2', status: 'operationCommitted' })
    const receipt = await deleteNetworkPolicyIntent('cluster-a', 'default', 'allow-web')
    expect(receipt.operationId).toBe('op-2')
    expect(post.mock.calls[0][1]).toMatchObject({ kind: 'DeleteNetworkPolicy', spec: { parameters: { action: 'delete', expectedUID: 'uid-1' } } })
  })
})
