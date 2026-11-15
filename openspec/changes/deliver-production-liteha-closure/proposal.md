## Why

HNB 已完成 Minimal 与 LiteHA/in-cluster HA 的 lab 闭环，但生产声明仍缺三个不可替代的条件：真实 3 故障域、完整离线/air-gap 交付、以及覆盖节点/边缘/存储/网络的真实控制台生命周期。当前仓库同时存在单实例 Harbor 隧道、lab seed、静态 bootstrap 凭据、只读或 fixture-backed 运维页面，以及只在 lab 成立的证据。继续按功能点推进会把“可演示”误当成“可生产”。

本变更冻结首个生产档位为 **LiteHA + in-cluster HA + air-gap**，以 3 个云端故障域、真实受信 Harbor、真实控制台四域生命周期和可复现发布证据为退出条件。团队没有独立 SRE、安全、前端 owner，因此采用精简交付模型：单一支持矩阵、单一 CSI/CNI/Gateway、按阶段门验收，外部安全与 HA/DR 评审作为不可跳过的发布门。

## What Changes

- 冻结生产范围：LiteHA、in-cluster HA、离线/air-gap、云上 3 故障域、控制台同时覆盖节点/边缘/存储/网络。
- 建立生产发布门：正式离线包、非实现者复装、真实 Harbor HA/受信 TLS、3 AZ 故障演练、备份恢复、SLO/RTO/RPO 与安全审计。
- 把 lab-only 路径逐项转为生产路径或显式拒绝：admin Secret 轮询、DB seed、反向 SSH/socat、单实例 Harbor、`skip_verify`、root agent、2C/2GB 边缘。
- 补齐控制台生命周期：节点加入/排空/移除/升级、边缘入网/重入网/退役、存储供给/扩容/快照/恢复、网络 CNI/策略/入口诊断。
- 将离线依赖闭包、material lock、Harbor mirror、3 AZ 预检、恢复 manifest 和证据 registry 纳入同一发布物料。
- 采用精简交付模型：3–4 FTE 核心团队、8×5 运维、单一支持矩阵；外部安全审计和独立 HA/DR 评审作为 GA 门。
- 首个生产声明只覆盖实测矩阵；未完成项保持 `blocked/partial`，不得由 lab 或较低层证据推导通过。

## Capabilities

### New Capabilities

- `production-closure`：LiteHA 生产档位的范围、离线交付、3 故障域 HA/DR、控制台生命周期、运维支持边界和发布证据门。

### Modified Capabilities

- `platform-product-readiness`：将生产证据与 lab/候选证据严格分层，并把精简团队和外部评审写入发布门。
- `profile-shape`：将 LiteHA + in-cluster HA 固定为首个生产组合，其他组合不随本变更获得生产资格。
- `profile-upgrade`：要求正式离线包可升级/回滚/恢复，不以联网环境结果推导。
- `portal-experience`：要求节点、边缘、存储、网络四域生命周期由真实 API 驱动，禁止 fixture/mock/lab SQL。
- `observability-dr`：要求 3 故障域、Harbor HA、备份恢复和 air-gap 恢复证据。
- `provider-conformance`：要求生产动作登记、有效期和实际镜像摘要一致。
- `identity-tenancy`：要求 tenant onboarding、凭据轮换和 Harbor robot 凭据脱离 lab 脚本。
- `deployment-governance`：要求离线物料闭包、Harbor HA、3 AZ 预检和受信 TLS 作为安装前置。

## Impact

- **代码与物料**：`cmd/hnbctl`、`cmd/apiserver`、`cmd/platform-api`、`cmd/operation-worker`、`cmd/cluster-agent`、Provider、`deploy/charts/hnb`、`web/`、`docs/deployment`、`docs/acceptance`。
- **基础设施**：3 个云故障域、3 control-plane、至少 3 worker、Harbor HA、受信 CA/DNS、离线 artifact 仓库、边缘节点 ≥4GB。
- **运维**：8×5 支持 + 明确升级路径；无独立 SRE 时由平台负责人兼任可靠性 owner；无独立安全 owner 时外部审计为发布门。
- **迁移**：租户创建补齐默认 workspace；生产 bootstrap 改为外部 Secret/KMS；lab seed 与静态 token 不进入生产包。
- **回滚**：保留 PG/JetStream/PVC/身份撤销记录；不可逆迁移走前向修复或整组恢复；失败计划不得产生半安装状态。
- **非目标**：StandardHA/Enterprise、多 CSI/CNI/Gateway、多 OS/多架构、任意 YAML、7×24 支持、未实测的跨 AZ/跨云容灾。
