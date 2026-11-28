import { describe, expect, it } from 'vitest'
import { buildAddNodesIntent } from '../api/clusterApi'
import type { ClusterSummary, SecretReference } from '../types/cluster'

function cluster(overrides: Partial<ClusterSummary> = {}): ClusterSummary {
  return {
    clusterId: '018f6c2a-4a64-7b58-9cc3-9f70462f36c2',
    displayName: 'host-cluster',
    kind: 'kubernetes',
    source: 'created',
    status: 'RUNNING',
    runtimeVersion: 'v1.36.6',
    nodeCount: 3,
    cpuTotal: '24',
    memoryTotal: '48Gi',
    capabilitySnapshot: { snapshotVersion: 1, observedAt: '2026-11-13T00:00:00Z', freshness: 'fresh' },
    tenantId: 'default',
    createdAt: '2026-11-13T00:00:00Z',
    updatedAt: '2026-11-13T00:00:00Z',
    expectedVersion: 7,
    ...overrides,
  }
}

const sshRef: SecretReference = {
  provider: 'secret',
  scope: 'tenant:default',
  name: 'host-cluster-node-add',
  version: '1',
}

describe('buildAddNodesIntent', () => {
  it('builds a typed AddNodes intent with worker-only nodes', () => {
    const intent = buildAddNodesIntent(cluster(), sshRef, ['worker-3', 'worker-4.pool.internal'])
    expect(intent.kind).toBe('AddNodesRuntimeTarget')
    expect(intent.spec).toMatchObject({
      targetKind: 'KubernetesTarget',
      targetId: '018f6c2a-4a64-7b58-9cc3-9f70462f36c2',
      expectedVersion: 7,
      sshSecretRef: sshRef,
      parameters: {
        nodes: [
          { name: 'worker-3', role: 'worker' },
          { name: 'worker-4.pool.internal', role: 'worker' },
        ],
      },
    })
  })

  it('rejects edge targets', () => {
    expect(() => buildAddNodesIntent(cluster({ kind: 'edge' }), sshRef, ['worker-3'])).toThrow(/KubernetesTarget/)
  })

  it('rejects a missing expectedVersion', () => {
    expect(() => buildAddNodesIntent(cluster({ expectedVersion: undefined }), sshRef, ['worker-3'])).toThrow(/expectedVersion/)
  })
})

describe('buildAddNodesIntent labels', () => {
  it('adds bounded node labels to each worker', () => {
    const intent = buildAddNodesIntent(cluster(), sshRef, ['worker-3'], {
      'topology.kubernetes.io/zone': 'az-1',
      'hnb.io/workload-host': 'true',
    })
    expect(((intent.spec.parameters?.nodes as Array<{ labels: Record<string, string> }>)[0].labels)).toEqual({
      'topology.kubernetes.io/zone': 'az-1',
      'hnb.io/workload-host': 'true',
    })
  })
})

describe('buildAddNodesIntent taints', () => {
  it('adds node taints to each worker', () => {
    const intent = buildAddNodesIntent(cluster(), sshRef, ['worker-3'], {}, ['dedicated=hnb:NoSchedule'])
    expect(((intent.spec.parameters?.nodes as unknown as Array<{ taints?: string[] }>)[0].taints)).toEqual(['dedicated=hnb:NoSchedule'])
  })
})
