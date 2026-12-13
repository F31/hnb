# HNB Cloud 开放可组装云原生平台项目落地方案 V3.9.0

> **方案版本**：V3.9.0
> **文档状态**：增量修订版——继承 V3.8.5 业务范围与 V3.8.6 工程基线，选择性吸收《自研容器平台设计方案 v2.1》的差异化能力
> **编制日期**：2026-12-11
> **直接上游**：`HNB_Cloud_开放可组装云原生平台项目落地方案_V3_8_5.md`（业务范围）、`HNB_Cloud_OpenSpec_实施基线_V3_8_6.md`（工程基线）
> **参考输入**：`自研容器平台设计方案_v2.1.md`（探索稿，仅作能力来源，不作架构输入）
> **版本定位**：V3.9.0 **不重写** V3.8.5，不扩大其"阶段 0 / MVP / V1 / V1.5 / V2"阶段划分；本版只新增 7 项 T2/T3 能力包、2 项能力增强和 1 条治理约束，并冻结"不吸收项"清单，防止 v2.1 的架构路线被误当作已承诺范围。
> **核心原则**：吸收能力与机制，不吸收架构入口与事实源。

---

## 0. V3.9.0 修订说明

### 0.1 为什么需要这一版

仓库中同时存在两条设计路线：

| 路线 | 文档 | 编制日期 | 状态 | 与实现的关系 |
|---|---|---|---|---|
| V3.8.x 主线 | 落地方案 V3.8.5 + OpenSpec 基线 V3.8.6 | 2026-07-18 | **唯一实施基线**（`openspec/config.yaml` 明文声明） | 23 个 Go 模块、31 个 spec 领域、263 条 Requirement |
| v2.1 探索稿 | 自研容器平台设计方案 v2.1 | 2026-10-15 | 前瞻性方案储备，未接入 OpenSpec | 代码中 Kamaji/CAPI/ClusterClass/FinOps/IDP 等均 0 命中 |

v2.1 时间更新，但主题是 Kamaji + CAPI 统一多模式集群管理，与 V3.8.x 的微内核 + Provider + Operation 唯一执行链在架构基线上冲突。它不应被当作"V3.8.6 之后的新版方案"。本版的目的是：**把 v2.1 中真正有价值且与 V3.8.x 架构兼容的能力，以能力包形式正式纳入路线图；同时明确拒绝冲突项，消除两份方案并存带来的范围误判。**

### 0.2 本版变更摘要

| 类型 | 内容 | 分级 | 目标领域 |
|---|---|---|---|
| 新增能力包 | 8.3 环境休眠与唤醒 | T2 | 新增 `cost-optimization` 领域 |
| 新增能力包 | 8.4 FinOps 计量与预算治理 | T2 | 新增 `cost-optimization` 领域 |
| 新增能力包 | 8.6 平台金丝雀升级 | T2 | 扩展 `profile-upgrade` |
| 能力增强 | 8.8 审计证据自动化（复用既有 Trivy/Cosign/Conformance 证据链，补合规侧） | T2 | 扩展 `security-supply-chain` |
| 新增能力包 | 8.2 原地资源自治 | T3（依赖 K8s 1.27+） | 扩展 `profile-scaling` |
| 新增能力包 | 8.1 设备级 GPU 治理（设备层；数量配额层已实现，勿重复建设） | T3（DRA 1.35 已 GA、底座 1.36.x 可用；仅 ConsumableCapacity 等子特性需 Alpha 开关） | 扩展 `ai-extension` |
| 能力增强 | "创建即安全"租户基线 | T1 | 扩展 `identity-tenancy` |
| 能力增强 | 8.7 零信任免 sidecar mTLS | T2 | 扩展 `identity-tenancy`（复用现有 service identity） |
| 能力增强 | 8.9 IDP 产品语义 | T2 | 扩展 `service-blueprint` + `portal-experience` |
| 新增领域 | 可配置算力调度（调度意图 + 训练/推理转换复用，非 v2.1 来源） | T3（依赖 GPU/拓扑） | 新增 `workload-scheduling` 领域 |
| 新增领域 | 算力切分与一卡多租（HAMi 集成 + 国产 NPU/GPU 切分，非 v2.1 来源） | T3（依赖设备能力） | 新增 `accelerator-sharing` 领域 |
| 新增能力 | 算力资源看板（物理/切片/真实三口径，非 v2.1 来源） | T2（只读投影） | `accelerator-sharing` + `portal-experience` |
| 能力增强 | 宏杉存储接入与科研团队动态配额（通用接口 + 可配置，非 v2.1 来源） | T2 | 扩展 `workload-storage-control-plane` |
| 治理约束 | 冻结"不吸收项"清单 | — | 新增 §5 |

### 0.3 明确不吸收（架构冲突，冻结）

以下 v2.1 主张与 V3.8.6 §0.1 已冻结的架构基线直接冲突，**本版及后续 change 不得吸收**，除非通过完整的架构决议变更（而非普通 change）：

| v2.1 主张 | 冲突的冻结条款 | 判定 |
|---|---|---|
| CAPI CRD + GitOps(Flux) 单一声明式入口 | `[KERNEL-002]` 所有写操作必须经持久化 Operation；Gateway/Copilot/Controller 不得绕过 | 拒绝 |
| Kamaji HCP 作为管理集群控制面 | 微内核 + Provider/CapabilityPack 模型；T0 内核不硬依赖具体控制面实现 | 拒绝 |
| k0s 作为管理集群发行版 | V3.8.x 已认证 Ubuntu 24.04 / Rocky 10.1 + kubeadm + K8s 1.36.x；换底座推翻 certified 证据 | 拒绝 |
| KubeVirt 作为第四种集群模式 | RuntimeTarget 分类为 KubernetesTarget / ContainerEngineTarget / EdgeRuntimeTarget；新增类型需走架构变更 | 拒绝（v2.1 自身也列为独立立项） |
| "管理集群只编排不承载业务"作为硬约束 | 与轻量档位（Minimal 单节点既管控又承载）冲突 | 拒绝为硬约束，可作为 LiteHA+ 部署建议 |

> 说明：本清单是"不吸收为平台架构"，不代表这些技术不可作为外部集成或市场产品存在——例如 CAPI 可作为独立的集群生命周期 owner 通过 Provider 接入，但不得成为 HNB 的写入口事实源。

---

## 1. 继承的架构基线（不变）

V3.9.0 完整继承 V3.8.6 §0.1 冻结的八条架构基线，任何本版新增能力不得违反：

1. 微内核与 Provider 化；
2. 应用市场、统一制品存储、运行治理、AI Extension Plane 四平面解耦；
3. `CompositionRelease → ExecutionPlan → Operation` 唯一执行链；
4. OCI 优先、内容寻址、发布不可变；
5. Gateway API 是规范而不是具体产品；
6. AI 可选增强且无执行旁路；
7. Edge Pack 不是第五平面，云为权威、边可自治；
8. T0–T3 能力分级与阶段门槛。

**新增能力的统一约束**：本版所有新增能力均为 T2/T3 能力包或 Provider，必须通过 `CapabilityPack` 注册、受 Policy Hook 管控、经 Operation 执行、写入审计与 Read Model。关闭任一新增能力包后，V3.8.6 定义的 T0/T1 验收项必须仍全部通过（这是 V3.8.6 §1.6 的必答题）。

---

## 2. 阶段定位与推进策略

### 2.1 当前真实进度（截至 2026-12-11，用于校准排期）

| 阶段 | 状态 | 依据 |
|---|---|---|
| 阶段 0 | 已完成 | 内核可独立启动、Provider 契约冻结、37 个归档 change 大多全绿 |
| MVP | 主体完成 | 市场/平台最小闭环、S3 应用黄金路径在 lab/候选包通过 |
| V1 | **进行中，门槛未过** | `productionAuthorized=false` 全局未放行；LiteHA/HA3N/StandardHA/Enterprise 全 blocked；生产 LiteHA 预检 BLOCKED |
| V1.5 | lab 级 | Karmada/Edge 已 lab 通过，GA 未认证 |
| V2 | 未开始 | — |

