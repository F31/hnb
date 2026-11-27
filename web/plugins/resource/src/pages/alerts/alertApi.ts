import type { ApiClient } from '@hnb/types'

export interface AlertEvent {
  id: string
  rule_id: string
  rule_name: string
  severity: 'critical' | 'warning' | 'info'
  status: 'firing' | 'resolved' | 'acknowledged' | 'silenced'
  message: string
  labels: Record<string, string>
  annotations: Record<string, string>
  started_at: string
  resolved_at?: string
  acknowledged_by?: string
  assignee_id?: string
  resource_ref?: string
  operation_id?: string
  runbook_ref?: string
}

let apiClient: ApiClient | null = null

export function setAlertApiClient(client: ApiClient): void {
  apiClient = client
}

function client(): ApiClient {
  if (!apiClient) throw new Error('alert api client is not initialized')
  return apiClient
}

export async function listAlerts(params: { severity?: string; status?: string; limit?: number } = {}): Promise<AlertEvent[]> {
  const query = new URLSearchParams()
  if (params.severity) query.set('severity', params.severity)
  if (params.status) query.set('status', params.status)
  query.set('limit', String(params.limit ?? 100))
  const response = await client().get<{ data?: AlertEvent[] }>(`/api/v1/alerts?${query.toString()}`)
  return response.data ?? []
}

export function acknowledgeAlert(id: string): Promise<{ data?: AlertEvent }> {
  return client().post(`/api/v1/alerts/${encodeURIComponent(id)}:acknowledge`, {})
}

export function claimAlert(id: string): Promise<{ data?: AlertEvent }> {
  return client().post(`/api/v1/alerts/${encodeURIComponent(id)}:claim`, {})
}

export function silenceAlert(id: string, durationMinutes: number, reason: string): Promise<{ data?: AlertEvent }> {
  return client().post(`/api/v1/alerts/${encodeURIComponent(id)}:silence`, { durationMinutes, reason })
}

export interface AlertDelivery {
  id: string
  channelType: string
  destinationMasked: string
  state: string
  attemptCount: number
  lastErrorClass?: string
  createdAt: string
  deliveredAt?: string
}

export async function listAlertDeliveries(id: string): Promise<AlertDelivery[]> {
  const response = await client().get<{ data?: AlertDelivery[] }>(`/api/v1/alerts/${encodeURIComponent(id)}/deliveries`)
  return response.data ?? []
}
