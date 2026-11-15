## Context

已确认的生产约束：

- 首个生产档位：`LiteHA`
- Backing：`in-cluster-ha`
- 离线：必须支持 air-gap
- 控制台首批：节点、边缘、存储、网络同时覆盖
- 环境：云上 3 个故障域
- 团队：无独立 SRE、安全、前端 owner

当前 lab 已证明 CNPG 3 实例、JetStream 3 节点、Gateway、HLVM、独立目标和多目标 Provider 路由；但生产要求仍未满足：没有 3 AZ、没有 air-gap 安装、Harbor 仍为单实例/隧道/`skip_verify`，控制台节点和网络生命周期未接通，存储页面主要只读，入口/edge 仍有 lab-only 路径。

## Goals / Non-Goals

**Goals**

- 交付一个可重复安装、可离线、可升级、可恢复、可观测的 LiteHA 生产组合。
- 所有声明的生产动作有真实 API、真实资源和真实证据；控制台不依赖 SQL/CLI/fixture 补步骤。
- 3 AZ 故障、PG/NATS/etcd 故障、Harbor 故障、离线恢复均有批准阈值和实测。
- 采用精简团队可执行的单一支持矩阵和 8×5 运维边界。

**Non-Goals**

- 不在本变更认证 StandardHA/Enterprise。
- 不新增多 CSI/CNI/Gateway 或多 OS/多架构支持。
- 不承诺 7×24、跨云、active-active 或任意 YAML。
- 不把当前 lab 的 CP1 隧道、public Harbor project、self-signed 证书带入生产。

## Decisions

### 1. 生产参考拓扑

```text
Cloud AZ-A / AZ-B / AZ-C
  control-plane x3 + worker x3 (anti-affinity, topology spread)
  CloudNativePG instances=3 (one per AZ)
  NATS JetStream 3 (one per AZ)
  Harbor HA (2+ replicas, external PG/Redis/S3 or replicated backing)
  Traefik + Gateway API
  HLVM/TopoLVM CSI + StorageClass
  Prometheus/Alertmanager/Grafana + logs
Edge
  >=3 nodes, >=4GB RAM each, k3s/Kubernetes, Karmada Pull
```

- 3 AZ 必须是独立故障域；仅有 3 台同区主机不满足。
- 离线环境只从受信 Harbor/本地 cache 拉取，禁止公网 fallback。
- LiteHA 使用单一支持矩阵：Ubuntu 24.04/amd64、Kubernetes 1.36.x、Cilium 1.20.x、Traefik/Gateway API、HLVM/TopoLVM。

### 2. 精简交付模型

| 角色 | 投入 | 责任 |
|---|---:|---|
| 平台/架构负责人 | 1.0 FTE | 范围、LiteHA、身份、Provider、发布门、可靠性 owner |
| 基础设施工程师 | 1.0 FTE | 3 AZ、Harbor HA、离线、备份恢复、存储/网络 |
| 控制台/全栈工程师 | 1.0 FTE | Portal、BFF、四域页面、真实 E2E |
| QA/发布 | 0.5 FTE | 证据、非实现者安装、支持矩阵 |
| 外部安全/SRE 评审 | 0.4 FTE | 渗透测试、威胁模型、HA/DR 评审 |

- 8×5 支持；超出范围必须新增 SRE 投入。
- 安全签核不能由实现者单独完成；外部审计是 GA 门。
- 28 周目标，含 4 周缓冲；低于 3 FTE 时延长到 34–38 周，不压缩范围。

### 3. 执行阶段与门禁