活跃 change 完成度：`in-cluster-ha` 18/21、`standardize-hnb-deployment-toolkit` 43/58、`deliver-lightweight-platform-product-loop` 32/70、`close-production-lifecycle-gaps` 7/79、`deliver-production-liteha-closure` 2/49、`production-platform-hardening` 0/80。

> **注意**：`production-platform-hardening` 虽然 tasks 为 0/80，但 PDB（`db41e4d`）、拓扑分散（`b42e9c9`）、通知租约（`680c54b`）、provider runtime SDK（`1b046dc`）等代码已随近期提交落地；另有**租户 GPU 配额**（`core.Quota` 含 VGPU/VRAM/GPU，配三级校验链）已实现，但 `identity-tenancy` spec 未覆盖。tasks 勾选系统性滞后于代码，排期判断必须以代码与证据为准。

### 2.2 V3.9.0 的推进策略：先补 V1，再上新增能力

新增能力**不得挤占 V1 生产闭环的门禁资源**。排序原则：

1. **第一优先**：完成 V1 生产门禁（3 AZ/故障域、默认 StorageClass、accepted GatewayClass、air-gap 闭包、备份恢复 RTO/RPO、非实现者复装）。当前 `close-production-lifecycle-gaps`、`deliver-production-liteha-closure`、`production-platform-hardening` 是主线。
2. **第二优先**：吸收与 V1 门禁**直接互补**的 A 档能力——8.8 审计证据自动化（生产合规证据）、8.4 FinOps（运营成本治理）、8.3 环境休眠（快速见效的 TCO 证明）。
3. **第三优先**：8.6 平台金丝雀升级（强化 V1 升级治理）、8.2 原地资源自治、8.1 设备级 GPU 治理、B 档增强。
4. **纪律**：每项新增能力立项前必须回答"关闭该能力包后 T0/T1 是否仍通过"，并在 `openspec/changes/` 下走完整 change 流程，不直接改主规格。

---

## 3. 新增能力规格（OpenSpec delta 草案）

> 以下为可直接拆分到 `openspec/changes/<change-id>/specs/<domain>/spec.md` 的 delta 规格。每个 Requirement 使用行为优先的 SHALL 语句、稳定 ID、Traceability 和 GIVEN/WHEN/THEN Scenario，符合 V3.8.6 §2 的 `rules.specs`。

### 3.1 新领域 `cost-optimization/spec.md`

```markdown
# cost-optimization

## Purpose
定义环境休眠与 FinOps 成本治理能力，使平台能够在不影响已交付业务的前提下回收闲置算力、提供容器级成本可见性并执行预算护栏。

## Requirements

### Requirement: [COST-001] 环境休眠与唤醒
HNB SHALL 允许对标记为 dev/test/preview 的环境配置空闲休眠策略；在空闲窗口到达后，SHALL 通过 Operation 将工作负载副本归零或降低到最小副本，SHALL NOT 删除 PVC、SecretReference 或应用定义。唤醒请求 SHALL 经 Operation 执行并在就绪后恢复服务。

**Traceability:** v2.1 §8.3, KERNEL-002, OP-005

#### Scenario: 空闲环境归零保留数据
- **GIVEN** 一个标记为 preview 的环境且连续 2 小时无请求
- **WHEN** 休眠策略触发
- **THEN** 平台创建 Operation 将 Deployment 副本归零
- **AND** PVC 保持 Bound、应用定义和 SecretReference 保持不变
- **AND** 该 Operation 可在审计日志中追溯

#### Scenario: 休眠不触碰生产环境
- **GIVEN** 一个标记为 production 的环境
- **WHEN** 休眠策略配置尝试应用于该环境
- **THEN** 平台拒绝并给出原因码 `HIBERNATE_PRODUCTION_REFUSED`

### Requirement: [COST-002] 容器级成本归属
HNB SHALL 从 Read Model 提供按租户、项目、环境和标签维度的容器级成本视图；成本数据 SHALL 来源于 approved 的 OpenCost 或等价 Provider，SHALL NOT 由平台自行推算或伪造。成本视图 SHALL 标注数据来源、采集时间和置信度。

**Traceability:** v2.1 §8.4, KERNEL-003, OBS-001

#### Scenario: 成本视图可追溯来源
- **GIVEN** 一个已启用成本 Provider 的租户
- **WHEN** 租户管理员查询命名空间成本明细
- **THEN** 响应包含 Pod/命名空间/标签维度金额
- **AND** 响应标注 Provider 名称、最后采集时间和数据完整性状态

### Requirement: [COST-003] 预算护栏与降级执行
HNB SHALL 支持租户预算（货币维度，跨集群联邦）配置；预算耗尽时 SHALL 先尝试排队、降配或转 spot 等降级策略，SHALL NOT 直接拒绝所有新负载。降级决策 SHALL 引用明确的策略 ID 并写入审计。

**Traceability:** v2.1 §8.4, TENANT-003, OP-006

#### Scenario: 预算耗尽转降配
- **GIVEN** 租户当月预算已用尽且配置了降配策略
- **WHEN** 提交一个新的开发负载
- **THEN** 平台按策略降低 requests 或转 spot 节点池后执行
- **AND** 决策策略 ID 和预算快照写入审计

#### Scenario: 无降级策略时排队
- **GIVEN** 预算耗尽且无可用降级策略
- **WHEN** 提交新负载
- **THEN** 负载进入等待队列并给出原因码 `BUDGET_QUEUED`
- **AND** 不产生失败 Operation
```

### 3.2 扩展 `profile-upgrade/spec.md`（平台金丝雀升级）

> **现状核对（2026-12-11 代码实测）**：`cmd/platform-api/internal/engine/planner.go` 的 `stepsForUpgrade` 已有 `upgrade.canary` 步骤（`StepType: "helm"`），但**不具备金丝雀语义**——没有批次推进、健康度判定和自动暂停，只是单次 helm 应用。本 Requirement 补的是这三项语义，不是新增步骤名。

```markdown
### Requirement: [PUPG-007] 平台金丝雀升级
HNB SHALL 在平台自身版本升级时支持金丝雀批次：先在 canary 目标验证健康度指标，达标后按批次推进，异常时自动暂停后续批次。健康度判据 SHALL 在升级计划中显式声明，SHALL NOT 仅以 Pod Running 作为达标条件。

**Traceability:** v2.1 §8.6, PUPG-002, OBS-002

#### Scenario: 健康度不达标自动暂停
- **GIVEN** 一个 3 批次平台升级计划，canary 批次已完成
- **WHEN** canary 目标的 Operation 滞留 SLO 超过阈值或登录探测失败
- **THEN** 平台暂停后续批次并给出原因码 `CANARY_HEALTH_FAILED`
- **AND** 已完成的 canary 批次保留现场供诊断

#### Scenario: 升级不绕过 Operation
- **GIVEN** 平台升级批次推进中
- **WHEN** 任一节点版本变更发生
- **THEN** 该变更由持久化 Operation 执行
- **AND** 无直接修改控制面工作负载的旁路
```

### 3.3 扩展 `security-supply-chain/spec.md`（审计证据自动化）

> **现状核对（2026-12-11 代码实测）**：证据链已有相当基础，**不是从零新建**——`pkg/appstore/security/scanner.go` 已集成 Trivy（Harbor 内置 + 独立 Trivy Server 回退）、`core.PackageSignature` 已做 Cosign 签名校验、`core.ConformanceEvidence` / `SignedConformanceReport` 已是带签名与摘要的一致性证据结构（全库 `evidence` 命中 133 处）。本 Requirement 的增量是**合规侧**：CIS 持续扫描、配置漂移检测、SOC2/等保控制项映射、以及按 release lock 自动打包。实施时应复用既有证据结构与签名机制，不得另建一套证据事实源。

