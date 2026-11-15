# Design: close-production-lifecycle-gaps

## Context

当前状态是“功能验证闭环、生产闭环未完成”：

| 域 | 已具备 | 主要缺口 |
|---|---|---|
| 发布/离线 | kind 安装、升级、回滚、PG+JetStream+Secrets 恢复、RTO/RPO、独立 registry、Harbor TLS/auth/复制、复制 registry 故障切换 | 正式 release lock、SBOM/CVE/签名、真实 Ubuntu 主机、正式 Harbor HA、非实现者复装 |
| 集群 | 3 control-plane lab、CNPG/JetStream 3 节点、升级/回滚/恢复 functional 路径 | 3 独立 AZ、3 worker、生产 evidence gate、默认 StorageClass、accepted GatewayClass |
| 节点 | Add node intent、SSH SecretReference、Operation 跟踪 | drain/cordon/remove/replace/rolling upgrade、真实 node-add conformance |
| 边缘 | Karmada Pull lab、EdgeGroup/目标路由部分能力 | 批量 enrollment/re-enrollment、断连自治、退役、生产 TLS/非 root、去 hostNetwork |
| 网络 | Cilium/Calico/KubeOVN NetworkPolicy provider 代码、Gateway provider | CNI 安装/升级、Gateway/HTTPRoute、DNS/TLS、入口诊断真实 BFF/UI、网络页 fixture |
| 存储 | backend/offering CRUD、StorageClass binding import/reconcile/unbind、PG/JetStream 恢复 | PVC 扩容、快照/克隆/恢复、retain/reclaim、CSI/HLVM 驱动生命周期、容量/健康/SMART 降级 |
| 监控 | alert-manager、告警记录/SLO 存储基础 | Prometheus/Alertmanager/Grafana/日志后端、告警中心、规则评估、SLO/错误预算、runbook 与演练 |
| 安全/发布 | 部分 identity/tenant、Harbor private robot/TLS、部分 conformance | SBOM/CVE/签名、Secret/KMS/robot 轮换、外部审计、非实现者、GA 评审 |

所有现有通过证据必须保持 `functionalTest=true` / `productionAuthorized=false`，直到本变更的生产门关闭。

## Goals / Non-Goals

**Goals:**

- 把每个 `partial/blocked` 项转换成可验收任务，并绑定稳定 Requirement ID、证据、门禁和 owner。
- 在真实 3 AZ、Harbor HA、正式离线包、真实 Ubuntu 主机上完成安装、升级、回滚、恢复和故障演练。
- 让节点、边缘、网络、存储、监控动作统一走真实 BFF → Operation → Provider，控制台不依赖 fixture/SQL/CLI。
- 建立生产监控闭环：指标、日志、告警、SLO、告警中心、诊断和 runbook。
- 用外部安全审计、独立 HA/DR 评审和非实现者复装作为 GA 硬门。
- 所有未实测组合和未完成能力保持 `blocked` 或 `UNSUPPORTED`，不伪造健康。

**Non-Goals:**

- 不认证 StandardHA/Enterprise，不新增多 CSI/CNI/Gateway，不扩展多 OS/多架构。
- 不新增数据库或消息中间件；复用 PostgreSQL Operation Store、Outbox、JetStream、Alert Store。
- 不承诺 7×24、跨云 active-active、任意 YAML 或未实测的规模。
- 不把 kind/Debian 节点、synthetic release、同机 registry、网络阻断代替真实故障域。

## Decisions

### 1. 用一个闭环登记表驱动，而不是继续散点修补

新增 Git 管理的生产闭环登记表（建议 `docs/acceptance/production-closure-register.yaml`），每个条目包含：

```yaml
id: PLC-NODE-001
capability: production-lifecycle-closure
requirement: PLC-NODE-001
domain: nodes
status: blocked            # functional | partial | blocked | done
owner: platform
gate: G3
evidence: []
blockers: []
due: 2026-12-01
```

- 状态只允许 `functional/partial/blocked/done`；`functional` 不是生产证据。
- 登记表由 `openspec validate` 之外的轻量脚本校验 ID 唯一、Requirement 存在、`done` 必须带 evidence。
- **替代方案**：新建数据库表。放弃：增加状态源和一致性问题；Git + 证据 JSON 已足够，Portal/API 仍以 Operation/Store 为事实源。

### 2. 执行门 G0–G6，按依赖推进

