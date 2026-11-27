import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'

describe('alert api', () => {
  const get = vi.fn()
  const post = vi.fn()
  beforeEach(async () => {
    vi.resetModules()
    get.mockReset()
    post.mockReset()
    const { setAlertApiClient } = await import('../alertApi')
    setAlertApiClient({ get, post } as unknown as ApiClient)
  })
  it('lists filtered alerts and acknowledges by id', async () => {
    get.mockResolvedValue({ data: [{ id: 'alert-a', severity: 'warning', status: 'firing', labels: { tenant_id: 't' } }] })
    post.mockResolvedValue({ data: { id: 'alert-a', status: 'acknowledged' } })
    const api = await import('../alertApi')
    await expect(api.listAlerts({ severity: 'warning', status: 'firing' })).resolves.toHaveLength(1)
    expect(get).toHaveBeenCalledWith('/api/v1/alerts?severity=warning&status=firing&limit=100')
    await api.acknowledgeAlert('alert-a')
    expect(post).toHaveBeenCalledWith('/api/v1/alerts/alert-a:acknowledge', {})
    await api.claimAlert('alert-a')
    expect(post).toHaveBeenCalledWith('/api/v1/alerts/alert-a:claim', {})
    await api.silenceAlert('alert-a', 60, 'maintenance')
    expect(post).toHaveBeenCalledWith('/api/v1/alerts/alert-a:silence', { durationMinutes: 60, reason: 'maintenance' })
    get.mockResolvedValue({ data: [{ id: 'delivery-a', channelType: 'email', state: 'delivered' }] })
    await expect(api.listAlertDeliveries('alert-a')).resolves.toHaveLength(1)
    expect(get).toHaveBeenCalledWith('/api/v1/alerts/alert-a/deliveries')
  })
})