```markdown
### Requirement: [SEC-006] 合规证据自动生成
HNB SHALL 提供 CIS Benchmark 持续扫描、配置漂移检测及等保/SOC2 证据包的自动生成能力；证据 SHALL 绑定 release lock digest、目标 UID、采集时间和环境标识，SHALL 区分 lab / functional / production 三个等级。functional 证据 SHALL NOT 用于生产授权。

**Traceability:** v2.1 §8.8, SEC-002, PLC-001

#### Scenario: 证据包绑定发布身份
- **GIVEN** 一个已交付候选包的环境
- **WHEN** 生成 SOC2 证据包
- **THEN** 证据包包含 release lock digest、目标 UID 和采集时间
- **AND** 每条证据标注等级为 lab/functional/production

#### Scenario: functional 证据不得生产授权
- **GIVEN** 只有 functional 级证据的 LiteHA 环境
- **WHEN** 请求将环境标记为 productionAuthorized
- **THEN** 平台拒绝并给出 blocker 原因
- **AND** 拒绝结果进入审计
```

### 3.4 扩展 `profile-scaling/spec.md`（原地资源自治）

```markdown
### Requirement: [PSCALE-004] 原地垂直调整
HNB SHALL 在目标 Kubernetes 版本支持 InPlacePodVerticalScaling 时，提供不重启容器的 CPU/内存原地调整；不支持的目标 SHALL 回退到现有"改 requests + 滚动重启"路径并明确告知。Alpha 特性 SHALL 默认关闭、以开关启用。

**Traceability:** v2.1 §8.2, PSCALE-002, KERNEL-002

#### Scenario: 支持时原地调整
- **GIVEN** 目标 K8s 版本 ≥1.27 且特性开关启用
- **WHEN** 请求垂直扩容某工作负载
- **THEN** 平台通过 Operation 原地调整 resources
- **AND** 容器未发生重启

#### Scenario: 不支持时安全回退
- **GIVEN** 目标 K8s 版本不支持原地调整
- **WHEN** 请求垂直扩容
- **THEN** 平台回退到滚动重启路径并标注 `INPLACE_UNSUPPORTED`
- **AND** 不静默失败
```

### 3.5 扩展 `ai-extension/spec.md`（设备级 GPU 治理）

> **现状核对（2026-12-11 代码实测）**：**数量层配额已实现**——`pkg/core/target.go` 的 `core.Quota` 已含 `GPU` / `VGPU` / `VRAM` 字段，`cmd/apiserver/internal/application/tenant/service.go` 已有租户→工作空间→命名空间的三级配额校验（含 `NamespaceQuotaFitsAllocation`）。**缺失的是设备层**：单卡粒度污点、故障卡隔离、可消耗容量模型在代码中 0 命中（`devicePlugin`/`InPlace` 均为 0）。因此 AI-006 与已有配额是**分层互补**关系（配额管"分多少"，本 Requirement 管"哪张卡、怎么维护"），实施时不得重复建设配额。

```markdown
### Requirement: [AI-006] 设备级算力治理
HNB SHALL 在具备 DRA 与设备污点能力的目标上，提供单 GPU 设备的污点/下线维护能力，该操作 SHALL NOT 影响同一节点的其他可用设备。GPU 共享与小数配额 SHALL 通过 Provider 暴露的可消耗容量模型实现。

> **版本前提（2026-12-11 核验）**：DRA 自 **K8s v1.35 起已 GA**，本平台认证底座为 1.36.x，**可直接使用，不再需要 Alpha 开关**；仅 `ConsumableCapacity`、设备污点等子特性仍可能处于 Alpha，这些 SHALL 默认关闭、以开关启用。实现时不得因"DRA 是 Alpha"而把整条设备治理路径一并推迟。

**Traceability:** v2.1 §8.1, AI-002, RT-003

#### Scenario: 单设备下线不波及其他设备
- **GIVEN** 一个 8 卡节点，其中 2 号卡故障
- **WHEN** 运维请求下线 2 号卡
- **THEN** 平台仅对 2 号卡施加设备级污点
- **AND** 其余 7 张卡继续调度新 Pod

#### Scenario: AI 平面关闭时无残留
- **GIVEN** AI 能力包被停用
- **WHEN** 平台继续执行一个普通应用部署
- **THEN** 部署不依赖任何设备治理 Provider
- **AND** 无残留 GPU 设备状态影响普通工作负载
```

### 3.6 扩展 `identity-tenancy/spec.md`（创建即安全 + 免 sidecar mTLS）

```markdown
### Requirement: [TENANT-009] 创建即安全基线
HNB SHALL 在租户命名空间创建时自动注入准入基线：默认拒绝 NetworkPolicy、受限 SecurityContext 和资源配额。注入 SHALL 由平台策略控制器完成，SHALL NOT 依赖租户手工配置。高安全租户 SHALL 支持专属节点池和出口流量控制。

**Traceability:** v2.1 §7/§8.5, TENANT-006, SEC-003

#### Scenario: 新建租户自动获得基线
- **GIVEN** 平台管理员创建一个新租户命名空间
- **WHEN** 命名空间创建完成
- **THEN** 默认拒绝 NetworkPolicy、受限 SecurityContext 和 ResourceQuota 已就位
- **AND** 审计记录注入来源和策略版本

#### Scenario: 高安全租户强制独立集群
- **GIVEN** 租户 SLA 声明"跨租户泄露=安全事件"
- **WHEN** 该租户申请工作负载空间
- **THEN** 平台强制分配独立集群而非共享集群命名空间
- **AND** 控制台展示该租户的隔离级别与合规状态

### Requirement: [TENANT-010] 免 sidecar 工作负载身份
HNB SHALL 在目标支持 Pod Certificates 与 ClusterTrustBundle 时，提供免 sidecar 的短周期 mTLS 身份下发方式，作为现有 service identity 的可选实现；SHALL NOT 引入独立于现有身份体系之外的事实源。

**Traceability:** v2.1 §8.7, P1-ING-004, P1-ING-005

#### Scenario: 证书自动轮转
- **GIVEN** 一个启用免 sidecar 身份的工作负载
- **WHEN** 证书临近到期
- **THEN** 平台通过 K8s 原生机制签发新证书并更新信任包
- **AND** 轮转事件进入身份审计
```

### 3.7 扩展 `service-blueprint/spec.md`（IDP 产品语义）

```markdown
### Requirement: [BLUE-006] 黄金路径模板与自服务供给
HNB SHALL 提供按 Web 服务 / 批处理 / AI 推理分类的黄金路径模板，模板内含网络、存储、安全和可观测的默认最佳实践；租户 SHALL 能通过自服务流程（CLI 或 Portal）基于模板申请环境。平台价值 SHALL 以 DORA 指标度量，SHALL NOT 将外部 IDP 门户作为服务目录的事实源。

**Traceability:** v2.1 §8.9, BLUE-001, UX-001

#### Scenario: 模板化供给
- **GIVEN** 一个已发布的 Web 服务黄金路径模板
- **WHEN** 租户通过 Portal 提交申请
- **THEN** 平台生成符合模板默认值的 CompositionRelease
- **AND** 经 Operation 执行后交付环境

#### Scenario: 不引入外部事实源
- **GIVEN** 外部 IDP 门户展示的服务目录
- **WHEN** 查询某服务的真实版本与状态
- **THEN** 数据来源为平台 Read Model 而非外部门户缓存
```

### 3.8 新领域 `workload-scheduling/spec.md`（可配置算力调度与训练/推理复用）

