# Design: production-platform-hardening

## Context

HNB 当前是 “微内核 + Provider + Operation Engine + Portal 插件”的控制面。写路径是 RuntimeIntent/CompositionRelease → ExecutionPlan → Operation → Provider；PostgreSQL 是事实源，Outbox + NATS JetStream 负责异步；读模型和 Portal BFF 提供资源视图。

最近完成的离线切片包括 topology apply binding、node maintenance/upgrade/drain preflight、backup read model/plan、CCNP/policy trace、Harbor tenant project、OCI metadata、release promote/yank、retained-volume provider、token refresh、management-fleet candidate。`Minimal` 已认证，chart suite 32/32，Resource UI 84 tests 通过。

约束：

- 不破坏 Operation 唯一写入路径。
- NATS 不作为状态机、Secret 或大文件数据面。
- Provider/RuntimeTarget/Gateway/Edge 变更必须有兼容矩阵和 conformance 计划。
- 生产声明只覆盖实测矩阵；lab/fixture 不能替代。
- Portal 使用 Vue 3 + TS + Vite；核心/Provider/CLI 默认 Go。

## Goals / Non-Goals

**Goals:**

1. 把 HA、备份、Harbor、监控、安全、真实 E2E 从 blocked 推进到可验证。
2. 收敛 Provider 运行时和组件数量，降低 27 模块/26+ chart 的运维复杂度。
3. 引入 CRD 投影、GitOps/Policy 交接、OIDC/mTLS、签名/准入、OTel。
4. 建立容量/性能基线，证明 PG/outbox/provider/read model 可扩展。
5. 完成 ManagementFleet、Nano/Edge profile 的产品化边界。

**Non-Goals:**

- 不替换 Operation Engine；Temporal/Cadence 仅做评估。
- 不复制 Rancher/OpenShift 全家桶。
- 不在本变更内实现 HPA/VPA/KEDA、服务网格全量、AI/数据平面。
- 不承诺未压测的并发/规模指标。
- 不引入数据库共享或 Provider 执行旁路。

## Architecture

```text
                         ┌─────────────────────────────┐
                         │ OIDC / LDAP / SCIM          │
                         └──────────────┬──────────────┘
                                        │
Portal (Vue plugin) ── HTTPS ──> apiserver (BFF/read model)
                                        │
                                        ├── platform-api (intent/operation/policy)
                                        │        │
                                        │        ├── PostgreSQL (facts, audit, outbox)
                                        │        └── Outbox ──> NATS JetStream
                                        │                         │
                                        │                  operation-worker
                                        │                         │
                                        │                  Provider Runtime SDK
                                        │             ┌───────────┼───────────┐
                                        │      lifecycle     network     storage/...
                                        │             │
                                        └── CRD projection <── controllers
                                                     │
                                              K8s / Karmada / CAPI / Edge
```

关键新增：

- **CRD 投影**：`RuntimeTarget`、`HnbOperation`、`Release`、`BackupPolicy`、`MaintenancePolicy`。
- **Provider Runtime SDK**：统一 HTTP server、auth、contract、health、metrics、idempotency/fencing。
- **Backup Engine**：Policy → Task → Restore，按组件 executor 执行。
- **Policy/GitOps 交接**：HNB 产出声明/OCI/审批结果，Argo/Flux 负责持续同步。
- **OTel**：BFF → Operation → Provider → RuntimeTarget 全链路 trace。

## Decisions

### D1. DB 仍是事实源，CRD 只做投影

**Decision:** PostgreSQL 继续保存 Operation/Intent/审计事实；CRD 是只读/可调和投影，不替代 DB。

**Why:** HNB 已有 outbox、fencing、审计、审批和跨目标一致性；直接改成 CRD-only 会重写状态机并丢失审计优势。

**Alternatives:** CRD-only（Kubernetes 原生但跨集群/非 K8s target 弱）；双写（一致性风险）。
**Rollback:** 关闭 CRD controller，保留 DB-only 路径。

### D2. Provider Runtime SDK + 多角色二进制

**Decision:** 抽公共 SDK；小 profile 支持一个二进制承载多个 provider role，HA/Pro 仍可拆进程。

**Why:** 27 个独立模块重复实现 server/auth/health/error/metrics；小规模部署过重。

**Alternatives:** 全部合并成单体（隔离差）；保持现状（运维成本高）。
**Rollback:** 通过 profile 开关回到独立进程部署。

### D3. HA 与单点消除优先于新功能

**Decision:** Phase 0 先做 3 AZ/5 节点、PDB、anti-affinity、topology spread、priorityClass、Alertmanager HA、token/enrollment、Harbor HA、备份执行。

**Why:** 当前 blocked 项集中在生产证据和单点，而不是功能数量。

**Alternatives:** 先做 GitOps/Portal 生态（风险后移）。
**Rollback:** profile 保持 blocked，不提升生产声明。

### D4. 安全基线采用标准组件

**Decision:** OIDC/LDAP/SSO（Dex/Keycloak 兼容）、mTLS/SPIFFE（SPIRE 或 Linkerd）、Kyverno/OPA、cosign + Trivy + SBOM。

**Why:** 自研这些能力收益低，标准生态成熟；HNB 聚焦 Provider/Operation。

**Alternatives:** 全自研（成本高、审计难）。
**Rollback:** 安全门禁失败关闭；不允许降级绕过。

### D5. GitOps 作为交付通道，不替代 Operation

**Decision:** HNB Market/Release 负责制品、审批、策略；Argo CD/Flux 负责持续同步；Operation 保留命令式/一次性动作。

