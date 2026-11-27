/**
 * networkApi service adapter 单元测试（生产路径空态 + 写操作抛未开放）。
 */
import { describe, it, expect, vi, afterEach } from 'vitest'

const OLD_ENV = { ...import.meta.env }

afterEach(() => {
  vi.resetModules()
  Object.assign(import.meta.env, OLD_ENV)
})

describe('networkApi 生产路径（无 fixture 标志）', () => {
  it('三类列表均返回空态', async () => {
    const mod = await import('../api/networkApi')
    expect(await mod.getSubnets()).toEqual([])
    expect(await mod.getIpUsageStats()).toEqual([])
    expect(await mod.getSubnetRequests()).toEqual([])
  })

  it('映射 live Gateway/HTTPRoute/NetworkPolicy inventory', async () => {
    const clusterApi = await import('../api/clusterApi')
    clusterApi.setClusterApiClient({
      get: async () => ({
        clusterId: 'c1',
        observedAt: '2026-11-16T00:00:00Z',
        gatewayApi: {
          available: true,
          gatewayClasses: [{ name: 'traefik', controllerName: 'traefik.io/gateway-controller', accepted: true }],
          gateways: [{ name: 'gw', namespace: 'hnb-app', gatewayClassName: 'traefik', programmed: true, addresses: ['10.0.0.1'] }],
          httpRoutes: [{ name: 'route', namespace: 'hnb-app', hostnames: ['a.test'], parentRefs: ['hnb-app/gw'], backendRefs: ['svc:80'], accepted: true, resolvedRefs: true }],
        },
        networkPolicies: { available: true, items: [{ name: 'deny', namespace: 'default', podSelector: {}, policyTypes: ['Ingress'], ingressRules: 0, egressRules: 0, managed: true }] },
        diagnostics: [{ code: 'NO_NETWORK_POLICY', severity: 'info', message: 'none' }],
      }),
    } as never)
    const mod = await import('../api/networkApi')
    const inventory = await mod.getNetworkInventory('c1')
    expect(inventory.gatewayApi.gatewayClasses[0]).toMatchObject({ name: 'traefik', accepted: true })
    expect(inventory.gatewayApi.httpRoutes[0].backendRefs).toEqual(['svc:80'])
    expect(inventory.networkPolicies.items[0].name).toBe('deny')
    expect(inventory.diagnostics[0].code).toBe('NO_NETWORK_POLICY')
  })

  it('写操作抛未开放', async () => {
    const mod = await import('../api/networkApi')
    await expect(mod.createSubnet({} as never)).rejects.toThrow(/Unavailable/)
    await expect(mod.deleteSubnet('x')).rejects.toThrow(/Unavailable/)
    await expect(mod.approveSubnetRequest({} as never)).rejects.toThrow(/Unavailable/)
    await expect(mod.rejectSubnetRequest({} as never)).rejects.toThrow(/Unavailable/)
  })
})

describe('CNI provider bindings', () => {
  it('lists and mutates provider_bindings without fabricating state', async () => {
    const clusterApi = await import('../api/clusterApi')
    const calls: string[] = []
    clusterApi.setClusterApiClient({
      get: async (path: string) => { calls.push(`GET ${path}`); return { data: { items: [{ id: 'b1', provider: 'cilium', version: 'v1.20.1', phase: 'installing' }] } } },
      post: async (path: string, body: unknown) => { calls.push(`POST ${path} ${JSON.stringify(body)}`); return { data: { id: 'b1', provider: 'cilium', version: 'v1.20.1', phase: 'pending' } } },
      delete: async (path: string) => { calls.push(`DELETE ${path}`) },
    } as never)
    const mod = await import('../api/networkApi')
    const items = await mod.listNetworkProviders('c1')
    expect(items[0]).toMatchObject({ provider: 'cilium', phase: 'installing' })
    const binding = await mod.upsertNetworkProvider('c1', 'cilium', 'v1.20.1')
    expect(binding.phase).toBe('pending')
    await mod.deleteNetworkProvider('c1', 'cilium')
    expect(calls).toEqual([
      'GET /api/v1/resources/clusters/c1/network-providers',
      'POST /api/v1/resources/clusters/c1/network-providers {"provider":"cilium","version":"v1.20.1"}',
      'DELETE /api/v1/resources/clusters/c1/network-providers/cilium',
    ])
  })
})
