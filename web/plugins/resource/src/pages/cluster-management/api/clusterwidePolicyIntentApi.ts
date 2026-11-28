import { getClusterApiClient } from './clusterApi'

export interface ClusterwidePolicyReceipt {
  operationId: string
  status: string
  intentId?: string
}

function client() {
  return getClusterApiClient()
}

function correlationId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  return `ccnp-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

async function clusterVersion(clusterId: string): Promise<number> {
  const cluster = await client().get<{ expectedVersion?: number }>(`/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`)
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) throw new Error('target projection version is unavailable')
  return cluster.expectedVersion
}

async function submit(clusterId: string, kind: string, parameters: Record<string, unknown>): Promise<ClusterwidePolicyReceipt> {
  const correlation = correlationId()
  const response = await client().post<{ operationId?: string; status?: string; intentId?: string; data?: { operationId?: string; status?: string; intentId?: string } }>(
    '/api/v1/runtime-intents',
    {
      apiVersion: 'hnb.io/v1', kind,
      metadata: { idempotencyKey: `${kind.toLowerCase()}-${correlation.slice(0, 24)}`, correlationId: correlation },
      spec: { targetId: clusterId, targetKind: 'KubernetesTarget', expectedVersion: await clusterVersion(clusterId), parameters },
    },
    { headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation } },
  )
  const receipt = response.data ?? response
  if (!receipt.operationId) throw new Error('Operation was not created for the clusterwide policy intent')
  return { operationId: receipt.operationId, status: receipt.status ?? 'operationCommitted', intentId: receipt.intentId }
}

export function applyClusterwidePolicyIntent(clusterId: string, name: string, policy: Record<string, unknown>): Promise<ClusterwidePolicyReceipt> {
  return submit(clusterId, 'ApplyClusterwidePolicy', { action: 'apply', name, policy })
}

export function deleteClusterwidePolicyIntent(clusterId: string, name: string, expectedUID: string): Promise<ClusterwidePolicyReceipt> {
  return submit(clusterId, 'DeleteClusterwidePolicy', { action: 'delete', name, expectedUID })
}
