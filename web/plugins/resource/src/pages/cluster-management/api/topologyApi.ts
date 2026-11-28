import { getClusterApiClient } from './clusterApi'

export type TopologyKind = 'separated' | 'fused3' | 'ha3n'
export type TopologyPreflightStatus = 'pass' | 'warning' | 'blocked'

export interface TopologyPreflightCheck {
  id: string
  status: 'pass' | 'warning' | 'blocked' | 'unknown'
  message: string
}

export interface TopologyPreflightResult {
  topology: TopologyKind
  minWorkers: number
  status: TopologyPreflightStatus
  counts: { controlPlane: number; workers: number; workloadHosts: number; fused: number; zones: number }
  checks: TopologyPreflightCheck[]
}

export async function getTopologyPreflight(clusterId: string, topology: TopologyKind, minWorkers: number): Promise<TopologyPreflightResult> {
  return getClusterApiClient().get<TopologyPreflightResult>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/topology/preflight`,
    { params: { topology, minWorkers } },
  )
}

export interface TopologySpec {
  clusterId: string
  topology: TopologyKind
  minWorkers: number
  specVersion: number
  persisted: boolean
  updatedBy?: string
  createdAt?: string
  updatedAt?: string
}

function unwrap<T>(payload: T & { data?: T }): T {
  return payload.data ?? payload
}

export async function getTopologySpec(clusterId: string): Promise<TopologySpec> {
  const payload = await getClusterApiClient().get<TopologySpec & { data?: TopologySpec }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/topology/spec`,
  )
  return unwrap(payload)
}

export async function saveTopologySpec(
  clusterId: string,
  topology: TopologyKind,
  minWorkers: number,
  expectedVersion: number,
): Promise<TopologySpec> {
  const payload = await getClusterApiClient().put<TopologySpec & { data?: TopologySpec }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/topology/spec`,
    { topology, minWorkers, expectedVersion },
  )
  return unwrap(payload)
}

export interface TopologyPlanAction {
  id: string
  kind: 'add-workers' | 'label-fused-hosts'
  count: number
  description: string
  executable: boolean
}

export interface TopologyPlanResult {
  topology: TopologyKind
  minWorkers: number
  status: TopologyPreflightStatus
  counts: TopologyPreflightResult['counts']
  checks: TopologyPreflightCheck[]
  actions: TopologyPlanAction[]
}

export async function getTopologyPlan(clusterId: string, topology: TopologyKind, minWorkers: number): Promise<TopologyPlanResult> {
  return getClusterApiClient().get<TopologyPlanResult>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/topology/plan`,
    { params: { topology, minWorkers } },
  )
}

export interface TopologyApplyResult {
  status: 'bound' | 'in-sync' | 'blocked'
  topology: TopologyKind
  minWorkers: number
  specVersion: number
  specVersionApplied: boolean
  checks: TopologyPreflightCheck[]
  binding?: {
    action: 'add-workers'
    count: number
    intentKind: 'AddNodesRuntimeTarget'
    requires: string[]
  }
  message?: string
}

export async function applyTopology(clusterId: string): Promise<TopologyApplyResult> {
  const payload = await getClusterApiClient().post<TopologyApplyResult & { data?: TopologyApplyResult }>(
    `/api/v1/resources/clusters/${encodeURIComponent(clusterId)}/topology/apply`,
  )
  return unwrap(payload)
}
