import { dashboardApiClient } from '../api'

export interface ProductionReadinessGate {
  id: string
  certified: boolean
  reasonCodes: string[]
}

export interface ProductionReadinessResponse {
  schemaVersion: string
  productionAuthorized: boolean
  reasonCodes: string[]
  gates: ProductionReadinessGate[]
  note?: string
}

// Read-only: the Portal never promotes a gate. It only renders the Go verdict
// so an operator sees the same fail-closed state that hnbctl enforces.
export async function fetchProductionReadiness(): Promise<ProductionReadinessResponse> {
  const response = await dashboardApiClient().get<{ data?: ProductionReadinessResponse }>('/api/v1/production-readiness')
  if (!response.data) throw new Error('production readiness response is empty')
  return response.data
}
