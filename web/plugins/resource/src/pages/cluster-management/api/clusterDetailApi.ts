/**
 * 集群详情控制台 service adapter（restore-cluster-detail-console）。
 *
 * 页面只依赖本模块的 typed 函数，不拼接后端 URL。开发期可通过
 * VITE_CLUSTER_DETAIL_USE_FIXTURES=true 使用 fixture 兜底，生产构建强制
 * 走真实 API，绝不自动回退假数据（OpenSpec design §14）。
 */
import type { ClusterDetail, ClusterNodeInfo, ClusterPluginStatus, NodeSummary } from '../types/cluster'
import { getClusterApiClient } from './clusterApi'
import {
  clusterDetailFixture,
  clusterNodeSummaryFixture,
  clusterPluginStatusesFixture,
} from './fixtures/clusterDetail'

const CLUSTERS_PATH = '/api/v1/resources/clusters'

/** 开发期 fixture 开关：仅显式设置构建环境变量开启，生产不自动回退 */
const USE_FIXTURES = import.meta.env.VITE_CLUSTER_DETAIL_USE_FIXTURES === 'true'

function client() {
  return getClusterApiClient()
}

/** 把后端 ClusterSummary 投影映射为概览页 ClusterDetail（缺失字段补占位）。
 * 注意：后端 GetCluster 响应（clusterSummary DTO）不含 osVersion/cpuArchitecture/
 * managementVip/clusterVip/podCidr/serviceCidr/clusterDomain/kubeOvnJoinCidr 等字段，
 * labels 也不会下传；这些字段保持 ''（页面显示 `--`，属诚实空态），待后端补充后接入。 */
export function mapSummaryToDetail(s: Record<string, unknown>): ClusterDetail {
  const status: ClusterDetail['status'] =
    s.status === 'RUNNING' ? 'running' : s.status === 'DEGRADED' || s.status === 'STALE' ? 'abnormal' : 'unknown'
  return {
    id: String(s.clusterId ?? ''),
    name: String(s.displayName ?? ''),
    kubernetesVersion: String(s.runtimeVersion ?? ''),
    createdAt: String(s.createdAt ?? ''),
    osVersion: '',
    cpuArchitecture: '',
    description: String(s.description ?? ''),
    status,
    stale: s.status === 'STALE'
      || (s.capabilitySnapshot as { freshness?: string } | undefined)?.freshness === 'stale',
    controlPlaneSchedulingEnabled: false,
    clusterType: String(s.kind ?? ''),
    source: s.source === 'created' || s.source === 'imported' ? s.source : undefined,
    managementVip: '',
    clusterVip: '',
    podCidr: '',
    serviceCidr: '',
    clusterDomain: '',
    kubeOvnJoinCidr: '',
  }
}

export function parseCpuCores(value: string | number | undefined): number {
  if (typeof value === 'number') return Number.isFinite(value) ? value : 0
  const raw = String(value ?? '').trim()
  if (!raw) return 0
  const match = /([0-9.]+)([mun]?)/.exec(raw)
  if (!match) return 0
  const n = Number(match[1])
  if (!Number.isFinite(n)) return 0
  if (match[2] === 'm') return n / 1000
  if (match[2] === 'n') return n / 1_000_000
  return n
}

export function parseMemoryGiB(value: string | number | undefined): number {
  if (typeof value === 'number') {
    return Number.isFinite(value) ? Math.round((value / (1024 ** 3)) * 100) / 100 : 0
  }
  const raw = String(value ?? '').trim()
  if (!raw) return 0
  const match = /([0-9.]+)\s*(K|M|G|T|P|E)?i?B?/i.exec(raw)
  if (!match) return 0
  const n = Number(match[1])
  if (!Number.isFinite(n)) return 0
  const unit = (match[2] ?? '').toUpperCase()
  const exp = { '': 1, K: 1, M: 2, G: 3, T: 4, P: 5, E: 6 } as Record<string, number>
  const bytes = n * (1024 ** (exp[unit] ?? 0))
  return Math.round((bytes / (1024 ** 3)) * 100) / 100
}

