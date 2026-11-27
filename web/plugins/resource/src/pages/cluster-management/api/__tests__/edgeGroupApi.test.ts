// @vitest-environment jsdom
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'

describe('edge group api', () => {
  const get = vi.fn()
  const post = vi.fn()
  const patch = vi.fn()
  beforeEach(async () => {
    vi.resetModules()
    get.mockReset()
    post.mockReset()
    patch.mockReset()
    const { setClusterApiClient } = await import('../clusterApi')
    setClusterApiClient({ get, post, patch } as unknown as ApiClient)
  })
  it('uses real tenant-scoped edge group endpoints', async () => {
    get.mockResolvedValue({ data: [{ id: 'group-a', name: 'edge-west' }] })
    patch.mockResolvedValue({ data: { id: 'group/a', name: 'edge-west', offlineGraceSeconds: 600, cachePolicy: 'purge' } })
    post.mockResolvedValue({ data: { id: 'group/a', name: 'edge-west', retiredAt: '2026-11-24T00:00:00Z' } })
    const api = await import('../edgeGroupApi')
    await expect(api.listEdgeGroups()).resolves.toHaveLength(1)
    expect(get).toHaveBeenCalledWith('/api/v1/edge-groups')
    await api.updateEdgeGroupPolicy('group/a', 600, 'purge')
    expect(patch).toHaveBeenCalledWith('/api/v1/edge-groups/group%2Fa', { offlineGraceSeconds: 600, cachePolicy: 'purge' })
    await api.retireEdgeGroup('group/a')
    expect(post).toHaveBeenCalledWith('/api/v1/edge-groups/group%2Fa:retire', {})
  })
})
