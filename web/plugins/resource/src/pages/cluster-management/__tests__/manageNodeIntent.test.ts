import { describe, expect, it } from 'vitest'
import { buildManageNodeIntent, buildNodeRemoveIntent, buildNodeReplaceIntent } from '../api/clusterApi'
import type { ClusterSummary } from '../types/cluster'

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

describe('buildManageNodeIntent', () => {
  it('builds a typed cordon intent', () => {
    const intent = buildManageNodeIntent(cluster(), 'worker-1', 'cordon')
    expect(intent.kind).toBe('ManageNode')
    expect(intent.spec).toMatchObject({
      targetKind: 'KubernetesTarget',
      targetId: '018f6c2a-4a64-7b58-9cc3-9f70462f36c2',
      expectedVersion: 7,
      parameters: { action: 'cordon', nodeName: 'worker-1' },
    })
  })

  it('builds a drain intent and trims the node name', () => {
    const intent = buildManageNodeIntent(cluster(), '  worker-1.pool.internal  ', 'drain')
    expect(intent.spec.parameters).toEqual({ action: 'drain', nodeName: 'worker-1.pool.internal' })
  })

  it('rejects edge targets', () => {
    expect(() => buildManageNodeIntent(cluster({ kind: 'edge' }), 'worker-1', 'cordon')).toThrow(
      /KubernetesTarget/,
    )
  })

  it('rejects a missing expectedVersion', () => {
    expect(() => buildManageNodeIntent(cluster({ expectedVersion: undefined }), 'worker-1', 'cordon')).toThrow(
      /expectedVersion/,
    )
  })

  it('rejects an empty node name', () => {
    expect(() => buildManageNodeIntent(cluster(), ' ', 'uncordon')).toThrow(/nodeName/)
  })
})

describe('buildNodeRemoveIntent / buildNodeReplaceIntent', () => {
  const ssh = { provider: 'secret', scope: 'tenant', name: 'ssh-key', version: '1' }

  it('builds a remove intent with SSH ref and UID', () => {
    const intent = buildNodeRemoveIntent(cluster(), 'worker-1', 'node-uid-1', ssh)
    expect(intent.spec.sshSecretRef).toEqual(ssh)
    expect(intent.spec.parameters).toEqual({ action: 'remove', nodeName: 'worker-1', nodeUID: 'node-uid-1' })
  })

  it('builds a replace intent with replacement identity', () => {
    const intent = buildNodeReplaceIntent(cluster(), 'worker-1', 'node-uid-1', ssh, {
      name: 'worker-2',
      user: 'ubuntu',
      port: 22,
    })
    expect(intent.spec.parameters).toEqual({
      action: 'replace',
      nodeName: 'worker-1',
      nodeUID: 'node-uid-1',
      replacement: { name: 'worker-2', user: 'ubuntu', port: 22 },
    })
  })

  it('rejects remove for an edge target', () => {
    expect(() => buildNodeRemoveIntent(cluster({ kind: 'edge' }), 'worker-1', 'uid', ssh)).toThrow(/KubernetesTarget/)
  })
})