> **来源说明**：本节不来自 v2.1，是 V3.9.0 针对 AI 并行训练/推理场景补齐的增量。Volcano 在此只作为 `SchedulingProvider` 的一种实现，不作为平台事实源。

#### 3.8.0 设计前提：训练与推理不是静态分类，而是可配置的调度意图

把工作负载硬编码为"训练"或"推理"是当前最容易被做错的点：同一份模型资产在生命周期中会从训练转为推理，同一批 GPU 节点在不同时段可服务不同负载。因此本领域**不定义 workload type 枚举**，而定义 **SchedulingIntent（调度意图）**——一组可覆盖的能力声明，由平台解析为目标集群上的具体调度配置。

**意图的能力维度（capability matrix）**

| 维度 | 取值 | `training-batch` 预置 | `inference-online` 预置 | `shared-hybrid` 预置 |
|---|---|---|---|---|
| `gang` | off / on(minMember) | on | off | on（仅训练时段） |
| `queueClass` | batch / online / shared | batch | online | shared |
| `preemption` | preemptible / non-preemptible / preemptor | preemptible | non-preemptible | preemptible |
| `priority` | low / normal / high | low | high | 按时段切换 |
| `packing` | binpack / spread | binpack | spread | binpack |
| `topology` | none / numa / gpuAffinity | gpuAffinity | none | gpuAffinity |
| `elasticity` | fixed / hpa / scaleToZero / yield | fixed | hpa | yield |

**关键性质**：预置只是默认值，任一维度可显式覆盖；`shared-hybrid` 是资源复用的落点，不是第三种业务类型。

#### 3.8.1 三种转换语义（资源节约与复用的具体机制）

| 转换 | 触发 | 资源效果 | 关键前置 |
|---|---|---|---|
| **阶段转换** phaseTransition | 训练作业到达终态、checkpoint 就绪 | 同一资源池直接部署推理，避免二次采购与数据搬迁 | checkpoint 完整性校验通过 |
| **分时复用** timeWindowSharing | 时间窗策略命中（如日间推理 / 夜间训练） | 同一批 GPU 节点在时段间切换归属，提升日利用率 | 时间窗租约（lease）无冲突 |
| **弹性让渡** elasticYield | 推理负载低于阈值 | 推理缩至 `minReplicas`，让出资源给可抢占训练队列；高峰前预热回扩 | 不得低于最小副本与 HA 护栏 |

**约束一：DRA 资源不参与抢占。** Kubernetes 调度器**不为 DRA 资源提供抢占**（官方明确限制）。因此 `elasticYield` 与 `preemption` 维度在启用 DRA 的设备上 **SHALL NOT 依赖 DRA 完成资源回收**，必须由调度层（Volcano / Kueue / KAI 的 preemption 机制）承担，或在 DRA 路径下退化为"排队等待 + 显式释放"。实施时若误以为 DRA 能抢占，会出现"训练队列永远等不到资源"的僵局——本约束写入规格，不允许靠实现时猜测。

**约束二：调度器选型以"不替换 kube-scheduler"为优先。** 在满足需求的前提下 SHALL 优先选择不替换默认调度器的方案（如 **Kueue** 的队列 + Gang Admission），仅当确需完整 gang 调度与抢占栈时才引入替换型调度器（Volcano / KAI）。**同一集群 SHALL NOT 同时启用多个替换型调度器**——双调度器共存需要逐 Pod 显式 `schedulerName`，漏标即被默认调度器接管，故障难定位（见 SCHED-008）。

#### 3.8.2 四层配置解析（灵活性的来源）

解析优先级由低到高，后者覆盖前者，最终结果版本化保存：

1. **平台默认**：intent 预置模板（`training-batch` / `inference-online` / `shared-hybrid`）
2. **环境级**：Environment 覆盖（如 dev 环境默认 `elasticity=scaleToZero`）
3. **模板级**：ServiceBlueprint 声明 intent 引用并覆盖个别维度
4. **运行期**：经 Operation 切换 intent，产生新版本，旧版本保留可回滚

**收敛约束**：解析结果必须与目标 `CapabilitySnapshot`（`RT-003`）求交集。目标不支持的能力项 **SHALL 明确拒绝**（原因码 `SCHED_CAPABILITY_UNSUPPORTED`），**SHALL NOT 静默降级**——静默降级会让"gang 未生效"变成训练作业死锁的隐性原因。

