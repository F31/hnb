import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'

const validPage = {
  targets: [],
  count: 0,
  limit: 200,
  truncated: false,
  notModeled: ['policies', 'drift'],
}

describe('fleet targets api', () => {
  const get = vi.fn()
  beforeEach(async () => {
    vi.resetModules()
    get.mockReset()
    const { setFleetTargetsApiClient } = await import('../api/fleetTargetsApi')
    setFleetTargetsApiClient({ get } as unknown as ApiClient)
  })

  it('reads the per-target model from the fleet targets endpoint', async () => {
    get.mockResolvedValue({ data: validPage })
    const api = await import('../api/fleetTargetsApi')
    await expect(api.getFleetTargets()).resolves.toEqual(validPage)
    expect(get).toHaveBeenCalledWith('/api/v1/fleet/targets')
  })

  it('accepts a direct (non-enveloped) payload', async () => {
    get.mockResolvedValue(validPage)
    const api = await import('../api/fleetTargetsApi')
    await expect(api.getFleetTargets()).resolves.toEqual(validPage)
  })

  it('rejects responses that omit notModeled or required page fields', async () => {
    const api = await import('../api/fleetTargetsApi')
    for (const bad of [
      {},
      { ...validPage, notModeled: undefined },
      { ...validPage, targets: undefined },
      { ...validPage, truncated: undefined },
      { ...validPage, limit: undefined },
      { ...validPage, targets: [{ id: 'rt-a', name: 'a' }] },
      {
        ...validPage,
        targets: [{
          id: 'rt-a', name: 'a', health: {}, nodes: {}, providers: {}, delivery: {},
          attention: 'oops',
        }],
      },
    ]) {
      get.mockResolvedValue(bad)
      await expect(api.getFleetTargets()).rejects.toThrow('fleet targets response is invalid')
    }
  })
})
