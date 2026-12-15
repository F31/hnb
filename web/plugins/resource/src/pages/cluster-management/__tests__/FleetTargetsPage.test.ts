import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'
import { setFleetTargetsApiClient, type FleetTargetsPage, type FleetTargetRow } from '../api/fleetTargetsApi'
import FleetTargetsPageView from '../FleetTargetsPage.vue'
import { createTestI18n, stubApiClient } from './testUtils'

const targetA: FleetTargetRow = {
  id: 'rt-a',
  name: 'edge-a',
  displayName: 'Edge A',
  targetType: 'edge_runtime',
  connectionType: 'agent',
  agentVersion: '1.2.0',
  health: {
    lifecycle: 'RUNNING',
    health: 'DEGRADED',
    connectivity: 'connected',
    freshness: 'stale',
    lastKnownStateAt: '2026-12-15T08:00:00Z',
    observedAt: null,
  },
  nodes: { total: 3, ready: 2, notReady: 1 },
  providers: { degraded: 1 },
  delivery: { bindings: 4, ready: 3, notReady: 1 },
  attention: ['health_degraded', 'freshness_stale'],
}

const targetB: FleetTargetRow = {
  id: 'rt-b',
  name: 'k8s-b',
  displayName: '',
  targetType: 'kubernetes',
  connectionType: 'direct',
  agentVersion: '',
  health: {
    lifecycle: 'UNRECOGNIZED_STATE',
    health: 'MYSTERY_HEALTH',
    connectivity: 'UNKNOWN',
    freshness: 'UNRECOGNIZED_FRESHNESS',
    lastKnownStateAt: null,
    observedAt: '2026-12-15T08:00:00Z',
  },
  nodes: { total: 0, ready: 0, notReady: 0 },
  providers: { degraded: 0 },
  delivery: { bindings: 0, ready: 0, notReady: 0 },
  attention: [],
}

const page: FleetTargetsPage = {
  targets: [targetA, targetB],
  count: 2,
  limit: 200,
  truncated: true,
  notModeled: ['policies', 'drift'],
}

function mountPage() {
  return mount(FleetTargetsPageView, {
    global: { plugins: [createTestI18n('en-US')] },
  })
}

describe('FleetTargetsPage', () => {
  let get: ReturnType<typeof vi.fn>

  beforeEach(() => {
    vi.resetModules()
    get = vi.fn()
    setFleetTargetsApiClient(stubApiClient({ get: get as unknown as ApiClient['get'] }))
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('renders stored target health verbatim and declares unmodeled dimensions', async () => {
    get.mockResolvedValue({ data: page })
    const wrapper = mountPage()
    await flushPromises()

    expect(get).toHaveBeenCalledWith('/api/v1/fleet/targets')
    const text = wrapper.text()
    expect(text).toContain('Edge A')
    expect(text).toContain('edge-a')
    expect(text).toContain('RUNNING')
    expect(text).toContain('DEGRADED')
    expect(text).toContain('stale')
    expect(text).toContain('1.2.0')
    // Unknown/unrecognized values are displayed as stored, not coerced.
    expect(text).toContain('UNRECOGNIZED_STATE')
    expect(text).toContain('MYSTERY_HEALTH')
    expect(text).toContain('UNRECOGNIZED_FRESHNESS')
    expect(text).toContain('Targets: 2')
    expect(text).toContain('Needs attention: 1')

    const rows = wrapper.findAll('[data-testid="fleet-target-row"]')
    expect(rows).toHaveLength(2)
    const firstRowTags = rows[0].findAll('.attention-tag').map((tag) => tag.text())
    expect(firstRowTags).toEqual(['health_degraded', 'freshness_stale'])

    const notModeled = wrapper.find('[data-testid="fleet-not-modeled"]')
    expect(notModeled.exists()).toBe(true)
    expect(notModeled.text()).toContain('policies')
    expect(notModeled.text()).toContain('drift')
    expect(notModeled.text()).toContain('not an empty array')
    expect(wrapper.find('[data-testid="fleet-all-modeled"]').exists()).toBe(false)

    const headers = wrapper.findAll('th').map((th) => th.text().toLowerCase()).join(' ')
    expect(headers).not.toContain('policies')
    expect(headers).not.toContain('drift')

    const truncated = wrapper.find('[data-testid="fleet-truncated"]')
    expect(truncated.exists()).toBe(true)
    expect(truncated.text()).toContain('200')
    expect(wrapper.text()).toContain('not summarized')
  })

  it('renders an explicit empty state and all-modeled notice without inventing rows', async () => {
    get.mockResolvedValue({
      targets: [],
      count: 0,
      limit: 200,
      truncated: false,
      notModeled: [],
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="fleet-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="fleet-all-modeled"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="fleet-target-row"]')).toHaveLength(0)
    expect(wrapper.find('[data-testid="fleet-truncated"]').exists()).toBe(false)
  })

  it('shows an error and retries successfully instead of rendering an empty fleet', async () => {
    get.mockRejectedValueOnce(new Error('query failed'))
    const wrapper = mountPage()
    await flushPromises()
    const error = wrapper.find('[data-testid="fleet-error"]')
    expect(error.exists()).toBe(true)
    expect(error.text()).toContain('query failed')
    expect(wrapper.find('[data-testid="fleet-empty"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="fleet-all-modeled"]').exists()).toBe(false)

    get.mockResolvedValueOnce({ data: page })
    await error.find('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="fleet-error"]').exists()).toBe(false)
    expect(wrapper.findAll('[data-testid="fleet-target-row"]')).toHaveLength(2)
    expect(wrapper.find('[data-testid="fleet-not-modeled"]').exists()).toBe(true)
  })

  it('fails closed when the response omits notModeled instead of claiming all modeled', async () => {
    get.mockResolvedValue({
      targets: [targetA],
      count: 1,
      limit: 200,
      truncated: false,
    })
    const wrapper = mountPage()
    await flushPromises()
    expect(wrapper.find('[data-testid="fleet-error"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('fleet targets response is invalid')
    expect(wrapper.find('[data-testid="fleet-all-modeled"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="fleet-empty"]').exists()).toBe(false)
  })
})