```markdown
# workload-scheduling

## Purpose
定义可选算力调度能力：调度器可插拔、调度意图可配置并可运行期转换、队列与配额映射、成组调度、与默认调度器共存，以及调度可观测与诊断。

## Requirements

### Requirement: [SCHED-001] 调度能力可插拔与协商
HNB SHALL 通过 `SchedulingProvider` 契约暴露 gang、queue、fairshare、binpack、topology 能力，具体实现（Volcano / YuniKorn / Kueue）SHALL 可替换；平台 SHALL NOT 硬编码任一产品 API 或其 CRD 结构。

**Traceability:** PROV-001, RT-003

#### Scenario: 替换调度器实现
- **GIVEN** 一个声明了 `gang` 能力的调度意图
- **WHEN** 目标集群的 SchedulingProvider 从 Volcano 换成 YuniKorn
- **THEN** 意图声明与上层模板不变
- **AND** 仅 Provider 实现与目标配置变化

#### Scenario: 实现不支持的能力被拒绝
- **GIVEN** 某 Provider 未声明 `topology` 能力
- **WHEN** 提交要求 `topology=gpuAffinity` 的意图
- **THEN** 平台拒绝并返回 `SCHED_CAPABILITY_UNSUPPORTED`
- **AND** 不进行静默降级

### Requirement: [SCHED-002] 调度器生命周期经 Operation
调度组件的安装、升级、卸载与配置变更 SHALL 通过持久化 Operation 执行；调度决策本身 SHALL NOT 进入 Operation 状态机。

**Traceability:** KERNEL-002, OP-003

#### Scenario: 安装调度器
- **GIVEN** 一个已通过兼容性预检的 RuntimeTarget
- **WHEN** 操作者启用 `workload-scheduling` 能力包
- **THEN** 平台生成 Operation 并按阶段安装组件与 CRD
- **AND** 全过程记录阶段与原因码

#### Scenario: 调度决策不入状态机
- **GIVEN** 一个运行中的训练作业
- **WHEN** 调度器对 PodGroup 做出放置决策
- **THEN** 该决策不产生也不修改 Operation 记录

### Requirement: [SCHED-003] 队列与租户配额映射
平台租户/项目配额 SHALL 映射为调度队列，队列 `capability` SHALL NOT 超过该租户 ResourceQuota 总和；租户 SHALL NOT 直接修改队列 CR，所有变更 SHALL 经 Operation。

**Traceability:** TENANT-003, TENANT-007

> **现状核对与缺口提示（2026-12-11 代码实测）**：**配额能力已实现**——`pkg/core/target.go` 的 `core.Quota{CPU, Memory, Storage, VGPU, VRAM, GPU}` 与 `cmd/apiserver/internal/application/tenant/service.go` 的租户→工作空间→命名空间三级校验链（含 `NamespaceQuotaFitsAllocation`、`UpsertTenantClusterAllocation`）均已落地。**真正的缺口在规格侧**：`identity-tenancy` 现有 spec 只有 TENANT-005~008（上下文传播、跨租户访问、RBAC、凭据管理），已实现的配额语义没有对应 Requirement，V3.8.6 基线中也无独立配额条款。因此本 change 的配额工作是**把既有实现沉淀为 spec 并作为队列映射的上游**，不是从零建设；同时不得以队列映射替代配额治理。

#### Scenario: 队列额度不超过租户配额
- **GIVEN** 租户 A 的 ResourceQuota 为 64 GPU
- **WHEN** 为其创建队列并声明 `capability=96 GPU`
- **THEN** 平台拒绝并返回 `SCHED_QUEUE_EXCEEDS_QUOTA`

#### Scenario: 租户越权修改队列被拒绝
- **GIVEN** 一个租户身份
- **WHEN** 直接提交队列 CR 变更
- **THEN** 平台拒绝，且不产生调度侧变更
- **AND** 提示走 Operation 通道

### Requirement: [SCHED-004] 调度意图可配置与分层覆盖
平台 SHALL 以调度意图（SchedulingIntent）表达工作负载的调度需求，SHALL NOT 将"训练/推理"固化为工作负载类型枚举；意图 SHALL 支持平台默认、环境级、模板级、运行期四层解析，后者覆盖前者，且解析结果 SHALL 版本化保存。

**Traceability:** RT-003, RT-004, BLUE-001

#### Scenario: 环境级覆盖平台默认
- **GIVEN** 平台默认为 `inference-online`，`elasticity=hpa`
- **WHEN** dev 环境声明覆盖 `elasticity=scaleToZero`
- **THEN** 该环境内工作负载解析出 `scaleToZero`
- **AND** 其他环境仍为 `hpa`

#### Scenario: 模板声明意图引用
- **GIVEN** 一个 AI 推理黄金路径模板
- **WHEN** 租户基于模板申请环境
- **THEN** 生成的 CompositionRelease 携带 intent 引用与覆盖项
- **AND** 意图解析结果随发布一并版本化

### Requirement: [SCHED-005] 训练与推理的转换与资源复用
平台 SHALL 支持阶段转换、分时复用、弹性让渡三类转换，使同一资源池可在训练与推理之间按配置复用；每次转换 SHALL 经 Operation 执行并产生新的 intent 版本。

**Traceability:** SCHED-004, OP-002, PSCALE-002

#### Scenario: 训练完成后同池转推理
- **GIVEN** 一个训练作业到达成功终态且 checkpoint 校验通过
- **WHEN** 触发阶段转换
- **THEN** 平台按 `inference-online` 意图在同一目标部署推理服务
- **AND** 产生新的 intent 版本且保留旧版本

#### Scenario: 分时复用按时间窗切换归属
- **GIVEN** 一个 `shared-hybrid` 资源池，时间窗为日间推理、夜间训练
- **WHEN** 时间窗切换到训练时段
- **THEN** 推理负载按让渡策略缩至 `minReplicas`
- **AND** 训练队列获得释放出的资源
- **AND** 时间窗租约无冲突才执行

#### Scenario: 弹性让渡守住最小副本
- **GIVEN** 一个 `yield` 弹性策略的推理服务，`minReplicas=2`
- **WHEN** 让渡策略试图缩到 1
- **THEN** 平台拒绝并返回 `SCHED_YIELD_BELOW_MIN`
- **AND** 保持 2 副本

### Requirement: [SCHED-006] 转换护栏与可回滚
转换 SHALL 受护栏约束：存在运行中 PodGroup 时 SHALL NOT 切换 gang 语义；checkpoint 未就绪时 SHALL NOT 执行训练转推理；转换失败 SHALL 可回滚至上一 intent 版本。

**Traceability:** KERNEL-002, PSCALE-003, OP-005

#### Scenario: 有运行中 PodGroup 时拒绝切换 gang
- **GIVEN** 一个 gang 语义下正在运行的 PodGroup
- **WHEN** 请求关闭 gang 或修改 minMember
- **THEN** 平台拒绝并返回 `SCHED_GANG_TRANSITION_IN_FLIGHT`
- **AND** 要求先 drain 到安全点

#### Scenario: checkpoint 未就绪拒绝转换
- **GIVEN** 训练作业已退出但 checkpoint 未通过完整性校验
- **WHEN** 触发阶段转换
- **THEN** 平台拒绝并返回 `SCHED_CHECKPOINT_NOT_READY`

#### Scenario: 转换失败回滚
- **GIVEN** 一次已部分执行的 intent 切换
- **WHEN** 后续阶段失败
- **THEN** 平台回滚到上一 intent 版本并记录原因码

### Requirement: [SCHED-007] 调度可观测与诊断
平台 SHALL 提供调度延迟、gang 成功率、队列利用率与 pending 原因码；调度失败 SHALL 产生可追溯事件，并可在 Read Model 中按租户与目标查询。

**Traceability:** OBS-001, OBS-002

#### Scenario: pending 原因可追溯
- **GIVEN** 一个长期 pending 的 gang 作业
- **WHEN** 操作者在 Portal 查询该作业
- **THEN** 展示原因码（如 `GANG_UNSATISFIABLE`）与缺口资源明细
- **AND** 数据来源为 Read Model 投影

### Requirement: [SCHED-008] 与默认调度器共存防冲突
启用可选调度器的工作负载 SHALL 显式声明 `schedulerName`；平台渲染工作负载时 SHALL 注入该字段，并 SHALL 校验目标确实启用了对应调度器，未启用 SHALL 拒绝。

**Traceability:** KERNEL-004, RT-004

#### Scenario: 目标未启用调度器时拒绝
- **GIVEN** 一个声明 `schedulerName=volcano` 的工作负载
- **WHEN** 目标集群未启用 Volcano
- **THEN** 平台拒绝并返回 `SCHED_SCHEDULER_NOT_ENABLED`

#### Scenario: 双调度器不重复处理
- **GIVEN** 集群同时运行默认调度器与 Volcano
- **WHEN** 工作负载被提交
- **THEN** 仅其声明的调度器处理该 Pod
- **AND** 不出现重复绑定

### Requirement: [SCHED-009] 按需启停与故障隔离
调度能力包 SHALL 默认关闭、按目标启用、SHALL NOT 部署到管理集群；停用 SHALL 仅影响新调度、SHALL NOT 影响已运行工作负载；关闭该能力包后 T0/T1 验收项 SHALL 仍全部通过。

**Traceability:** KERNEL-001, AI-001

#### Scenario: 停用不影响已运行作业
- **GIVEN** 一个已启用调度器且有运行中作业的目标
- **WHEN** 停用该能力包
- **THEN** 已运行 Pod 不被驱逐
- **AND** 新提交的作业按无调度器路径处理或被拒绝并给出原因码

#### Scenario: 能力包关闭后基线仍通过
- **GIVEN** 未启用 `workload-scheduling` 的部署
- **WHEN** 运行 T0/T1 验收
- **THEN** 全部通过，无额外依赖
```

### 3.9 新领域 `accelerator-sharing/spec.md`（算力切分、一卡多租与算力看板）

> **来源说明**：本节不来自 v2.1，是 V3.9.0 针对科研算力场景补齐的增量，覆盖 HAMi 集成、算力资源看板、一卡多租与国产 NPU/GPU 切分四项诉求。

#### 3.9.0 设计前提：三个必须分开的概念

「GPU 算力管理」常被当成一件事，实际是三层，混在一起必然做错：

| 层 | 职责 | hnb 现状（2026-12-11 实测） |
|---|---|---|
| **设备暴露** | 让 K8s 看见加速器（device plugin / DRA） | 空白，无 GPU Operator 集成 |
| **切分与共享** | 把一张卡切成多份，或让多 Pod 共享 | 空白，`VGPU`/`VRAM` 仅作配额求和 |
| **租用与治理** | 谁在什么期限内用多少、如何回收 | 仅配额记账（三级校验），无租约与回收 |

**第二个前提：异构设备的资源名不统一，必须可配置。** NVIDIA 用 `nvidia.com/gpumem`，昇腾用 `huawei.com/Ascend910B3-memory`，寒武纪用 `cambricon.com/mlu370.smlu.vmemory`，海光用 `hygon.com/dcumem`。**任何硬编码资源名的实现都会在第二种芯片上失效**，因此资源名映射必须是配置项（见 ACCEL-001）。

