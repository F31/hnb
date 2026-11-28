# Proposal: production-platform-hardening

**Change ID:** `production-platform-hardening`
**分级:** T0/T1 横切加固；不新增 T2/T3 业务平面
**影响平面:** 控制面、Operation、Provider、RuntimeTarget、Portal、安全、可观测性、发布、备份、Fleet
**依赖变更:** `close-production-lifecycle-gaps`、`deliver-production-liteha-closure`、`standardize-hnb-deployment-toolkit`
**迁移影响:** 规划中；涉及 CRD 投影、token/enrollment、备份执行与安全门禁时逐项给出迁移/回滚
**状态:** proposal

## Why

HNB 已经完成微内核 + Provider + Operation Engine + 离线发布门禁的代码闭环，`Minimal` 已认证，chart suite 32/32、Resource UI 84 tests 通过。但对照 Rancher、OpenShift、KubeSphere、Karmada/OCM、Crossplane、Backstage、Argo CD/Flux 等产品，当前仍存在四个结构性短板：

1. **生产证据不足**：HA3N/Fused3/LiteHA、Harbor HA、监控、备份恢复、60s/72h E2E 仍 blocked。
2. **平台工程化偏弱**：27 个 Go 模块、26+ 子 chart、Provider 运行时重复实现，组件数量和运维面偏大。
3. **标准化不足**：缺 CRD 投影、GitOps 交接、策略即代码、准入与供应链签名、OIDC/mTLS。
4. **规模化未证明**：PostgreSQL 单写、outbox 扇出、Provider 并发、读模型和容量基线缺压测与 tracing。

如果继续按功能点堆叠，会把“可演示的控制面”误判为“可生产、可规模化、可生态化”的平台。本变更把上述差距收敛为一条分阶段、可验收的 OpenSpec 加固计划。

## What Changes

- 建立 **Phase 0 生产门槛**：HA 拓扑、单点消除、备份执行、Harbor/监控/安全基线、真实 E2E。
- 建立 **Phase 1 平台工程化**：Provider runtime SDK、多角色二进制、CRD 投影、GitOps/Policy 交接、SSO/mTLS/供应链。
- 建立 **Phase 2 规模化与生态**：Fleet、管理面轻量 profile、Edge/Nano、容量/性能、Tempo/Temporal 评估。
- 新增统一的 **production readiness gate**：任一 P0 失败时 `productionAuthorized=false`，禁止用 fixture/lab/synthetic 证据替代。
- 明确**不做什么**：不整体替换 Operation Engine；不复制 Rancher/OpenShift 全家桶；未压测前不承诺高性能；未真实 E2E 前不扩大功能面。
- 将每个优化项映射到 Requirement、证据、回滚和退出判据，形成后续实现任务。

## Capabilities

### New Capabilities

- `platform-production-hardening`: 定义 HNB 从控制面 MVP 走向可生产、可扩展、可规模化平台的分阶段要求，覆盖 HA、安全、备份、Provider 运行时收敛、声明式控制、可观测性、容量、Fleet 与轻量 profile。

### Modified Capabilities

<!-- 无。现有 capability 的具体行为保持不变；本变更新增横切生产加固门与演进要求。 -->

## Impact

- **代码/API**：`cmd/apiserver`、`cmd/platform-api`、`cmd/operation-worker`、`cmd/cluster-agent`、`cmd/hnbctl`、Provider、`pkg/*`、`deploy/charts/hnb`、`web/`。
- **数据与契约**：新增 CRD 投影、备份执行模型、Provider runtime 契约、安全/可观测字段；DB 继续作为审计与事务事实源。
- **基础设施**：3 AZ/5 节点 HA3N、外部 PG/NATS 或 in-cluster HA、Harbor HA/TLS、Prometheus/Grafana/Loki/Tempo、对象存储、OIDC IdP、签名/扫描服务。
- **运维**：PDB/anti-affinity/topology spread、Alertmanager HA、备份恢复演练、容量基线、SLO 与支持包流程。
- **兼容性**：Minimal 保持兼容；LiteHA/Fused3/HA3N 只有在对应证据通过后才从 blocked 升级；ManagementFleet/Nano 为新增 candidate profile。
- **安全/合规**：OIDC/LDAP/SSO、mTLS/SPIFFE、镜像签名/准入、Secret 轮换、供应链 SBOM、审计导出。
- **回滚**：CRD 投影可回退到 DB-only；Provider runtime 多角色可回退到独立进程；安全门禁失败关闭，不允许降级绕过。
