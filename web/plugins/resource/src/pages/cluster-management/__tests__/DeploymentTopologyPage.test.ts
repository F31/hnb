import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { ApiClient } from '@hnb/types'
import { setClusterApiClient } from '../api/clusterApi'
import DeploymentTopologyPage from '../DeploymentTopologyPage.vue'
import { createTestI18n, stubApiClient } from './testUtils'

let apiClient: ApiClient

beforeEach(() => {
  const get = vi.fn(async <T,>(url: string) => {
    if (url.includes('/topology/plan')) {
      return { topology: 'ha3n', minWorkers: 2, status: 'blocked', counts: { controlPlane: 1, workers: 1, workloadHosts: 1, fused: 1, zones: 2 }, checks: [], actions: [{ id: 'add-workers', kind: 'add-workers', count: 1, description: 'Add workers', executable: true }] } as T
    }
    if (url.includes('/topology/spec')) {
      return { clusterId: 'cluster-a', topology: 'ha3n', minWorkers: 2, specVersion: 1, persisted: true } as T
    }
    if (url.includes('/topology/preflight')) {
      return {
        topology: 'ha3n', minWorkers: 2, status: 'warning',
        counts: { controlPlane: 1, workers: 1, workloadHosts: 1, fused: 1, zones: 2 },
        checks: [{ id: 'worker-count', status: 'blocked', message: 'worker nodes: 1 (requires >=3)' }],
      } as T
    }
    if (url.includes('/nodes')) {
      return {
        items: [
          { nodeId: 'n1', name: 'cp-1', role: 'controller', status: 'Ready', ipAddress: '10.0.0.1', os: 'Ubuntu', arch: 'amd64', cpuAllocatable: '4', memoryAllocatable: '8Gi', kubeletVersion: 'v1.30', zone: 'az-1', fused: true, workloadHost: true, lastHeartbeatAt: 'now' },
          { nodeId: 'n2', name: 'worker-1', role: 'worker', status: 'Ready', ipAddress: '10.0.0.2', os: 'Ubuntu', arch: 'amd64', cpuAllocatable: '4', memoryAllocatable: '8Gi', kubeletVersion: 'v1.30', zone: 'az-2', lastHeartbeatAt: 'now' },
        ],
        total: 2,
      } as T
    }
    return {
      items: [{ clusterId: 'cluster-a', displayName: 'Cluster A', kind: 'kubernetes', source: 'created', status: 'RUNNING', runtimeVersion: '1.30', nodeCount: 2, cpuTotal: '8', memoryTotal: '16Gi', capabilitySnapshot: { snapshotVersion: 1, observedAt: 'now' }, tenantId: 'tenant-a', createdAt: 'now', updatedAt: 'now' }],
      total: 1,
    } as T
  })
  apiClient = stubApiClient({ get: get as unknown as ApiClient['get'] })
  setClusterApiClient(apiClient)
})

afterEach(() => {
  vi.restoreAllMocks()
})

describe('DeploymentTopologyPage', () => {
  it('renders read-only cluster topology and node role summary', async () => {
    const wrapper = mount(DeploymentTopologyPage, {
      global: { plugins: [createTestI18n('en-US')], stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('Deployment Topology')
    expect(wrapper.text()).toContain('Cluster A')
    expect(wrapper.text()).toContain('Control Plane')
    expect(wrapper.text()).toContain('Workers')
    expect(wrapper.text()).toContain('Fused')
    expect(wrapper.text()).toContain('Zones')
    expect(wrapper.text()).toContain('Topology draft')
    expect(wrapper.text()).toContain('Topology change plan')
    expect(wrapper.text()).toContain('Add Workers')
    expect(wrapper.text()).toContain('Topology preflight')
    expect(wrapper.text()).toContain('worker-count')
    expect(wrapper.text()).toContain('Read-only topology snapshot')
  })
})
