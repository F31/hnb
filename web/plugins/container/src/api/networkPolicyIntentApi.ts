/**
 * NetworkPolicy preview + RuntimeIntent submission (G4).
 * Browser never writes the target directly for policy lifecycle.
 */
import type { ApiClient } from '@hnb/types'

export type NetworkPolicyType = 'Ingress' | 'Egress'
export type NetworkProtocol = 'TCP' | 'UDP' | 'SCTP'

export interface NetworkPolicyRuleInput {
  namespace: string
  port?: number
  protocol: NetworkProtocol
}

export interface NetworkPolicyInput {
  name: string
  namespace: string
  description?: string
  podSelector: Record<string, string>
  policyTypes: NetworkPolicyType[]
  ingress: NetworkPolicyRuleInput[]
  egress: NetworkPolicyRuleInput[]
}

export interface NetworkPolicyPreviewResult {
  policyTypes: NetworkPolicyType[]
  warnings: string[]
  existing: boolean
  ownership: 'none' | 'managed' | 'unmanaged' | 'foreign'
  digest: string
}

export interface NetworkPolicyIntentReceipt {
  operationId: string
  status: string
  intentId?: string
}

let apiClient: ApiClient | null = null

export function setNetworkPolicyIntentClient(client: ApiClient): void {
  apiClient = client
}

function client(): ApiClient {
  if (!apiClient) throw new Error('network policy intent api client is not initialized')
  return apiClient
}

function clusterPath(clusterId: string, suffix: string): string {
  return `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}${suffix}`
}

function unwrap<T>(payload: T | { data?: T }): T {
  return (payload as { data?: T }).data ?? (payload as T)
}

function policyParameters(policy: NetworkPolicyInput): Record<string, unknown> {
  const rules = (items: NetworkPolicyRuleInput[]) => items.map((item) => ({
    namespace: item.namespace,
    ...(item.port ? { port: item.port } : {}),
    protocol: item.protocol,
  }))
  return {
    action: 'apply',
    namespace: policy.namespace,
    name: policy.name,
    ...(policy.description ? { description: policy.description } : {}),
    podSelector: policy.podSelector,
    policyTypes: policy.policyTypes,
    ingress: rules(policy.ingress),
    egress: rules(policy.egress),
  }
}

async function clusterVersion(clusterId: string): Promise<number> {
  const cluster = await client().get<{ expectedVersion?: number }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`,
  )
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) {
    throw new Error('target projection version is unavailable')
  }
  return cluster.expectedVersion
}

function correlationId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  return `np-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

async function submitIntent(
  clusterId: string,
  kind: 'ApplyNetworkPolicy' | 'DeleteNetworkPolicy' | 'RollbackNetworkPolicy',
  parameters: Record<string, unknown>,
): Promise<NetworkPolicyIntentReceipt> {
  const correlation = correlationId()
  const envelope = {
    apiVersion: 'hnb.io/v1',
    kind,
    metadata: {
      idempotencyKey: `${kind.toLowerCase()}-${correlation.slice(0, 24)}`,
      correlationId: correlation,
    },
    spec: {
      targetId: clusterId,
      targetKind: 'KubernetesTarget',
      expectedVersion: await clusterVersion(clusterId),
      parameters,
    },
  }
  const response = await client().post<{
    operationId?: string
    status?: string
    intentId?: string
    data?: { operationId?: string; status?: string; intentId?: string }
  }>('/api/v1/runtime-intents', envelope, {
    headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation },
  })
  const receipt = response.data ?? response
  if (!receipt.operationId) throw new Error('Operation was not created for the network policy intent')
  return { operationId: receipt.operationId, status: receipt.status ?? 'operationCommitted', intentId: receipt.intentId }
}

export async function previewNetworkPolicy(
  clusterId: string,
  policy: NetworkPolicyInput,
): Promise<NetworkPolicyPreviewResult> {
  const parameters = policyParameters(policy)
  delete parameters.action
  const payload = await client().post<NetworkPolicyPreviewResult | { data: NetworkPolicyPreviewResult }>(
    clusterPath(clusterId, '/network-policies:preview'),
    parameters,
  )
  return unwrap(payload)
}

export async function applyNetworkPolicyIntent(
  clusterId: string,
  policy: NetworkPolicyInput,
): Promise<NetworkPolicyIntentReceipt> {
  await previewNetworkPolicy(clusterId, policy)
  return submitIntent(clusterId, 'ApplyNetworkPolicy', policyParameters(policy))
}

async function networkPolicyUID(clusterId: string, namespace: string, name: string): Promise<string> {
  const existing = await client().get<{ metadata?: { uid?: string } }>(
    `/api/v1/proxy/${encodeURIComponent(clusterId)}/apis/networking.k8s.io/v1/namespaces/${encodeURIComponent(namespace)}/networkpolicies/${encodeURIComponent(name)}`,
  )
  const uid = existing.metadata?.uid ?? ''
  if (!uid) throw new Error('NetworkPolicy UID is unavailable')
  return uid
}

export async function deleteNetworkPolicyIntent(
  clusterId: string,
  namespace: string,
  name: string,
): Promise<NetworkPolicyIntentReceipt> {
  return submitIntent(clusterId, 'DeleteNetworkPolicy', {
    action: 'delete',
    namespace,
    name,
    expectedUID: await networkPolicyUID(clusterId, namespace, name),
  })
}

export async function rollbackNetworkPolicyIntent(
  clusterId: string,
  namespace: string,
  name: string,
): Promise<NetworkPolicyIntentReceipt> {
  return submitIntent(clusterId, 'RollbackNetworkPolicy', {
    action: 'rollback',
    namespace,
    name,
    expectedUID: await networkPolicyUID(clusterId, namespace, name),
  })
}