| 阶段 | 周期 | 交付 | 门禁 |
|---|---|---|---|
| P0 冻结 | W1–3 | 范围、矩阵、SLO/RTO/RPO、3 AZ、Harbor HA、离线仓库、动作清单 | G0 批准 |
| P1 发布/身份/离线 | W4–9 | 正式离线包、tenant onboarding、Harbor HA/TLS、Secret/KMS、conformance | G1 复装 |
| P2 四域生命周期 | W10–17 | 节点/边缘/存储/网络真实 API + 控制台 | G2 四域 E2E |
| P3 可观测性 | W15–20 | 指标/日志/告警/SLO/诊断/告警中心 | G3 故障可定位 |
| P4 HA/DR/air-gap | W18–24 | 3 AZ 故障、备份恢复、离线升级/恢复、RTO/RPO | G4 实测 |
| P5 收口 | W25–28 | 长稳、外部安全审计、非实现者复装、支持矩阵、GA | G5 生产签核 |

### 4. 生产证据规则

- 证据必须绑定 release lock、镜像 digest、Chart/CLI、迁移、OS/K8s、profile、backing、目标拓扑、命令、时间、报告。
- lab/mock/fixture/单一主机结果不得提升为生产证据。
- 离线证据必须在禁公网环境产生；联网环境结果不能替代。
- 任一 P0 门失败，保持 `blocked`，不得用“部分通过”对外声明生产。

### 5. 控制台四域边界

- 节点：add/join、cordon/drain、remove、replace、OS/K8s 升级、故障隔离。
- 边缘：EdgeGroup、批量 enrollment/re-enrollment、断连重连、离线缓存、退役。
- 存储：StorageClass、PVC、扩容、快照、恢复、删除/保留、容量/健康。
- 网络：CNI 安装/升级、Gateway/HTTPRoute、NetworkPolicy、DNS/TLS、入口诊断。
- 所有动作经 BFF → Operation → Provider；禁止 UI 只读 + CLI、SQL seed、mocked E2E。
- 未实现的后端必须显式返回 `UNSUPPORTED`，页面不得展示为可用。

### 6. 精简运维

- 单页 Runbook：安装、升级、回滚、恢复、节点替换、Harbor 故障、离线补包。
- 告警只保留可行动项：Node NotReady、target STALE、PVC/磁盘、证书、CNI、Provider 错误、Outbox/JetStream 积压、PG/NATS/Harbor 故障。
- 备份恢复按平台与业务数据分开报告；不以 Pod Ready 代替业务探针。
- 发布包与证据 registry 同源；过期 conformance 直接阻断生产 Operation。

## Risks / Trade-offs

- 3 AZ 与 Harbor HA 未就绪会阻塞全部 HA 证据；必须在 P0 解决，不能用单区三主机替代。
- 无独立 SRE/安全 owner 时，外部审计和独立评审是额外成本；省略则只能声明“生产候选”。
- air-gap 依赖闭包最容易漏项；离线准备和证据必须从 P1 开始，不能留到收尾。
- 四域同时交付会拉长周期；冻结单一 CSI/CNI/Gateway，拒绝多实现。
- Harbor HA、受信 TLS 和 robot 凭据是镜像供应链前置；单实例隧道不能进入生产。

## Migration Plan

1. 建立 3 AZ/Harbor HA/离线仓库和受信 DNS/CA。
2. 生成正式离线 release lock、bundle、SBOM 和 conformance。
3. 冷安装 LiteHA，执行 tenant onboarding→节点/边缘→存储/网络→应用。
4. 执行 3 AZ、PG/NATS/Harbor、备份恢复、离线升级/回滚演练。
5. 非实现者复装、外部安全审计、支持矩阵批准后发布。
6. 失败时保留 PG/JetStream/PVC/身份撤销记录，按前向修复或整组恢复处理。

## Open Questions

- 云厂商/区域是否已提供真正的 3 AZ，而不是 3 台同区主机？
- Harbor HA 的 PG/Redis/S3 backing 是否可提供？
- air-gap 环境是否允许维护一个内部 mirror，还是完全物理隔离？
- 边缘节点是否统一为 Ubuntu 24.04/amd64 且 ≥4GB？
- 外部安全审计与独立 HA/DR 评审是否已有预算？

以上问题在 P0 未关闭前，对应任务保持 `blocked`。
