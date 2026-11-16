import { getClusterApiClient } from './clusterApi'

export interface GatewayListenerInput {
  name: string
  port: number
  protocol: 'HTTP' | 'HTTPS'
  hostname?: string
  certificateRef?: string
}

export interface GatewayInput {
  namespace: string
  name: string
  gatewayClassName: string
  listeners: GatewayListenerInput[]
  description?: string
}

export interface HTTPRouteBackendInput {
  name: string
  port: number
}

export interface HTTPRouteRuleInput {
  path?: string
  pathType?: 'PathPrefix' | 'Exact'
  backendRefs: HTTPRouteBackendInput[]
}

export interface HTTPRouteInput {
  namespace: string
  name: string
  parentRefs: Array<{ name: string; sectionName?: string }>
  hostnames?: string[]
  rules: HTTPRouteRuleInput[]
  description?: string
}

export interface GatewayIntentReceipt {
  operationId: string
  status: string
  intentId?: string
}

type ResourceKind = 'Gateway' | 'HTTPRoute'

function client() {
  return getClusterApiClient()
}

async function clusterVersion(clusterId: string): Promise<number> {
  const cluster = await client().get<{ expectedVersion?: number }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}`,
  )
  if (!cluster.expectedVersion || cluster.expectedVersion < 1) throw new Error('target projection version is unavailable')
  return cluster.expectedVersion
}

function correlationId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') return crypto.randomUUID()
  return `gw-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 10)}`
}

async function submit(
  clusterId: string,
  kind: string,
  parameters: Record<string, unknown>,
): Promise<GatewayIntentReceipt> {
  const correlation = correlationId()
  const response = await client().post<{
    operationId?: string
    status?: string
    intentId?: string
    data?: { operationId?: string; status?: string; intentId?: string }
  }>('/api/v1/runtime-intents', {
    apiVersion: 'hnb.io/v1',
    kind,
    metadata: { idempotencyKey: `${kind.toLowerCase()}-${correlation.slice(0, 24)}`, correlationId: correlation },
    spec: {
      targetId: clusterId,
      targetKind: 'KubernetesTarget',
      expectedVersion: await clusterVersion(clusterId),
      parameters,
    },
  }, { headers: { 'X-Correlation-ID': correlation, 'X-Trace-Id': correlation } })
  const receipt = response.data ?? response
  if (!receipt.operationId) throw new Error('Operation was not created for the gateway intent')
  return { operationId: receipt.operationId, status: receipt.status ?? 'operationCommitted', intentId: receipt.intentId }
}

function applyParameters(kind: ResourceKind, input: GatewayInput | HTTPRouteInput): Record<string, unknown> {
  if (kind === 'Gateway') {
    const gateway = input as GatewayInput
    return {
      action: 'apply',
      namespace: gateway.namespace,
      name: gateway.name,
      ...(gateway.description ? { description: gateway.description } : {}),
      gatewayClassName: gateway.gatewayClassName,
      listeners: gateway.listeners.map((listener) => ({
        name: listener.name,
        port: listener.port,
        protocol: listener.protocol,
        ...(listener.hostname ? { hostname: listener.hostname } : {}),
        ...(listener.certificateRef ? { certificateRefs: [{ name: listener.certificateRef }] } : {}),
      })),
    }
  }
  const route = input as HTTPRouteInput
  return {
    action: 'apply',
    namespace: route.namespace,
    name: route.name,
    ...(route.description ? { description: route.description } : {}),
    parentRefs: route.parentRefs,
    hostnames: route.hostnames ?? [],
    rules: route.rules,
  }
}

export function applyGatewayIntent(clusterId: string, input: GatewayInput): Promise<GatewayIntentReceipt> {
  return submit(clusterId, 'ApplyGateway', applyParameters('Gateway', input))
}

export function applyHTTPRouteIntent(clusterId: string, input: HTTPRouteInput): Promise<GatewayIntentReceipt> {
  return submit(clusterId, 'ApplyHTTPRoute', applyParameters('HTTPRoute', input))
}

async function resourceUID(clusterId: string, kind: ResourceKind, namespace: string, name: string): Promise<string> {
  const resource = kind === 'Gateway' ? 'gateways' : 'httproutes'
  const existing = await client().get<{ metadata?: { uid?: string } }>(
    `/api/v1/proxy/${encodeURIComponent(clusterId)}/apis/gateway.networking.k8s.io/v1/namespaces/${encodeURIComponent(namespace)}/${resource}/${encodeURIComponent(name)}`,
  )
  const uid = existing.metadata?.uid ?? ''
  if (!uid) throw new Error(`${kind} UID is unavailable`)
  return uid
}

export async function deleteGatewayIntent(clusterId: string, kind: ResourceKind, namespace: string, name: string): Promise<GatewayIntentReceipt> {
  const intentKind = kind === 'Gateway' ? 'DeleteGateway' : 'DeleteHTTPRoute'
  return submit(clusterId, intentKind, { action: 'delete', namespace, name, expectedUID: await resourceUID(clusterId, kind, namespace, name) })
}

export async function rollbackGatewayIntent(clusterId: string, kind: ResourceKind, namespace: string, name: string): Promise<GatewayIntentReceipt> {
  const intentKind = kind === 'Gateway' ? 'RollbackGateway' : 'RollbackHTTPRoute'
  return submit(clusterId, intentKind, { action: 'rollback', namespace, name, expectedUID: await resourceUID(clusterId, kind, namespace, name) })
}