| 门 | 关闭条件 |
|---|---|
| G0 环境冻结 | 3 独立 AZ、3 CP+3 Worker、Harbor HA、受信 CA/DNS、默认 StorageClass、accepted GatewayClass、容量/边缘清单 |
| G1 发布供应链 | 正式 lock/bundle、SBOM/CVE/签名、无 `skip_verify`/public project、受信证书与 robot 轮换方案 |
| G2 集群生命周期 | 正式离线包安装/升级/回滚/整组恢复，真实 Ubuntu 主机，非合成 release |
| G3 节点/边缘 | add/drain/remove/replace/upgrade、EdgeGroup enrollment/re-enrollment/retire，真实 Operation E2E |
| G4 网络/存储 | CNI/Gateway/HTTPRoute/NetworkPolicy/DNS/TLS 诊断；StorageClass/PVC/expand/snapshot/restore/retain/reclaim |
| G5 监控/HA/DR | Prometheus/Alertmanager/Grafana/logs、告警中心、SLO、3 AZ/PG/NATS/Harbor 故障、RTO/RPO、离线恢复 |
| G6 安全/GA | 外部审计、SBOM/CVE/签名复核、conformance、非实现者复装、支持矩阵、GA 评审 |

每个门失败即保持 `blocked`；不得用“其他门通过”抵消。

### 3. 领域动作统一走 Intent/Operation，不新增旁路

所有新增动作复用现有 Intent/Operation 模式，禁止 Portal 直写 Provider 或数据库：

- Node：`AddNodesRuntimeTarget`、`CordonNode`、`DrainNode`、`RemoveNode`、`ReplaceNode`、`UpgradeNode`。
- Edge：`EnrollEdgeGroup`、`ReenrollEdge`、`RetireEdge`、`SetEdgeOfflineCachePolicy`。
- Network：`InstallCNI`、`UpgradeCNI`、`ApplyGateway`、`ApplyHTTPRoute`、`ApplyNetworkPolicy`、`DiagnoseIngress`、`RotateDNSTLS`。
- Storage：`ProvisionStorageClass`、`ExpandPersistentVolumeClaim`、`CreateVolumeSnapshot`、`RestoreVolumeSnapshot`、`RetainReleasedVolume`、`ReclaimReleasedVolume`。
- Monitoring：`CreateAlertRoute`、`AcknowledgeAlert`、`ClaimAlert`、`SilenceAlert`、`SetSLOConfig`。

未实现动作在 BFF 层返回 `UNSUPPORTED` + 稳定 reason code；Portal 只显示真实不可用状态。

### 4. 每个动作统一状态机

```text
requested -> planned -> authorized -> executing -> verifying -> succeeded
                         |              |            |
                         v              v            v
                      blocked        failed      compensated
```

- `blocked` 表示证据/前置不满足，不得进入 executing。
- `failed` 必须保留审计、Operation、事件和补偿结果。
- 不可逆迁移、PVC 缩容、re-backing 在 plan 阶段拒绝；需要前向修复或整组恢复。

### 5. 环境与基础设施先于功能

- 3 AZ 必须是独立故障域，不接受 3 台同区主机。
- Harbor HA 使用 2+ 实例 + 外部 PG/Redis/S3 或复制 backing；受信 CA；robot 凭据按最小权限轮换。
- 单默认 StorageClass、单一 CNI/Gateway/CSI 矩阵；多实现不进入本变更。
- 离线环境只允许内部 Harbor/cache；任何公网 registry/DNS fallback 失败关闭。

### 6. 监控以可行动告警和 SLO 为闭环

- Prometheus/Alertmanager/Grafana/日志后端为 T1；租户/目标标签来自受信身份，不接受客户端自填。
- 告警覆盖 Node NotReady、target STALE、PVC/磁盘、证书、CNI、Provider 错误、Outbox/JetStream 积压、PG/NATS/Harbor 故障。
- Portal 告警中心支持确认/认领/静默/跳转；告警 → 资源 → Operation → 日志/指标 → Runbook。
- SLO dashboard 显示错误预算、容量、证书到期；后端不可用时显示 `Unknown`，不伪造健康。

### 7. 证据分级与发布门

| 证据级别 | 来源 | 可否生产 |
|---|---|---|
| lab | kind/Debian/单机/fixture | 否 |
| functional | `functionalTest=true`、真实资源但非生产环境 | 否 |
| production | 正式 lock、真实 3 AZ/Ubuntu、禁公网、外部审计、非实现者 | 是 |

