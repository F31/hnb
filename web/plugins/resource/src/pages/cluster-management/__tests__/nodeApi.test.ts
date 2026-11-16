/**
 * nodeApi service adapter 单元测试。
 * 覆盖：生产路径空列表/空磁盘/空网卡/空容器组；fixture 分页与关键词。
 */
import { describe, it, expect, vi, afterEach } from 'vitest'

const OLD_ENV = { ...import.meta.env }

afterEach(() => {
  vi.resetModules()
  Object.assign(import.meta.env, OLD_ENV)
})

describe('nodeApi', () => {
  it('生产路径节点列表为空（经节点 Read Model）', async () => {
    const clusterApi = await import('../api/clusterApi')
    clusterApi.setClusterApiClient({ get: async () => ({ items: [], total: 0 }) } as never)
    const mod = await import('../api/nodeApi')
    const res = await mod.getNodeList('c1', { page: 1, pageSize: 10 })
    expect(res.items).toEqual([])
    expect(res.total).toBe(0)
  }, 15_000)

  it('生产路径节点详情映射真实节点 Read Model', async () => {
    const clusterApi = await import('../api/clusterApi')
    clusterApi.setClusterApiClient({
      get: async () => ({
        items: [{
          nodeId: 'n1',
          name: 'node01',
          role: 'control-plane',
          status: 'Ready',
          ipAddress: '10.60.131.187',
          os: 'linux',
          arch: 'amd64',
          cpuAllocatable: '2000m',
          memoryAllocatable: '3814Mi',
          cpuMillis: 2000,
          memoryBytes: 3_999_055_872,
          kubeletVersion: 'v1.36.6',
          createdAt: '2026-11-12T23:53:49Z',
          lastHeartbeatAt: '2026-11-15T12:00:00Z',
        }],
        total: 1,
      }),
    } as never)
    const mod = await import('../api/nodeApi')
    const detail = await mod.getNodeDetail('c1', 'n1')
    expect(detail).toMatchObject({
      id: 'n1',
      name: 'node01',
      status: 'running',
      createdAt: '2026-11-12T23:53:49Z',
      managementIp: '10.60.131.187',
      clusterIp: '10.60.131.187',
      os: 'linux',
      architecture: 'amd64',
      cpuCores: 2,
      memoryGiB: 3.72,
    })
  })

  it('生产路径未知节点返回 null', async () => {
    const clusterApi = await import('../api/clusterApi')
    clusterApi.setClusterApiClient({ get: async () => ({ items: [], total: 0 }) } as never)
    const mod = await import('../api/nodeApi')
    const detail = await mod.getNodeDetail('c1', 'missing')
    expect(detail).toBeNull()
  })

  it('生产路径映射实时容器组并保留 YAML 文档', async () => {
    const clusterApi = await import('../api/clusterApi')
    clusterApi.setClusterApiClient({
      get: async (path: string) => path.endsWith('/pods')
        ? {
            items: [{
              metadata: { name: 'web-0', namespace: 'default', creationTimestamp: '2026-11-16T00:00:00Z' },
              spec: { nodeName: 'node01' },
              status: { phase: 'Running', podIP: '10.244.0.10' },
            }],
          }
        : {
            items: [{ nodeId: 'n1', name: 'node01', status: 'Ready', ipAddress: '10.60.131.187' }],
            total: 1,
          },
    } as never)
    const mod = await import('../api/nodeApi')
    const res = await mod.getNodePods('c1', 'n1', { page: 1, pageSize: 10 })
    expect(res.total).toBe(1)
    expect(res.items[0]).toMatchObject({
      name: 'web-0',
      status: 'running',
      namespace: 'default',
      podIp: '10.244.0.10',
      nodeIp: '10.60.131.187',
    })
    expect(res.items[0].yaml).toContain('"name": "web-0"')
  })

  it('占位节点不携带臆造数据', async () => {
    const mod = await import('../api/nodeApi')
    const placeholder = mod.PLACEHOLDER_NODE('n1', 'node01')
    expect(placeholder.id).toBe('n1')
    expect(placeholder.name).toBe('node01')
    expect(placeholder.gpuResource).toBeUndefined()
    expect(placeholder.status).toBe('unknown')
  })
})