/** 把后端节点 Read Model 映射为概览页 NodeSummary */
export function mapNodeToSummary(n: ClusterNodeInfo): NodeSummary {
  return {
    id: n.nodeId,
    name: n.name,
    role: n.role,
    type: n.role,
    status: n.status,
    managementIp: n.ipAddress,
    zone: n.zone,
    workloadHost: n.workloadHost,
    fused: n.fused,
    cpuCores: n.cpuMillis != null && n.cpuMillis > 0 ? n.cpuMillis / 1000 : parseCpuCores(n.cpuAllocatable),
    memoryGiB: n.memoryBytes != null && n.memoryBytes > 0 ? Math.round((n.memoryBytes / (1024 ** 3)) * 100) / 100 : parseMemoryGiB(n.memoryAllocatable),
    podCount: n.podCount,
    ephemeralStorageBytes: n.ephemeralStorageBytes,
    gpuResource: undefined,
    vramGiB: undefined,
    createdAt: n.createdAt || n.lastHeartbeatAt,
  }
}

/** 集群基本信息（真实 Read Model 映射，缺失字段补 `--`） */
export async function getClusterDetail(clusterId: string): Promise<ClusterDetail> {
  if (USE_FIXTURES) return clusterDetailFixture
  const res = await client().get<Record<string, unknown>>(
    `${CLUSTERS_PATH}/${encodeURIComponent(clusterId)}`,
  )
  return mapSummaryToDetail(res)
}

/** 插件/平台能力状态列表（Read Model：最新能力快照派生，无数据时返回空数组 + 空态） */
export async function getClusterPluginStatuses(clusterId: string): Promise<ClusterPluginStatus[]> {
  if (USE_FIXTURES) return clusterPluginStatusesFixture
  const res = await client().get<{ items: ClusterPluginStatus[] }>(
    `${CLUSTERS_PATH}/${encodeURIComponent(clusterId)}/plugins`,
  )
  return res.items ?? []
}

/** 节点资源摘要（复用节点 Read Model，映射为 NodeSummary[]） */
export async function getClusterNodeSummary(clusterId: string): Promise<NodeSummary[]> {
  if (USE_FIXTURES) return clusterNodeSummaryFixture
  const res = await client().get<{ items: ClusterNodeInfo[]; total: number }>(
    `${CLUSTERS_PATH}/${encodeURIComponent(clusterId)}/nodes`,
    { params: { page: 1, pageSize: 200 } },
  )
  return (res.items ?? []).map(mapNodeToSummary)
}

/** 更新集群描述（后端 PATCH /api/v1/resources/clusters/{id}/description 已实现） */
export async function updateClusterDescription(clusterId: string, description: string): Promise<void> {
  if (USE_FIXTURES) return
  await client().patch(`${CLUSTERS_PATH}/${encodeURIComponent(clusterId)}/description`, { description })
}

/** 下载 KubeConfig（敏感操作，必须走鉴权接口；后端 POST .../kubeconfig:download 已实现） */
export async function downloadKubeConfig(clusterId: string): Promise<void> {
  if (USE_FIXTURES) return
  const res = await client().post<{ kubeconfig?: string; filename?: string }>(
    `${CLUSTERS_PATH}/${encodeURIComponent(clusterId)}/kubeconfig:download`,
    {},
    {},
  )
  if (!res?.kubeconfig) return
  triggerDownload(res.kubeconfig, res.filename || `${clusterId}.kubeconfig`)
}

function triggerDownload(content: string, filename: string): void {
  if (typeof window === 'undefined') return
  const blob = new Blob([content], { type: 'application/x-yaml' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  document.body.appendChild(anchor)
  anchor.click()
  anchor.remove()
  URL.revokeObjectURL(url)
}

/** 格式化 CPU 核数（展示用） */
export function formatCpuCores(cores: number): string {
  return `${cores}`
}

/** 格式化内存/显存 GiB */
export function formatMemoryGiB(gib: number): string {
  return `${gib.toFixed(2)} GiB`
}

/** 占位符：缺失值统一 `--` */
export const PLACEHOLDER = '--'