#### 3.9.1 HAMi 设备支持矩阵（v2.10/v2.11，官方文档 2026-11-06 核验）

| 厂商 | 代表型号 | 资源名（计数/显存/算力） | 切分模式 | **多卡切分** |
|---|---|---|---|---|
| NVIDIA | 全系 | `nvidia.com/gpu` / `gpumem` / `gpucores` | HAMi-core、MIG 动态 | 支持 |
| 昇腾 | 910B / 910C / 310P | `huawei.com/Ascend910B3` / `-memory` / `-core` | template、hami-core、ENPU | hami-core 支持 |
| 寒武纪 | MLU370 / 590 | `cambricon.com/vmlu` / `mlu370.smlu.vmemory` / `.vcore` | 动态 SMLU | **不支持** |
| 海光 | DCU | `hygon.com/dcunum` / `dcumem` / `dcucores` | 动态 vDCU | **不支持** |
| 壁仞 | Biren166M | `birentech.com/gpu` | 整卡 / SVI 固定 2/4 分区 | 预切分 SVI |
| 沐曦 | MXC500 | `metax-tech.com/gpu` | sGPU | 有条件支持 |
| 摩尔线程 | MTT S4000 | `mthreads.com/vgpu` / `sgpu-memory` | sGPU | **不支持** |
| 昆仑芯 | P800-OAM | `kunlunxin.com/vxpu` / `vxpu-memory` | VXPU | 支持 |

> **必须正视的约束**：上表最后一列不是实现细节，而是**产品承诺边界**。寒武纪、海光、摩尔线程当前不支持多卡切分，平台**不得对这类设备承诺「一卡多租 + 多卡组」的组合能力**，必须在租用申请时明确拒绝（ACCEL-004），而不是静默退化为整卡。

#### 3.9.2 算力看板的三个口径（最容易做错的地方）

一张 8 卡节点配 `deviceSplitCount: 10` 会上报 **80 个逻辑槽位**，但物理只有 8 张卡。如果看板只报「分配率 60%」，管理者会误判。必须同时提供三个口径：

| 口径 | 定义 | 数据源 | 用途 |
|---|---|---|---|
| **物理占用率** | 被任何 Pod 引用的物理卡数 / 总卡数 | device plugin 设备清单 | 判断还能不能放下整卡作业 |
| **切片分配率** | 已分配的显存/算力配额 / 可分配总量 | HAMi 上报的 `gpumem`/`gpucores` | 判断切片是否卖完 |
| **真实使用率** | 实际显存占用与 SM 利用率 | DCGM / NVML | 识别「申请了不用」的浪费 |

三者差距本身就是最有价值的信号：切片分配率 90% 而真实使用率 20%，说明配额被囤积，应收紧或回收（ACCEL-006）。

```markdown
# accelerator-sharing

## Purpose
定义异构加速器（GPU/NPU/DCU 等）的能力发现、切分与共享、整卡/切片/多卡组三种租用模式、租约回收，以及算力资源看板的三口径度量。

## Requirements

### Requirement: [ACCEL-001] 加速器能力发现与资源名可配置映射
平台 SHALL 通过 `AcceleratorProvider` 声明每类加速器的型号、切分模式、资源名（计数/显存/算力）与是否支持多卡切分；资源名 SHALL 来自可配置映射，SHALL NOT 硬编码任一厂商的资源名。

> **单位契约（必须先定义，否则对接任何切分实现都会错）**：`core.Quota` 现为 `int64`，但 `VRAM` / `VGPU` 的计量单位在现有 spec 中**从未定义**。本领域落地时 SHALL 显式约定：**`VRAM` 为 MiB 整数**（对齐 HAMi `nvidia.com/gpumem`）、**`VGPU` 为算力百分比整数 1–100**（对齐 `nvidia.com/gpucores`）、**`GPU` 为整卡数**；对外展示可换算为 GiB / 百分比，但**内部记账与配额校验统一用 MiB 与整数百分比**。该约定 SHALL 同步写入 `identity-tenancy` 的配额条款，禁止同一字段在不同场景混用不同单位。

**Traceability:** RT-003, PROV-001

#### Scenario: 新增国产芯片无需改代码
- **GIVEN** 一个已注册 NVIDIA 映射的平台
- **WHEN** 管理员通过配置新增昇腾 910B 的资源名映射
- **THEN** 平台可识别并调度 `huawei.com/Ascend910B3` 系列资源
- **AND** 无需发布新版本二进制

#### Scenario: 未知资源名被拒绝
- **GIVEN** 一个未在映射表中登记的加速器资源名
- **WHEN** 提交引用该资源的工作负载
- **THEN** 平台拒绝并返回 `ACCEL_RESOURCE_UNKNOWN`

### Requirement: [ACCEL-002] 整卡、切片与多卡组三种租用模式
平台 SHALL 支持三种租用模式：整卡独占、切片共享（一卡多租）、多卡组（N 卡成组并具备成组调度语义）；租用申请 SHALL 显式声明模式与数量。

**Traceability:** SCHED-004, TENANT-003

#### Scenario: 一卡多租
- **GIVEN** 一张 80 GiB 显存的 GPU，已登记支持切片
- **WHEN** 两个科研团队各申请 20 GiB 显存与 30% 算力
- **THEN** 平台在同一张物理卡上分配两个切片
- **AND** 各自仅可见并使用所分配额度

#### Scenario: 多卡组成组申请
- **GIVEN** 一个需要 4 卡协同的训练作业
- **WHEN** 申请多卡组模式
- **THEN** 平台按成组语义保证 4 卡全部可用才启动
- **AND** 缺卡时整组挂起而非部分启动

### Requirement: [ACCEL-003] 切分实现可插拔
切分与共享 SHALL 由可替换的实现承担（HAMi 为参考实现），平台 SHALL 通过 Provider 契约访问，SHALL NOT 依赖特定实现内部组件或注解格式；停用切分实现后整卡路径 SHALL 仍可用。

**Traceability:** SCHED-001, PROV-001

#### Scenario: HAMi 作为默认实现
- **GIVEN** 一个启用 HAMi 的 GPU 节点
- **WHEN** 提交切片租用申请
- **THEN** 平台生成对应资源请求并经 HAMi 调度与隔离
- **AND** 平台不直接写 HAMi 内部 CR

#### Scenario: 停用切分后整卡仍可用
- **GIVEN** 已停用切分实现的集群
- **WHEN** 提交整卡独占申请
- **THEN** 申请正常完成，仅切片申请被拒绝

### Requirement: [ACCEL-004] 异构切分能力差异声明与拒绝
平台 SHALL 在能力快照中声明每类设备是否支持切片、是否支持多卡切分；对不支持的能力组合 SHALL 明确拒绝并给出原因码，SHALL NOT 静默降级为整卡或降配。

**Traceability:** RT-004, ACCEL-001

#### Scenario: 不支持多卡切分的芯片被拒绝
- **GIVEN** 一类声明「不支持多卡切分」的加速器
- **WHEN** 申请「4 卡组 + 每卡切片」的组合
- **THEN** 平台拒绝并返回 `ACCEL_MULTI_CARD_SLICE_UNSUPPORTED`
- **AND** 提示可行的替代模式（整卡多卡组）

#### Scenario: 隔离强度差异可见
- **GIVEN** 同一集群存在 MIG（硬件隔离）与 HAMi-core（软件隔离）两类节点
- **WHEN** 申请方查询可选切分方式
- **THEN** 平台展示各自隔离强度与适用场景
- **AND** 不将两者表述为等价

### Requirement: [ACCEL-005] 算力资源看板三口径度量
平台 SHALL 提供物理占用率、切片分配率、真实使用率三个口径的算力视图，并支持按租户、工作空间、设备型号、切分模式下钻；数据 SHALL 来源于 Read Model 投影，SHALL NOT 由 Portal 直接查询集群。

**Traceability:** OBS-001, OBS-002

#### Scenario: 识别囤积配额
- **GIVEN** 某工作空间切片分配率 90%、真实使用率 20%
- **WHEN** 管理者查看看板
- **THEN** 看板同时展示两个口径并标注差异
- **AND** 提供该工作空间的切片明细与闲置时长

#### Scenario: 物理与逻辑数量不混淆
- **GIVEN** 8 张物理卡按 10 倍切分上报 80 个槽位
- **WHEN** 查看看板总览
- **THEN** 物理卡数与逻辑槽位数分别展示
- **AND** 不以槽位数替代物理卡数

### Requirement: [ACCEL-006] 租约、超时与回收
切片与整卡租用 SHALL 具备租约（期限、可续期、可释放）；租约到期或长期闲置 SHALL 可被回收，回收 SHALL 经 Operation 执行并保留审计；回收 SHALL NOT 影响租约有效期内的负载。

**Traceability:** PSCALE-003, OP-002

#### Scenario: 闲置切片被回收
- **GIVEN** 一个租约有效但连续闲置超过阈值的切片
- **WHEN** 平台执行回收策略
- **THEN** 先发出预警并在宽限期后释放
- **AND** 全过程记录审计

#### Scenario: 有效期内不被抢占
- **GIVEN** 一个在租约有效期内的切片
- **WHEN** 其他团队申请同卡资源
- **THEN** 平台不抢占该切片，申请方排队或改选其他卡
```

