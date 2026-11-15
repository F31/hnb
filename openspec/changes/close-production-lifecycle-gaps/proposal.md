# Proposal: close-production-lifecycle-gaps

**Change ID:** `close-production-lifecycle-gaps`
**分级:** T1（平台生命周期与发布门）；不新增 T2/T3 可选组件
**影响平面:** 平台内核、Operation、Portal、Provider、Edge、发布/运维；不涉及 AI Extension Plane

## Why

HNB 已完成 kind/lab 级安装、升级、回滚、恢复、RTO/RPO、独立 registry、Harbor TLS/auth 和复制验证，但这些结果统一标记为 `functionalTest=true`、`productionAuthorized=false`。当前仍缺 3 AZ、Harbor HA、真实 Ubuntu 主机、默认 StorageClass、accepted GatewayClass、节点/边缘/网络/存储/监控的 Day-2 生命周期、SBOM/CVE/签名、外部安全审计和非实现者复装。若继续把 lab 结果累积成“已闭环”，会把可演示误判为可生产。

本变更不重新定义 LiteHA 产品范围，而是把 `deliver-production-liteha-closure` 及其依赖变更中所有 `partial/blocked` 项拆成一条可验收的生产闭环 backlog，并明确每个任务的 Requirement ID、证据、门禁和退出判据。

## What Changes

- 新增跨域生产闭环能力：环境/拓扑、发布供应链、集群生命周期、节点/边缘、网络、存储、监控/SLO、安全/Conformance、非实现者复装与 GA 门。
- 把当前所有未闭环项映射为可追踪任务，不允许用 kind、fixture、mock、单主机、联网环境、synthetic release 或手工 SQL 当作生产证据。
- 生产声明只覆盖实测矩阵；任一 P0/门禁失败时保持 `productionAuthorized=false`，并输出稳定 blocker 原因。
- 统一领域 API/Operation 契约：节点、网络、存储、监控动作必须走真实 BFF → Operation → Provider；未实现动作返回 `UNSUPPORTED`，不得在 Portal 展示 fixture 数据。
- 把正式离线包、Harbor HA/受信 TLS/robot 轮换、备份恢复 manifest、RTO/RPO、SBOM/CVE/签名、外部审计和非实现者复装纳入同一发布证据链。
- 本变更是 `deliver-production-liteha-closure` 的**补口变更**，不替代其已冻结的 LiteHA/in-cluster-ha/air-gap 范围，也不认证 StandardHA/Enterprise。

## Capabilities

### New Capabilities

- `production-lifecycle-closure`: 定义生产前必须关闭的环境、发布、集群、节点/边缘、网络、存储、监控、安全与 GA 门；规定证据分级、失败关闭和 `UNSUPPORTED` 边界。

### Modified Capabilities

<!-- 无。现有能力的具体行为仍由既有 specs 定义；本变更新增跨域闭环门，不重写既有 Requirement。 -->

## Impact

- **代码/API**：`cmd/hnbctl`、`cmd/apiserver`、`cmd/platform-api`、`cmd/operation-worker`、`cmd/cluster-agent`、Provider、`deploy/charts/hnb`、`web/`。
- **数据与契约**：节点/边缘/网络/存储动作复用既有 Intent/Operation/Outbox，不新增旁路写入；新增生产证据与 blocker 字段。
- **基础设施**：3 个独立 AZ、3 control-plane + 3 worker、Harbor HA、受信 CA/DNS、默认 StorageClass、accepted GatewayClass、离线 artifact 仓库、≥3 台 4GB 边缘。
- **运维**：8×5 支持；无独立 SRE 时平台负责人兼任可靠性 owner；外部安全审计和独立 HA/DR 评审为 GA 门。
- **迁移**：无新增数据库中间件；现有 lab-only 路径逐项转为生产路径或显式拒绝。
- **回滚**：任务涉及 schema/API 时必须提供前向修复或整组恢复；不可逆迁移、PVC 缩容、re-backing 默认拒绝。
- **兼容性**：仅声明实测 Ubuntu 24.04/amd64、Kubernetes 1.36.x、CNPG、JetStream、Cilium 1.20.x、Traefik/Gateway API、HLVM/TopoLVM；其他组合保持 blocked。
- **安全/合规**：SBOM/CVE/签名、Secret/KMS/robot 轮换、RBAC/租户隔离、离线包完整性和外部审计均为发布前置。
