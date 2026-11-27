import { getClusterApiClient } from './clusterApi'

export interface EdgeGroupRecord {
  id: string
  tenantId: string
  name: string
  generation: number
  memberCount: number
  offlineGraceSeconds: number
  cachePolicy: 'retain' | 'purge'
  retiredAt?: string
  createdAt: string
  updatedAt: string
}

const EDGE_GROUPS_PATH = '/api/v1/edge-groups'

export async function listEdgeGroups(): Promise<EdgeGroupRecord[]> {
  const response = await getClusterApiClient().get<{ data?: EdgeGroupRecord[] }>(EDGE_GROUPS_PATH)
  return response.data ?? []
}

export async function updateEdgeGroupPolicy(id: string, offlineGraceSeconds: number, cachePolicy: 'retain' | 'purge'): Promise<EdgeGroupRecord> {
  const response = await getClusterApiClient().patch<{ data?: EdgeGroupRecord }>(`${EDGE_GROUPS_PATH}/${encodeURIComponent(id)}`, { offlineGraceSeconds, cachePolicy })
  if (!response.data) throw new Error('EdgeGroup response is empty')
  return response.data
}

export async function retireEdgeGroup(id: string): Promise<EdgeGroupRecord> {
  const response = await getClusterApiClient().post<{ data?: EdgeGroupRecord }>(`${EDGE_GROUPS_PATH}/${encodeURIComponent(id)}:retire`, {})
  if (!response.data) throw new Error('EdgeGroup response is empty')
  return response.data
}