### 3.10 扩展 `workload-storage-control-plane/spec.md`（宏杉存储接入与科研团队动态配额）

> **现状核对（2026-12-11 代码实测）**：存储领域**已有完整模型，不应新建**——`workload-storage-control-plane` 的 STO-001~006 已定义驱动包/安装/后端/服务/StorageClass Binding 的分离模型、真实容量、受治理写操作与制品边界；`cmd/apiserver/internal/application/deliveryplan/planner.go` 已在计划阶段校验 `StorageClasses` 与 `CSIDrivers` 能力快照（缺失返回 `CAPABILITY_MISSING`），`Composition` 已含 `StorageClassName` 与 `StorageBytes`，并有 `QUOTA_EXCEEDED`。本节只补「后端可配置接入」与「阵列侧配额联动」两块。

#### 3.10.1 宏杉接口能力（官方资料核验）

| 能力 | 事实 | 对设计的含义 |
|---|---|---|
| **块接入** | 官方 MacroSAN CSI Driver，支持 K8s 1.18+ / CSI 1.3+，通过 **REST API** 管理阵列，iSCSI/FC 协议 | 可直接走 CSI + StorageClass 动态供给 |
| **文件接入** | 万象 MC27000 支持 NFS/SMB/HDFS/S3/iSCSI；Alpha700 内置 **MS-Lustre** | 文件类需独立接入模式，不能只靠 CSI |
| **对象接入** | S3 / OpenStack Swift / REST API | 不走 CSI，应用直连或网关 |
| **配额与 QoS** | 阵列原生支持**软/硬配额**、QoS、多租户、动态扩容 | **目录/文件系统配额必须走阵列 REST API** |
| **数据服务** | 快照、克隆、复制、双活、EC、自动分层 | 可作为可选能力暴露，不进 T1 默认范围 |

> **必须写清的边界**：CSI 只负责卷的生命周期（创建/扩容/删除/挂载），**不负责目录级配额**。当科研团队共享同一个文件系统时，容量约束只能通过阵列 REST API 设置配额或使用 NFS quota 实现。把「CSI 已接入」当成「配额已解决」是这类项目最常见的误判。

```markdown
### Requirement: [STO-007] 通用存储后端接入与可配置映射
平台 SHALL 支持块（CSI）、文件（NFS/SMB/Lustre）、对象（S3）三类后端接入模式，每类后端的连接参数、StorageClass 模板（存储池、协议、QoS、冗余策略）与容量档位 SHALL 可配置，SHALL NOT 硬编码厂商或阵列型号。

**Traceability:** STO-001, RT-003

#### Scenario: 以配置接入新阵列
- **GIVEN** 一个已部署 MacroSAN CSI Driver 的目标集群
- **WHEN** 管理员以配置登记该阵列的存储池与 StorageClass 模板
- **THEN** 平台可基于模板动态供给 PVC
- **AND** 无需发布新版本

#### Scenario: 后端能力缺失时拒绝
- **GIVEN** 目标能力快照中无对应 CSI 驱动
- **WHEN** 提交需要块存储的工作负载
- **THEN** 计划阶段拒绝并返回 `CAPABILITY_MISSING`
- **AND** 不创建半成品 PVC

### Requirement: [STO-008] 阵列侧配额与 QoS 联动
对共享文件系统类存储，平台 SHALL 通过后端配额接口设置目录或卷配额，并 SHALL 区分「CSI 卷配额」与「阵列侧配额」两种语义；配额接口不可用时 SHALL 明确标注为「仅记账」，SHALL NOT 声称已强制隔离。

**Traceability:** STO-003, STO-004

#### Scenario: 共享文件系统设置目录配额
- **GIVEN** 一个科研团队共享的 NFS/Lustre 文件系统
- **WHEN** 为其分配 10 TiB 配额
- **THEN** 平台调用阵列配额接口设置该目录配额
- **AND** 超限写入按阵列策略被拒绝或告警

#### Scenario: 配额接口不可用时诚实降级
- **GIVEN** 阵列未开放配额接口
- **WHEN** 申请存储配额
- **THEN** 平台标注为「仅记账，无强制隔离」
- **AND** 看板与审计中如实反映该状态

### Requirement: [STO-009] 工作空间存储配额动态供给
平台 SHALL 支持按工作空间（科研团队）动态调整存储配额，变更 SHALL 经 Operation 执行、受租户配额上限约束、并可回滚；缩容 SHALL 校验实际用量，SHALL NOT 导致数据不可访问。

**Traceability:** STO-002, OP-002

#### Scenario: 科研团队扩容
- **GIVEN** 一个工作空间当前配额 5 TiB，租户上限 50 TiB
- **WHEN** 申请提升到 12 TiB
- **THEN** 平台校验后经 Operation 调整并记录审计

#### Scenario: 缩容低于实际用量被拒绝
- **GIVEN** 工作空间实际占用 8 TiB
- **WHEN** 申请将配额降到 6 TiB
- **THEN** 平台拒绝并返回 `STORAGE_QUOTA_BELOW_USAGE`
- **AND** 不影响现有数据访问
```

---

## 4. 新增 change backlog 与依赖