- 每条 production 证据必须绑定 release lock、镜像 digest、Chart/CLI、迁移 checksum、OS/K8s、profile、backing、目标 UID、命令、时间、报告。
- 证据过期、目标不符、摘要不符或环境条件缺失即失败关闭。
- `productionAuthorized=false` 直到 G6 关闭。

### 8. 跨平面与安全边界

- 不新增共享数据库；平台/市场/制品 plane 保持独立 DB/角色。
- Secret 仅使用 SecretReference；禁止 Portal 直连 NATS；机器人/证书/KMS 凭据不入库、不日志、不渲染。
- 节点/边缘动作必须校验 tenant、workspace、target ownership 和权限交集；审计事件带 actor/tenant/target/Operation。
- NetworkPolicy/Gateway 变更必须经过 Provider 和 conformance，不允许 UI 直接生成任意 YAML。
- 离线包和镜像必须签名/校验 digest；SBOM/CVE 门阻断高危未豁免项。

## Architecture

```text
Portal / CLI
   │  typed Intent (tenant/workspace scoped)
   ▼
BFF / apiserver ── auth/RBAC/tenant checks
   │
   ▼
Operation Store (PostgreSQL) ── Outbox ── NATS JetStream
   │                                          │
   ▼                                          ▼
operation-worker / provider workers     alert/notification workers
   │
   ├── node/edge lifecycle provider
   ├── network provider (Cilium/Calico/KubeOVN/Gateway)
   ├── storage provider (HLVM/TopoLVM/CSI)
   └── monitoring/read-model projections

Evidence register (Git + JSON) ← functional/production drills
```

所有写入路径必须经过 Operation；读模型只投影，不作为写入事实。

## Data / API / Event Contracts

- 复用 `Operation`、`ExecutionPlan`、`OutboxEvent`、`Alert` 现有 schema；不新增中间件。
- 新动作使用现有 `Intent` envelope：`apiVersion: hnb.io/v1`，kind 为动作名，metadata 含 idempotencyKey，spec 只含引用与期望版本。
- 每个动作返回 `operationId`、`planDigest`、`blockers[]`、`unsupportedReason`（如适用）。
- 领域状态由 Operation/Provider 投影；UI 不维护独立状态机。
- 证据记录为 JSON，字段包含 `requirementId`、`level`、`releaseLockDigest`、`imageDigests`、`targetUid`、`environment`、`startedAt`、`finishedAt`、`result`、`reportPath`。

## Risks / Trade-offs

- **3 AZ/Harbor HA 未就绪** → 所有 HA/DR 证据无法产生；先关闭 G0，必要时租用独立 AZ 资源。
- **四域同时交付** → 周期长、并行冲突；按 G3/G4 分域，每域单独验收，禁止跨域“打包通过”。
- **无独立 SRE/安全 owner** → 外部审计/评审成为关键路径；预算和档期提前锁定。
- **air-gap 闭包遗漏** → 正式 lock 与 bundle 从 G1 开始，不以联网补包；引入签名/摘要门。
- **Portal fixture 残留** → BFF 返回 `UNSUPPORTED`，E2E 禁止 mock；发布前扫描 fixture/常量。
- **证据被 lab 结果污染** → 证据分级 + target UID + release digest 绑定；登记表 `done` 必须有 production 证据。

## Migration Plan

1. 建立 closure register，录入本变更所有 Requirement 与当前证据/blocker。
2. 关闭 G0 环境；生成正式 lock/bundle/SBOM/签名（G1）。
3. 在真实 Ubuntu/3 AZ 执行 install/upgrade/rollback/full restore（G2）。
4. 按节点/边缘、网络/存储顺序接入真实 API/Portal 和 E2E（G3/G4）。
5. 接入监控/SLO/告警中心，执行 3 AZ/PG/NATS/Harbor/离线恢复演练（G5）。
6. 外部审计、conformance、非实现者复装、支持矩阵和 GA 评审（G6）。
7. 失败时保留 PG/JetStream/PVC/身份撤销记录；不可逆路径前向修复或整组恢复。

## Open Questions

- 3 个独立 AZ 是否已可用，还是仍需采购？
- Harbor HA 的外部 PG/Redis/S3 backing 是否可用？
- air-gap 是物理隔离还是允许内部 mirror？
- 边缘节点是否统一 Ubuntu 24.04/amd64 且 ≥4GB？
- 外部安全审计与独立 HA/DR 评审是否已有预算/档期？
- 监控后端是否复用现有 Prometheus/Grafana 还是新建？