**Why:** 声明式持续同步和命令式运维是不同语义，强行统一会扭曲两者。

**Alternatives:** 全部 Operation（漂移检测弱）；全部 GitOps（一次性动作/审批弱）。

### D6. OTel + Prometheus + Loki + Tempo

**Decision:** OpenTelemetry Collector 统一采集；Prometheus 指标、Loki 日志、Tempo trace；SLO 由 HNB 告警中心聚合。

**Why:** 当前只有指标/告警 values，缺 trace/correlation；跨 BFF/Operation/Provider 排障困难。

### D7. 性能优化以基线驱动

**Decision:** 先做 1k targets / 10k operations / 100 concurrent 压测，再决定 pgx、分区、outbox 批量、读模型缓存、NATS 分区。

**Why:** 未证明瓶颈前优化容易误伤。

**Alternatives:** 直接替换 Temporal/分库（风险大）。

### D8. Fleet 采用 Karmada/OCM 兼容，不自建调度器

**Decision:** HNB 做 Fleet UI/策略/证据；调度和成员管理复用 Karmada/OCM；Cluster API 作为 provisioning 标准。

**Why:** 自建多集群调度器成本极高。

### D9. 轻量化分层

**Decision:** 新增 Nano/Edge 与 ManagementFleet；Minimal 保持完整；HA/Pro 保持独立 Provider。

**Why:** 同一套 19 workloads 不适合所有场景。

## Data Model

新增/扩展：

- `runtime_intents`：保持事实源；增加 `crd_projection_ref`、`correlation_id`。
- `operations`：增加 `trace_id`、`phase`、`failure_class`。
- `backup_policies` / `backup_tasks` / `restore_tasks`：从 read model 扩展为执行模型；增加 `repository_id`、`encryption_key_ref`、`retain_until`、`verification_status`。
- `provider_manifests`：增加签名、过期、灰度、兼容矩阵。
- `platform_audit`：保持；增加 OIDC subject、trace_id、policy_decision。
- CRD：`RuntimeTarget`、`HnbOperation`、`HnbRelease`、`HnbBackupPolicy`、`HnbMaintenancePolicy`。

## API / Event Contracts

- 新增 `POST /backups/policies`、`POST /backups/tasks`、`POST /backups/restores` 执行接口（仍走 Operation/Provider）。
- 新增 `GET /fleet/summary` 扩展（已有基础）→ `GET /fleet/targets`、`POST /fleet/policies`。
- 新增 `POST /providers/{id}/manifest:verify` 签名/过期校验。
- 新增 `POST /auth/oidc/*`、`GET /auth/me` 扩展。
- 事件：`hnb.backup.*`、`hnb.security.policy.*`、`hnb.fleet.*`、`hnb.operation.trace.*`。
- 所有事件带 `trace_id`、`tenant_id`、`idempotency_key`、`schema_version`。

## State Machines

**Operation:** 保持 10 状态；增加 `trace_id`、`failure_class`、`policy_decision_ref`；失败关闭。

**BackupTask:** `pending → running → verifying → succeeded | failed | expired`；恢复 `pending → restoring → verifying → succeeded | failed`。

**Provider manifest:** `draft → signed → active → expired → revoked`；过期/撤销后新 Operation fail closed。

## Failure Modes

| 失败 | 行为 |
|---|---|
| OIDC IdP 不可用 | 已登录会话按 TTL 继续；新登录失败关闭 |
| mTLS 证书过期 | 服务拒绝新连接；告警；不降级明文 |
| 签名验证失败 | 镜像/Provider 拒绝准入 |
| PG 主故障 | 只读/排队；HA 切换；Operation 不丢 |
| NATS 不可用 | Outbox 积压；API 可读；恢复后重放 |
| Alertmanager 单点 | HA 后仍重复投递 → 通知幂等 |
| 备份失败 | 保留失败原因；不删除旧备份 |
| CRD 投影落后 | DB 仍可读；controller 重建 |
| Provider 版本不兼容 | conformance fail closed |

## Migration Plan

1. 先加 additive schema/CRD，不改变现有写路径。
2. 通过 feature flag 开启 CRD 投影；失败可关闭。
3. Provider SDK 先用于新 provider，再迁移旧 provider。
4. 安全门禁先 audit-only，再 enforce；enforce 前必须有回滚开关。
5. 备份执行先 dry-run，再单组件，再全量。
6. 每个 profile 提升生产声明前必须有真实证据。

## Risks / Trade-offs

- [组件收敛影响隔离] → 小 profile 多角色，HA 保持独立进程。
- [CRD 投影一致性] → DB 事实源 + controller 重建 + 对账任务。
- [GitOps 与 Operation 冲突] → 明确声明式/命令式边界。
- [安全门禁误伤] → 先 audit-only、灰度、白名单、回滚开关。
- [性能优化过早] → 先压测后改。
- [Fleet 依赖 Karmada/OCM] → 保留 provider 抽象，避免强绑定。

## Open Questions

1. OIDC 采用 Dex、Keycloak 还是客户 IdP 直连？
2. mTLS 采用 SPIRE 还是 Linkerd？
3. Provider runtime 多角色是否会影响独立升级/隔离？
4. Fleet 采用 Karmada 还是 OCM 作为默认？
5. Nano/Edge 是否需要 SQLite 本地缓存？
6. Temporal 评估阈值：并发、持续时长、补偿复杂度。→ 已记录决策：见 `docs/operations/temporal-cadence-evaluation.yaml` / `.md`（任务 8.6），当前 `decision-recorded-not-triggered`，不采用。
