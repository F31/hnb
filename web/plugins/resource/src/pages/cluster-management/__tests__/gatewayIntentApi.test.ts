import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'

describe('gateway intent api', () => {
  const get = vi.fn()
  const post = vi.fn()

  beforeEach(async () => {
    vi.resetModules()
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ expectedVersion: 7 })
    post.mockResolvedValue({ operationId: 'op-1', status: 'pending_approval' })
    const { setClusterApiClient } = await import('../api/clusterApi')
    setClusterApiClient({ get, post } as unknown as ApiClient)
  })

  it('submits a Gateway apply intent with validated class and listener', async () => {
    const { applyGatewayIntent } = await import('../api/gatewayIntentApi')
    await applyGatewayIntent('cluster-a', {
      namespace: 'default', name: 'edge', gatewayClassName: 'traefik',
      listeners: [{ name: 'http', port: 80, protocol: 'HTTP' }],
    })
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'ApplyGateway',
      spec: expect.objectContaining({
        targetId: 'cluster-a', targetKind: 'KubernetesTarget', expectedVersion: 7,
        parameters: expect.objectContaining({ action: 'apply', gatewayClassName: 'traefik', namespace: 'default', name: 'edge' }),
      }),
    }), expect.anything())
  })

  it('reads resource UID before delete and rollback', async () => {
    get.mockResolvedValueOnce({ metadata: { uid: 'uid-1' } }).mockResolvedValueOnce({ expectedVersion: 7 })
    const { deleteGatewayIntent } = await import('../api/gatewayIntentApi')
    await deleteGatewayIntent('cluster-a', 'HTTPRoute', 'default', 'web')
    expect(post).toHaveBeenCalledWith('/api/v1/runtime-intents', expect.objectContaining({
      kind: 'DeleteHTTPRoute',
      spec: expect.objectContaining({ parameters: expect.objectContaining({ expectedUID: 'uid-1' }) }),
    }), expect.anything())
  })
})
