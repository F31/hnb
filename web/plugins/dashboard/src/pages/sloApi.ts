import { dashboardApiClient } from '../api'

export interface OperationSLO {
  status: string
  active: number
  stalled: number
  compliancePercent?: number
  errorBudgetPercent?: number
  threshold: string
  source: string
  rollingErrorBudgetPercent?: number
  rollingSamples: number
  rollingWindowDays: number
  lastSnapshotAt?: string
}

export interface CapacitySLO {
  status: string
  targets: number
  knownCapacity: number
  notReported: number
  observedAt?: string
  source: string
}

export interface CertificateSLO {
  status: string
  earliestExpiry?: string
  daysRemaining?: number
  source: string
}

export interface SLOResponse {
  schemaVersion: string
  generatedAt: string
  operations: OperationSLO
  capacity: CapacitySLO
  certificates: CertificateSLO
}

export async function fetchSLO(): Promise<SLOResponse> {
  const response = await dashboardApiClient().get<{ data?: SLOResponse }>('/api/v1/observability/slo')
  if (!response.data) throw new Error('SLO response is empty')
  return response.data
}
