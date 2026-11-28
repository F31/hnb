/**
 * 资源-网络管控领域类型（容器子网 / IP 资源统计 / 网段申请审批）。
 * 纯管控原则：网段创建/分配权收在资源层；后端端点暂缺，adapter + fixture 支撑。
 */

/** 容器子网 */
export interface ContainerSubnet {
  name: string
  cidr: string
  gateway: string
  cniType: string
  mode: 'overlay' | 'underlay'
  namespaces: string[]
  status: 'available' | 'exhausted' | 'unknown'
}

/** IP 资源统计（单条子网） */
export interface IpUsageStat {
  subnetName: string
  cidr: string
  allocatedNamespaces: number
  allocationRate: number
  usedIps: number
  totalIps: number
  utilization: number
  critical: boolean
}

/** 网段申请（容器层发起，运维审批） */
export interface SubnetRequest {
  id: string
  namespace: string
  requestedCidr: string
  status: 'pending' | 'approved' | 'rejected'
  requestedAt: string
}

// ---------------------------------------------------------------------------
// Gateway API / NetworkPolicy live inventory
// ---------------------------------------------------------------------------

export interface NetworkGatewayClass {
  name: string
  controllerName: string
  accepted: boolean
  acceptedReason?: string
}

export interface NetworkGatewayCertificate {
  secret: string
  status: 'valid' | 'missing' | 'invalid' | 'expired' | 'hostname-mismatch'
  reason?: string
  subject?: string
  issuer?: string
  trustStatus?: 'trusted' | 'unverified' | 'untrusted' | 'invalid'
  dnsNames: string[]
  notBefore?: string
  notAfter?: string
}

export interface NetworkGatewayListener {
  name: string
  port: number
  protocol: string
  hostname?: string
  certificateSecret?: string
  certificate?: NetworkGatewayCertificate
}

export interface NetworkGateway {
  name: string
  namespace: string
  gatewayClassName: string
  programmed: boolean
  programmedReason?: string
  addresses: string[]
  uid?: string
  managed?: boolean
  rollbackAvailable?: boolean
  listeners?: NetworkGatewayListener[]
}

export interface NetworkHTTPRoute {
  name: string
  namespace: string
  hostnames: string[]
  parentRefs: string[]
  backendRefs: string[]
  accepted: boolean
  resolvedRefs: boolean
  uid?: string
  managed?: boolean
  rollbackAvailable?: boolean
}

export interface NetworkPolicySummary {
  name: string
  namespace: string
  podSelector: Record<string, string>
  policyTypes: string[]
  ingressRules: number
  egressRules: number
  managed: boolean
  createdAt?: string
}

export interface NetworkDiagnostic {
  code: string
  severity: 'info' | 'warning' | 'blocked'
  resource?: string
  message: string
}

export interface NetworkInventory {
  clusterId: string
  observedAt: string
  gatewayApi: {
    available: boolean
    error?: string
    gatewayClasses: NetworkGatewayClass[]
    gateways: NetworkGateway[]
    httpRoutes: NetworkHTTPRoute[]
  }
  networkPolicies: {
    available: boolean
    error?: string
    items: NetworkPolicySummary[]
  }
  clusterwidePolicies: {
    available: boolean
    error?: string
    items: NetworkClusterwidePolicy[]
  }
  diagnostics: NetworkDiagnostic[]
}

// ---------------------------------------------------------------------------
// CNI provider bindings (managed by provider_bindings + reconciler)
// ---------------------------------------------------------------------------

export interface NetworkClusterwidePolicy {
  name: string
  uid: string
  managed: boolean
  endpointSelector: Record<string, string>
  ingressRules: number
  egressRules: number
  createdAt?: string
}

export interface NetworkProviderBinding {
  id: string
  cluster_id: string
  provider: 'calico' | 'cilium' | 'kube-ovn' | string
  version: string
  phase: 'pending' | 'installing' | 'ready' | 'degraded' | 'uninstalling'
  health_failures: number
  last_health_at?: string
  last_error?: string
  created_at: string
  updated_at: string
}