| Change ID | 分级 | 影响领域 | 依赖 | 建议优先级 |
|---|---|---|---|---|
| `absorb-cost-optimization` | T2 | `cost-optimization`（新） | 无（复用 Read Model / Operation） | 高（V1 后） |
| `absorb-audit-evidence-automation` | T2 | `security-supply-chain` | `close-production-lifecycle-gaps`（证据分级规则）；复用 `provider-conformance`（已归档）的 ConformanceEvidence 结构 | **最高**（与 V1 门禁互补） |
| `absorb-platform-canary-upgrade` | T2 | `profile-upgrade` | `unified-profile-upgrade-and-scaling`（已归档） | 中 |
| `absorb-inplace-resize` | T3 | `profile-scaling` | 目标 K8s ≥1.27 + Conformance | 低 |
| `absorb-device-level-gpu` | T3 | `ai-extension` | DRA（1.35 GA，底座 1.36.x 已满足）与设备污点 Conformance；ConsumableCapacity 等 Alpha 子特性开关 | 低 |
| `absorb-secure-tenant-baseline` | T1/T2 | `identity-tenancy` | `production-platform-hardening` 准入策略 | 中 |
| `absorb-idp-golden-path` | T2 | `service-blueprint`、`portal-experience` | `deliver-lightweight-platform-product-loop` S3 | 中 |
| `absorb-workload-scheduling` | T3 | `workload-scheduling`（新） | `production-platform-hardening`（RT 能力快照）；目标集群 GPU device plugin 与调度器 Conformance | 中（AI 场景驱动） |
| `absorb-scheduling-intent-conversion` | T3 | `workload-scheduling`、`service-blueprint` | `absorb-workload-scheduling`、`absorb-idp-golden-path` | 低（须前一 change 归档） |
| `absorb-accelerator-sharing-hami` | T3 | `accelerator-sharing`（新） | `absorb-workload-scheduling`；HAMi 与目标设备 Conformance（MIG/昇腾/寒武纪等） | 中（科研算力驱动） |
| `absorb-capacity-dashboard` | T2 | `accelerator-sharing`、`portal-experience` | `absorb-accelerator-sharing-hami`（提供设备与切片数据源） | 中 |
| `absorb-macrosan-storage` | T2 | `workload-storage-control-plane` | MacroSAN CSI Driver 部署；阵列 REST API 与配额接口可用性 | **高**（科研团队存储落地前置） |

> 每个 change 必须声明 T0/T1/T2/T3、影响平面、依赖 change、迁移影响和回滚策略（V3.8.6 §2 rules.proposal），并在归档前运行 `openspec validate --all --strict` 与 verify。

---

## 5. 治理约束

1. **不吸收清单冻结**（§0.3）：任何 change 若引入 CAPI 单一入口、Kamaji HCP、k0s 底座或 KubeVirt 第四模式，必须先通过架构决议变更，不得按普通 change 推进。
2. **能力包可关闭性**：每项新增能力归档前必须证明关闭该能力包后 T0/T1 验收项仍全部通过。
3. **Alpha 特性开关化**：涉及 K8s Alpha 特性（InPlace resize 抢占、DRA Consumable Capacity）的能力默认关闭，启用前做兼容性检查，不进正式通道。
4. **证据分级不降级**：新增能力产生的证据必须遵守 lab / functional / production 分级；functional 证据不得用于生产授权（对齐 `PLC-001` 与 `CurrentEvidence`）。
5. **台账同步**：代码落地后必须同步勾选 tasks 并附证据，避免再次出现"代码已实现、tasks 为 0"的进度误判。
6. **反向核对（防重复建设）**：每个 change 立项前必须对代码做一次现状核对（关键符号检索 + 读实现），在 proposal 中明确标注该项属于 **已实现** / **仅有壳（有命名无语义）** / **空白** 三态之一。已实现的只补规格与证据，不重复建设；仅有壳的必须写清缺失语义。本版 §3.2/§3.3/§3.5/§3.8 的"现状核对"即为该条款的首批实践。

---

## 6. 验收与退出判据

V3.9.0 不新增阶段，只在本版能力包归档时追加以下判据：

| 能力 | 退出判据 |
|---|---|
| 环境休眠 | dev/test 环境空闲归零、数据保留、唤醒恢复在非生产环境演练通过 |
| FinOps | 成本视图可追溯到 Provider 且租户隔离，预算降级路径有审计证据 |
| 平台金丝雀升级 | canary 健康度不达标时自动暂停且有真实演练报告 |
| 审计证据自动化 | 证据包绑定 release lock digest 且 functional 证据被门禁拒绝 |
| 原地资源自治 | 支持/不支持两路径均有测试，不支持时安全回退 |
| 设备级 GPU | 单设备下线不波及其他设备，AI 关闭后无残留 |
| 创建即安全 | 新租户命名空间自动注入基线，高安全租户强制独立集群 |
| IDP 黄金路径 | 模板化供给经 Operation 执行，事实源为 Read Model |
| 可配置算力调度 | 意图四层解析可覆盖且版本化；能力不支持时明确拒绝（非静默降级）；gang 与非 gang 双路径均有测试 |
| 训练/推理转换复用 | 三类转换各有演练：阶段转换有 checkpoint 门、分时复用无租约冲突、弹性让渡守住最小副本；转换失败可回滚 |
| 调度按需启停 | 停用不影响已运行工作负载；关闭能力包后 T0/T1 验收全部通过 |
| 算力切分与租用 | 至少 NVIDIA + 一类国产芯片完成切分验证；不支持多卡切分的芯片被正确拒绝（非静默降级）；停用切分后整卡路径仍可用 |
| 算力资源看板 | 物理/切片/真实三口径同时可见且不混淆；能识别"高分配低使用"的囤积场景 |
| 宏杉存储接入 | CSI 动态供给与阵列侧配额两条路径均有验证；配额接口不可用时标注"仅记账"而非声称隔离；缩容低于用量被拒绝 |

所有新增能力包的归档，仍以 V3.8.5 §21.6 各阶段退出判据和 V3.8.6 DoD 为准，本表不替代、不放宽既有门禁。

---

## 7. 与 v2.1 的能力映射总表

| v2.1 能力 | V3.9.0 处理 | 目标领域 | 分级 |
|---|---|---|---|
| 8.1 AI 算力治理 | 部分吸收（设备级治理，Alpha 开关化） | `ai-extension` | T3 |
| 8.2 无重启资源自治 | 吸收（安全回退路径） | `profile-scaling` | T3 |
| 8.3 环境自动休眠 | 吸收 | `cost-optimization` | T2 |
| 8.4 FinOps 预算治理 | 吸收 | `cost-optimization` | T2 |
| 8.5 敌意多租户硬隔离 | 吸收（创建即安全 + 独立集群强制） | `identity-tenancy` | T1/T2 |
| 8.6 平台金丝雀升级 | 吸收 | `profile-upgrade` | T2 |
| 8.7 零信任工作负载身份 | 选择性吸收（免 sidecar，复用现有身份） | `identity-tenancy` | T2 |
| 8.8 审计证据自动化 | 吸收（最高优先级） | `security-supply-chain` | T2 |
| 8.9 IDP 开发者平台 | 选择性吸收（产品语义，不引 Backstage 事实源） | `service-blueprint`、`portal-experience` | T2 |
| 8.10 舰队联邦与边缘 | 已有覆盖，不新增（Karmada/GSLB/edge-pack 已存） | `multi-cluster`、`gslb`、`edge-pack` | — |
| §2–§6 架构与底座 | 不吸收（见 §0.3） | — | — |

> **非 v2.1 来源的增量**：§3.8 `workload-scheduling`（可配置算力调度与训练/推理转换复用）、§3.9 `accelerator-sharing`（算力切分、一卡多租与算力看板）、§3.10 宏杉存储接入，均不来自 v2.1 的十项能力，是本版针对科研算力场景新增的内容，因此不列入上表映射。

---

## 8. 参考文档

- `HNB_Cloud_开放可组装云原生平台项目落地方案_V3_8_5.md`（业务范围与阶段门槛）
- `HNB_Cloud_OpenSpec_实施基线_V3_8_6.md`（工程基线与 DoD）
- `openspec/config.yaml`（现行基线声明）
- `docs/deployment/supported-capability-matrix.md`（真实支持矩阵与证据边界）
- `自研容器平台设计方案_v2.1.md`（能力来源，非架构输入）
- HAMi 官方文档（设备支持矩阵、资源名与切分模式，v2.10/v2.11，2026-11-06 核验）
- MacroSAN 官方资料（CSI Driver、万象 MC27000 多协议、Alpha700 MS-Lustre）
- Kubernetes 发布说明（DRA 自 v1.35 GA；调度器不为 DRA 资源提供抢占）
- Kueue / Volcano / KAI Scheduler 官方文档（调度器能力边界与 `schedulerName` 约定）
