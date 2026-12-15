import type { ApiClient } from '@hnb/types'

/**
 * Fleet per-target read model API (HARD-009 / task 9.4).
 *
 * Reads only `GET /api/v1/fleet/targets`. The endpoint projects stored state
 * verbatim and lists dimensions it does not model (`notModeled`); this module
 * rejects a response missing that field instead of defaulting it to an empty
 * list, because an absent declaration must not render as "all modeled".
 */

export interface FleetTargetHealth {
  lifecycle: string
  health: string
  connectivity: string
  freshness: string
  lastKnownStateAt: string | null
  observedAt: string | null
}

export interface FleetTargetNodes {
  total: number
  ready: number
  notReady: number
}

export interface FleetTargetProviders {
  degraded: number
}

export interface FleetTargetDelivery {
  bindings: number
  ready: number
  notReady: number
}

export interface FleetTargetRow {
  id: string
  name: string
  displayName: string
  targetType: string
  connectionType: string
  agentVersion: string
  health: FleetTargetHealth
  nodes: FleetTargetNodes
  providers: FleetTargetProviders
  delivery: FleetTargetDelivery
  attention: string[]
}

export interface FleetTargetsPage {
  targets: FleetTargetRow[]
  count: number
  limit: number
  truncated: boolean
  notModeled: string[]
}

let apiClient: ApiClient | null = null

export function setFleetTargetsApiClient(client: ApiClient): void {
  apiClient = client
}

function client(): ApiClient {
  if (!apiClient) throw new Error('fleet targets api client is not initialized')
  return apiClient
}

export async function getFleetTargets(): Promise<FleetTargetsPage> {
  const payload = await client().get<FleetTargetsPage & { data?: FleetTargetsPage }>('/api/v1/fleet/targets')
  const page: unknown = (payload as { data?: unknown } | null)?.data ?? payload
  if (!isFleetTargetsPage(page)) {
    throw new Error('fleet targets response is invalid')
  }
  return page
}

function isFleetTargetsPage(value: unknown): value is FleetTargetsPage {
  if (!value || typeof value !== 'object') return false
  const page = value as Partial<FleetTargetsPage>
  if (!Array.isArray(page.targets) || !Array.isArray(page.notModeled)) return false
  if (typeof page.count !== 'number' || typeof page.limit !== 'number') return false
  if (typeof page.truncated !== 'boolean') return false
  return page.targets.every((row) => {
    if (!row || typeof row !== 'object') return false
    const target = row as Partial<FleetTargetRow>
    if (typeof target.id !== 'string' || typeof target.name !== 'string') return false
    if (!target.health || !target.nodes || !target.providers || !target.delivery) return false
    if (!Array.isArray(target.attention)) return false
    return target.attention.every((reason) => typeof reason === 'string')
  })
}
