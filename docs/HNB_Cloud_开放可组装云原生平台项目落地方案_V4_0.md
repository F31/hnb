# HNB Cloud 开放可组装云原生平台项目落地方案 V4.0

> **方案版本**：V4.0
> **文档状态**：整合版——在 V3.9.0 基础上补齐智算闭环，完整继承 V3.8.5 业务范围与 V3.8.6 工程基线，自包含可独立阅读
> **编制日期**：2026-12-11
> **直接上游**：`HNB_Cloud_开放可组装云原生平台项目落地方案_V3_9_0.md`（能力增量）、`HNB_Cloud_开放可组装云原生平台项目落地方案_V3_8_5.md`（业务范围）、`HNB_Cloud_OpenSpec_实施基线_V3_8_6.md`（工程基线）
> **参考输入**：`自研容器平台设计方案_v2.1.md`（探索稿，仅作能力来源，不作架构输入）
> **版本定位**：V3.9.0 解决的是"**平台能力补齐**"——调度、切分、存储、成本各有规格；V4.0 解决的是"**这些能力能否串成一条真实可用的智算闭环**"。本版新增作业生命周期、高速互联网络、数据资产三块此前完全空白的能力，把点连成链。
> **核心原则**：吸收能力与机制，不吸收架构入口与事实源；**作业不是 Operation**。

---

## 0. V4.0 修订说明

### 0.1 为什么是 V4.0，而不是 V3.9.1

三条理由，都不是版本号洁癖：

1. **跨越了能力边界**：V3.9.0 的 28 条 Requirement 都是"平台侧能力"（调度、切分、存储、成本、治理）。V4.0 新增的 `JOB`/`FABRIC` 首次进入"**作业运行域**"和"**数据面网络域**"，这是此前 31 个 spec 领域从未触及的层。能力性质变了，补丁号不合适。
2. **补齐了闭环断点**：V3.9.0 的调度与切分是"能证明技术可行"，但缺了作业模型和高速网络，真实课题组跑不完一个 70B 模型。V4.0 补的正是这三处断点，使能力从"演示级"变为"可交付"。
3. **文档形态变了**：V3.9.0 是增量修订版，必须对照 V3.8.5 阅读才能理解全貌。V4.0 把继承内容与新增内容整合为**自包含文档**，可作为独立实施蓝图交付给未参与前序讨论的人。

### 0.2 版本演进链

| 版本 | 编制日期 | 主题 | 在实施中的角色 |
|---|---|---|---|
| V2.0 | — | 早期容器平台设想 | 历史 |
| V3.8.5 | 2026-07-18 | 微内核 + 四平面 + 阶段门槛（4256 行） | **业务范围基线** |
| V3.8.6 | 2026-07-18 | OpenSpec 工程基线（18 领域 + 稳定 ID + DoD） | **工程基线**（`openspec/config.yaml` 声明） |
| V3.9.0 | 2026-12-11 | 吸收 v2.1 能力 + 算力调度/切分/存储/成本（829 行） | 能力增量 |
| **V4.0** | 2026-12-11 | **智算闭环整合（本版）** | **自包含实施蓝图** |
| v2.1（探索稿） | 2026-10-15 | Kamaji + CAPI + ClusterClass 路线 | 储备，不吸收为架构 |

> 注意：`v2.1` 的"2.1"是它自己那套方案的版本号，与 V3.x/V4.x 不是同一条版本链，不能读成"V4.0 之后还有 V2.1"。

### 0.3 本版变更摘要

| 类型 | 内容 | 分级 | 目标领域 |
|---|---|---|---|
| **新增领域** | 训练/推理作业生命周期（模型、框架 Provider、状态投影、容错、可观测） | T2/T3 | 新增 `ai-workload`（`JOB-001~005`） |
| **新增领域** | 高速互联网络与拓扑感知（平面分离、能力上报、拓扑放置、GPU 直通） | T3 | 新增 `high-speed-fabric`（`FABRIC-001~004`） |
| **能力增强** | 数据集资产与血缘、预热缓存、模型产出登记 | T2 | 扩展 `ai-extension`（`AI-007~009`） |
| 继承 | V3.9.0 全部 28 条 Requirement（成本、升级、证据、缩容、GPU 治理、租户基线、IDP、调度、切分、存储） | T1–T3 | 见 §4.4–§4.13 |
| 修正 | §4.12 中"设备暴露空白"的表述（实测应用市场已有 HAMi/GPU Operator 条目） | — | §4.12 |
| 治理 | 新增"作业运行态不入 Operation 状态机"边界条款 | — | §6 |

### 0.4 明确不吸收（架构冲突，冻结）

以下 v2.1 主张与 V3.8.6 §0.1 已冻结的架构基线直接冲突，**本版及后续 change 不得吸收**，除非通过完整的架构决议变更（而非普通 change）：

| v2.1 主张 | 冲突的冻结条款 | 判定 |
|---|---|---|
| CAPI CRD + GitOps(Flux) 单一声明式入口 | `[KERNEL-002]` 所有写操作必须经持久化 Operation；Gateway/Copilot/Controller 不得绕过 | 拒绝 |
| Kamaji HCP 作为管理集群控制面 | 微内核 + Provider/CapabilityPack 模型；T0 内核不硬依赖具体控制面实现 | 拒绝 |
| k0s 作为管理集群发行版 | V3.8.x 已认证 Ubuntu 24.04 / Rocky 10.1 + kubeadm + K8s 1.36.x；换底座推翻 certified 证据 | 拒绝 |
| KubeVirt 作为第四种集群模式 | RuntimeTarget 分类为 KubernetesTarget / ContainerEngineTarget / EdgeRuntimeTarget；新增类型需走架构变更 | 拒绝 |
| "管理集群只编排不承载业务"作为硬约束 | 与轻量档位（Minimal 单节点既管控又承载）冲突 | 拒绝为硬约束，可作 LiteHA+ 部署建议 |

> 说明：本清单是"不吸收为平台架构"，不代表这些技术不可作为外部集成或市场产品存在——例如 CAPI 可作为独立的集群生命周期 owner 通过 Provider 接入，但不得成为 HNB 的写入口事实源。

---

## 1. 继承的架构基线（不变）

V4.0 完整继承 V3.8.6 §0.1 冻结的八条架构基线，任何本版新增能力不得违反：

1. 微内核与 Provider 化；
2. 应用市场、统一制品存储、运行治理、AI Extension Plane 四平面解耦；
3. `CompositionRelease → ExecutionPlan → Operation` 唯一执行链；
4. OCI 优先、内容寻址、发布不可变；
5. Gateway API 是规范而不是具体产品；
6. AI 可选增强且无执行旁路；
7. Edge Pack 不是第五平面，云为权威、边可自治；
8. T0–T3 能力分级与阶段门槛。

**新增能力的统一约束**：本版所有新增能力均为 T2/T3 能力包或 Provider，必须通过 `CapabilityPack` 注册、受 Policy Hook 管控、经 Operation 执行、写入审计与 Read Model。关闭任一新增能力包后，V3.8.6 定义的 T0/T1 验收项必须仍全部通过。

### 1.1 两条边界澄清（本版强化）

八条基线中有两条在智算场景下最容易被踩穿，V4.0 把它们显式化：

**边界一：调度决策不入 Operation 状态机。** 调度器对 PodGroup 的放置决策、pending 原因、抢占动作，都不产生也不修改 Operation 记录（`SCHED-002`）。Operation 只承载"安装调度器""修改队列配置"这类一次性动作。

**边界二：作业运行态不入 Operation 状态机（本版新增）。** 这是上一条的同源延伸，但更危险——因为作业天生"长时、可重启、有进度"，很容易被顺手做成"一个 Operation 跑到底"。V4.0 明确：Operation 承载"作业的创建与取消"，作业的 Queued/Running/Recovering/Succeeded/Failed 由 Read Model 从 Provider 事件投影（`JOB-003`）。

两条边界合起来是一条原则：**Operation 管"一次性动作的原子性与可回滚"，Read Model 管"持续状态的真实性"。混用会让状态机既不可靠也不可读。**

---

## 2. 智算闭环总览（V4.0 核心章节）

### 2.1 五阶段闭环模型

智算不是"有 GPU 能调度"，而是从科研团队提出申请到资源释放、成本归集的一条完整链路：

| 阶段 | 关键动作 | 涉及能力包 |
|---|---|---|
| **① 申请与配额** | 申请算力、审批、配额校验、租用模式选择 | `identity-tenancy`、`accelerator-sharing` |
| **② 数据与网络** | 数据集登记与预热、网络平面附加、拓扑就绪 | `ai-extension`（数据集）、`high-speed-fabric`、`workload-storage-control-plane` |
| **③ 训练执行** | 作业提交、调度、运行、容错续训、进度观测 | `ai-workload`、`workload-scheduling`、`high-speed-fabric` |
| **④ 推理服务** | 模型登记、部署、弹性扩缩、流量治理 | `ai-extension`、`workload-scheduling`（转换）、`gateway` |
| **⑤ 计量与回收** | 三口径看板、成本归集、租约到期回收 | `accelerator-sharing`（看板/租约）、`cost-optimization` |

### 2.2 三个断点：为什么"能调度"不等于"能跑"

V3.9.0 完成后，`SCHED`（调度）、`ACCEL`（切分）、`STO`（存储）、`COST`（成本）都已有规格。但把链路串起来看，有三处是断的：

**断点一：作业无处安放。** `JobSet`/`PyTorchJob`/`Kubeflow`/`Ray`/`MPI` 在方案与代码中全 0 命中；`hnbctl` 是运维工具链（`os/render/bundle/capacity/lock/identity/install/cluster/node`），没有 `job`；Portal 的 `ai` 插件只有 Gateway/Inference/ModelRegistry 三页，没有训练作业页。**算力申请下来了，作业交不进去。**

**断点二：多机训练跑不动。** `RDMA`/`RoCE`/`InfiniBand`/`NCCL`/`NVLink`/`GPUDirect` 在 V3.9.0 全 0；代码里 `rdma` 只有两类真命中——`feature/rdma` 集群特性探测字段（值 `absent`）与 app-market catalog 中"Multus 与 SR-IOV/RDMA/DPDK（NET-ADV-01，**规划中**）"。gang 把 64 张卡凑齐了，跨节点 AllReduce 走 TCP 而非 RDMA，吞吐掉 5–10 倍。**没有它，gang 只是"凑齐"，不是"能跑"。**

**断点三：数据进不来、模型出不去。** `dataset` 在代码 0 命中；`AI-002` 有 `ModelArtifact`（模型）但**没有 Dataset**；`STO` 是"卷"，不是"数据集"。训练数据没有版本与血缘，产出没有登记入口。**跑完了也沉淀不下来。**

### 2.3 闭环能力矩阵（15 项 × 三态）

| 阶段 | 能力项 | 状态 | 依据 |
|---|---|---|---|
| 申请与配额 | 配额三级校验 | **已实现** | `core.Quota{CPU,Memory,Storage,VGPU,VRAM,GPU}` + 租户→工作空间→命名空间校验链 |
| 申请与配额 | 三种租用模式 | 仅规格 | `ACCEL-002` |
| 申请与配额 | 申请审批流 | **空白** | 全库 `审批` 0 命中 |
| 数据与网络 | 数据集资产 | **空白** | 代码 `dataset` 0；`AI-002` 无 Dataset |
| 数据与网络 | 高速互联网络 | **空白** | `RDMA`/`NCCL`/`NVLink` 全 0 |
| 数据与网络 | 镜像预热 | **空白** | 无 P2P 分发或节点预热 |
| 训练执行 | 作业提交面 | **空白** | `hnbctl` 无 `job`；Portal 无训练页 |
| 训练执行 | gang 与队列 | 仅规格 | `SCHED-001~009` |
| 训练执行 | 容错与续训 | **空白** | `checkpoint` 仅在"转推理前置"语境 |
| 推理服务 | 模型登记页 | **已实现** | `web/plugins/ai/src/pages/ModelRegistry.vue` |
| 推理服务 | 推理运行时 | 仅规格 | `AI-002`/`AI-003`（vLLM/Triton 部署形态未定义） |
| 推理服务 | 训练转推理 | 仅规格 | `SCHED-005` |
| 计量与回收 | 三口径看板 | 仅规格 | `ACCEL-005` |
| 计量与回收 | 成本归属 | 仅规格 | `COST-002` |
| 计量与回收 | 租约回收 | 仅规格 | `ACCEL-006` |

> 矩阵说明：**"仅规格"不等于"能交付"**——它意味着规格已定但代码未落地，仍需 change 实施。"已实现"仅两处，说明智算闭环当前处于"规格完备、实现起步"阶段。

### 2.4 能力包依赖拓扑

```text
L0 供给    gpu-operator / HAMi（应用市场已有 catalog，可安装）
              │
L1 网络    high-speed-fabric（FABRIC-001~004）
              │                    ┌── 提供拓扑数据
              ├──────────────────→ │
              ▼                    ▼
L2 调度    workload-scheduling（SCHED-001~009）
              │
L3 数据    ai-extension 数据集（AI-007~009）──→ workload-storage-control-plane（STO）
              │
L4 作业    ai-workload（JOB-001~005）──→ accelerator-sharing（ACCEL-001~006）
              │
L5 产出    推理服务（AI-002/003 + SCHED-005 转换）
              │
L6 治理    cost-optimization（COST-001~003）+ 算力看板（ACCEL-005）
```

**依赖原则**：下层未就绪时上层只能做"规格验证"，不能做"业务验收"。例如 `ai-workload` 可以在没有 fabric 的情况下跑单机作业，但**不能声称支持多机训练**。

---

## 3. 阶段定位与推进策略

### 3.1 当前真实进度（截至 2026-12-11，用于校准排期）

| 阶段 | 状态 | 依据 |
|---|---|---|
| 阶段 0 | 已完成 | 内核可独立启动、Provider 契约冻结、37 个归档 change 大多全绿 |
| MVP | 主体完成 | 市场/平台最小闭环、S3 应用黄金路径在 lab/候选包通过 |
| V1 | **进行中，门槛未过** | `productionAuthorized=false` 全局未放行；LiteHA/HA3N/StandardHA/Enterprise 全 blocked；生产 LiteHA 预检 BLOCKED |
| V1.5 | lab 级 | Karmada/Edge 已 lab 通过，GA 未认证 |
| V2 | 未开始 | — |

活跃 change 完成度：`in-cluster-ha` 18/21、`standardize-hnb-deployment-toolkit` 43/58、`deliver-lightweight-platform-product-loop` 32/70、`close-production-lifecycle-gaps` 7/79、`deliver-production-liteha-closure` 2/49、`production-platform-hardening` 0/80。

> **注意**：`production-platform-hardening` 虽然 tasks 为 0/80，但 PDB（`db41e4d`）、拓扑分散（`b42e9c9`）、通知租约（`680c54b`）、provider runtime SDK（`1b046dc`）等代码已随近期提交落地；另有**租户 GPU 配额**（`core.Quota` 含 VGPU/VRAM/GPU，配三级校验链）已实现，但 `identity-tenancy` spec 未覆盖。tasks 勾选系统性滞后于代码，排期判断必须以代码与证据为准。

### 3.2 推进策略：V1 门禁优先，智算按依赖链推进

1. **第一优先——V1 生产门禁**：3 AZ/故障域、默认 StorageClass、accepted GatewayClass、air-gap 闭包、备份恢复 RTO/RPO、非实现者复装。`close-production-lifecycle-gaps`、`deliver-production-liteha-closure`、`production-platform-hardening` 是主线。**智算能力不得挤占这批门禁资源。**
2. **第二优先——与 V1 门禁互补的 T2 能力**：`SEC-006` 审计证据自动化（直接生产合规证据）、`COST-001~003`（运营成本治理）。
3. **第三优先——智算闭环主干**：按 §2.4 依赖拓扑自下而上：`FABRIC` → `JOB` → `DATA`。这三块决定智算能否真交付。
4. **第四优先——体验与治理**：申请审批流、推理运行时、镜像预热、`ACCEL` 看板。
5. **纪律**：每项新增能力立项前必须回答"关闭该能力包后 T0/T1 是否仍通过"，并在 `openspec/changes/` 下走完整 change 流程。

### 3.3 智算闭环的推进顺序（三条独立轨道）

智算闭环不能"一次全上"，按三条可并行但有先后依赖的轨道推进：

| 轨道 | 内容 | 前置 | 可独立验收的标志 |
|---|---|---|---|
| **轨道 A：单机能跑** | `JOB-001~003` + `ACCEL-001~003` + `AI-007` | 应用市场可装 HAMi | 单机 8 卡作业可提交、运行、登记模型 |
| **轨道 B：多机能训** | `FABRIC-001~004` + `SCHED-001~004` | 轨道 A + IB/RoCE 网络就绪 | 跨节点 32 卡作业吞吐达到 RDMA 基线 |
| **轨道 C：长期能运营** | `JOB-004~005` + `AI-008~009` + `ACCEL-005/006` + `COST` | 轨道 B | 7 天作业故障可恢复、成本可按课题归集 |

**关键判断**：轨道 A 与 B 之间不是"加机器"，而是"加网络能力"。**没有轨道 B，智算平台只能做 demo 和小模型实验，进不了真实科研生产。**

---

## 4. 新增能力规格（OpenSpec delta 草案）

> 以下为可直接拆分到 `openspec/changes/<change-id>/specs/<domain>/spec.md` 的 delta 规格。每个 Requirement 使用行为优先的 SHALL 语句、稳定 ID、Traceability 和 GIVEN/WHEN/THEN Scenario，符合 V3.8.6 §2 的 `rules.specs`。

### 4.1 新领域 `ai-workload/spec.md`（作业生命周期）

> **来源说明**：本节不来自 v2.1，是 V4.0 针对智算闭环补齐的核心增量。此前 31 个 spec 领域中**没有任何一个覆盖"作业"这个概念**——平台只有"应用部署"（CompositionRelease→Operation）和"调度意图"（SchedulingIntent），缺"作业"这一层。
>
> **现状核对（2026-12-11 代码实测）**：`JobSet`/`PyTorchJob`/`Kubeflow`/`Ray`/`MPI` 在 `cmd`/`pkg`/`deploy`/`contracts` 全 0 命中；`cmd/hnbctl/internal/cli` 无 job 相关命令；`web/plugins/ai/src/pages` 只有 `AIGateway.vue`/`Inference.vue`/`ModelRegistry.vue`/`AILayout.vue`，无训练作业页。**属完全空白，非"仅有壳"。**

#### 4.1.0 设计前提：作业不是 Operation，也不是应用部署

三个概念必须分清，混用会导致架构级错误：

| 概念 | 生命周期 | 执行模型 | 平台承载方式 |
|---|---|---|---|
| **应用部署** | 一次性，分钟级 | `CompositionRelease → ExecutionPlan → Operation`，有明确终态 | Operation |
| **调度决策** | 瞬时，秒级 | 调度器内部决策，无持久化 | Read Model 投影 |
| **训练作业** | **长时，数天至数周** | 可重启、可弹性、有 step 级进度与 checkpoint | **作业对象 + Provider + Read Model 投影** |

**为什么作业不能塞进 Operation**：Operation 的状态机假设"一次执行、一个终态、可回滚"。而一个 7 天的训练作业会经历 `Queued → Running → (节点故障) → Recovering → Running → Succeeded`，其中每个 `Running` 阶段都长达数天。把它做成 Operation 会有三个后果：状态机被长驻任务撑爆、重启使"终态"语义失效、回滚语义无法定义（训练不能"回滚"）。

**为什么作业不能套用应用部署**：应用部署的产物是"一组运行中的 Pod"，作业的产物是"模型 + 指标 + checkpoint"。前者关注"服务是否可用"，后者关注"任务是否收敛"。

```markdown
# ai-workload

## Purpose
定义智算作业（训练/推理/批处理）的生命周期模型：作业提交、框架可插拔、状态投影、容错续训与作业级可观测。作业运行态由 Read Model 投影，不进入 Operation 状态机。

## Requirements

### Requirement: [JOB-001] 作业模型与提交面
平台 SHALL 提供统一的作业对象（Job），声明作业类型（training / inference / batch）、框架（pytorch / tensorflow / mpi / ray / custom）、镜像、数据集引用、资源请求（含加速器与 intent 引用）、超时与优先级；作业 SHALL 可通过 CLI、Portal 与 API 提交，SHALL NOT 强制要求用户直接操作框架原生 CR。

**Traceability:** AI-002, SCHED-004, BLUE-001

#### Scenario: 通过 CLI 提交训练作业
- **GIVEN** 一个已登记的数据集与一个调度意图
- **WHEN** 用户执行 `hnbctl job submit -f job.yaml`
- **THEN** 平台创建 Job 对象并生成 Operation 完成提交动作
- **AND** 作业进入 Queued 状态，由 Provider 翻译为框架原生资源

#### Scenario: 缺少数据集引用被拒绝
- **GIVEN** 一个声明 training 类型但未引用任何数据集的作业
- **WHEN** 提交该作业
- **THEN** 平台拒绝并返回 `JOB_DATASET_REQUIRED`
- **AND** 不创建半成品作业对象

### Requirement: [JOB-002] 训练框架可插拔
平台 SHALL 通过 `TrainingProvider` 契约将作业意图翻译为框架原生资源（JobSet / PyTorchJob / MPIJob / RayCluster 等），SHALL NOT 硬编码任一框架 CR 结构；新增框架 SHALL 通过 Provider 注册接入，不修改平台核心代码。

**Traceability:** PROV-001, JOB-001

#### Scenario: 新增框架无需改核心
- **GIVEN** 一个已支持 PyTorch 的平台
- **WHEN** 管理员注册 Ray Provider
- **THEN** 声明 `framework=ray` 的作业可正常提交与运行
- **AND** 平台核心代码未变更、未重新发布

#### Scenario: 框架不可用时拒绝
- **GIVEN** 目标集群未安装所选框架的 CRD
- **WHEN** 提交该框架作业
- **THEN** 计划阶段拒绝并返回 `JOB_FRAMEWORK_UNAVAILABLE`
- **AND** 不进入调度队列

### Requirement: [JOB-003] 作业状态投影与执行边界
作业的创建与取消 SHALL 经持久化 Operation 执行；作业的运行态（Queued / Scheduled / Running / Recovering / Succeeded / Failed / Cancelled）SHALL 由 Read Model 从 Provider 事件投影，SHALL NOT 写入或驱动 Operation 状态机。平台 SHALL NOT 用 Operation 承载长时运行的作业本体。

**Traceability:** KERNEL-002, OP-003, SCHED-002

> **边界澄清**：Operation 是一次性、有终态、DAG 编排的执行单元（秒至小时级）；训练作业是长时（数天至数周）、可重启、可弹性的持续过程。这与 `SCHED-002`"调度决策不入状态机"是同一条边界的延伸。

#### Scenario: 长时作业不占用 Operation
- **GIVEN** 一个持续运行 7 天的训练作业
- **WHEN** 作业运行期间
- **THEN** 提交动作对应的 Operation 在完成后即为终态
- **AND** 作业状态通过 Read Model 投影，不产生新的 Operation 记录

#### Scenario: 作业重启不破坏 Operation 语义
- **GIVEN** 一个因节点故障而重启的训练作业
- **WHEN** 作业从 checkpoint 恢复
- **THEN** 作业状态在 Read Model 中从 Running → Recovering → Running
- **AND** 无 Operation 被创建或修改

### Requirement: [JOB-004] 容错、重试与断点续训
平台 SHALL 支持作业级重试策略（最大重试次数、退避、失败原因分类）；训练作业 SHALL 支持周期性 checkpoint 至对象存储并在故障后从最近有效 checkpoint 恢复；故障设备 SHALL 被隔离且作业 SHALL 可重调度到健康设备，SHALL NOT 无限重启。

**Traceability:** JOB-003, ACCEL-004, STO-007

#### Scenario: 故障卡触发重调度
- **GIVEN** 一个 8 卡训练作业，其中 1 张卡故障
- **WHEN** Provider 上报设备故障
- **THEN** 平台隔离故障卡，作业在健康节点上从最近 checkpoint 恢复
- **AND** 重试次数与失败原因写入作业事件

#### Scenario: 超过重试上限终止
- **GIVEN** 作业配置 `maxRetries=3` 且已失败 3 次
- **WHEN** 第 4 次失败发生
- **THEN** 作业进入 Failed 终态并保留最后一次诊断信息
- **AND** 不进入无限重启循环

### Requirement: [JOB-005] 作业级可观测与诊断
平台 SHALL 提供作业维度的时序指标（训练 loss、吞吐 samples/s、step 耗时、GPU 利用率、通信占比、排队时长）与失败原因分类；作业诊断数据 SHALL 来自 Read Model 投影，SHALL NOT 由 Portal 直接查询集群。

**Traceability:** OBS-001, OBS-002, ACCEL-005

> **与 ACCEL-005 的分工**：`ACCEL-005` 是**资源视角**的快照（物理占用/切片分配/真实使用率），回答"卡用得怎么样"；`JOB-005` 是**作业视角**的时序，回答"这次训练为什么慢"。两者不可互相替代。

#### Scenario: 定位训练变慢原因
- **GIVEN** 一个吞吐低于基线的训练作业
- **WHEN** 用户在 Portal 查询该作业
- **THEN** 展示 step 耗时趋势、GPU 利用率与通信占比
- **AND** 若通信占比异常高，提示检查 fabric 拓扑与 NCCL 配置

#### Scenario: 排队时长可追溯
- **GIVEN** 一个长时间处于 Queued 的作业
- **WHEN** 查询作业详情
- **THEN** 展示排队时长与 pending 原因码（来自 `SCHED-007`）
```

### 4.2 新领域 `high-speed-fabric/spec.md`（高速互联网络与拓扑）

> **来源说明**：本节不来自 v2.1，是 V4.0 针对多机训练性能瓶颈补齐的增量。
>
> **现状核对（2026-12-11 代码实测）**：`RDMA`/`NCCL`/`NVLink`/`GPUDirect` 在 `cmd`/`pkg`/`deploy`/`contracts` 均为 0 命中。`rdma` 的 6 处命中中，`resource_cluster_plugins_test.go` 与 `resource_cluster_integration_test.go` 是 `feature/rdma` 集群特性**探测字段**（值为 `absent`/`not-installed`），`app-market/seed/catalog.go:68` 是 Multus 条目的"（NET-ADV-01，**规划中**）"描述，`rbac-syncer` 与 `iam/key_store.go` 的命中是 `RecordManaged`/`recordManifest` 的子串假阳性。**属完全空白。**

#### 4.2.0 设计前提：网络不是"连通就行"，而是"带宽与拓扑决定能不能训"

大模型分布式训练的性能由**集合通信**（AllReduce/AllGather/ReduceScatter）决定。同样的 64 卡，走 TCP 与走 RDMA 的吞吐差距是 5–10 倍。因此本领域关心的不是"Pod 能 ping 通"，而是三件事：

1. **平面分离**：管理流量、存储流量、参数同步流量不能挤在一个网卡上。存储读取会打满管理网，参数同步会互相干扰。
2. **拓扑可见**：调度器必须知道"哪 8 张卡在同一个 NVSwitch 域"、"哪两个节点之间有 IB 全互联"，否则 gang 凑齐了也是跨域通信。
3. **数据直通**：GPUDirect Storage 让数据从存储直达显存，绕过 CPU 与内存拷贝；GPUDirect RDMA 让跨节点 GPU 直接通信。

```markdown
# high-speed-fabric

## Purpose
定义智算场景的高速互联网络能力：网络平面分离、fabric 能力上报、拓扑感知放置与 GPU 数据直通，为多机分布式训练提供性能基础。

## Requirements

### Requirement: [FABRIC-001] 网络平面分离
平台 SHALL 支持管理面、存储面与计算互联面（参数面）的网络分离；工作负载 SHALL 声明所需网络平面，平台 SHALL 通过 Multus / NetworkAttachmentDefinition 或等价机制为 Pod 附加对应网络；未声明时 SHALL 使用默认管理网络且 SHALL NOT 隐式接入高速网络。

**Traceability:** RT-003, STO-007, SCHED-004

#### Scenario: 训练作业附加参数面网络
- **GIVEN** 一个声明需要计算互联面的分布式训练作业
- **WHEN** 平台渲染工作负载
- **THEN** Pod 附加参数面网络接口
- **AND** 管理面与存储面网络保持不变

#### Scenario: 未声明不隐式接入
- **GIVEN** 一个普通 Web 服务，未声明任何额外网络
- **WHEN** 部署该服务
- **THEN** 仅使用默认管理网络
- **AND** 不接入高速互联网络

### Requirement: [FABRIC-002] Fabric 能力上报
节点 SHALL 上报 fabric 能力：互联类型（IB / RoCE / 无）、带宽、RDMA 设备数、NVLink / NVSwitch 域范围、GPU 间拓扑；平台 SHALL 将该能力纳入 RuntimeTarget 能力快照（`RT-003`），SHALL NOT 在缺失时假定具备。

**Traceability:** RT-003, RT-004

#### Scenario: 能力快照含 fabric 拓扑
- **GIVEN** 一个 8 卡 NVSwitch 节点
- **WHEN** 节点注册到 RuntimeTarget
- **THEN** 能力快照包含 NVLink 域范围与互联类型
- **AND** 调度器可据此判断"8 卡同域"

#### Scenario: 缺失时明确拒绝拓扑需求
- **GIVEN** 一个未上报 fabric 能力的节点
- **WHEN** 作业要求 `topology=gpuAffinity`
- **THEN** 平台拒绝并返回 `FABRIC_CAPABILITY_UNKNOWN`
- **AND** 不假设具备 NVLink

### Requirement: [FABRIC-003] 拓扑感知放置
作业 SHALL 可声明 fabric 拓扑需求（如同 NVLink 域、跨节点全互联、最小互联带宽）；调度 SHALL 按 fabric 能力过滤候选节点，SHALL NOT 将不满足拓扑需求的节点纳入候选；无法满足时 SHALL 明确拒绝或排队并给出原因码。

**Traceability:** SCHED-004, SCHED-007, FABRIC-002

#### Scenario: 8 卡同域要求被满足
- **GIVEN** 一个要求"8 卡同 NVSwitch 域"的作业
- **WHEN** 调度该作业
- **THEN** 仅选择满足该拓扑的节点
- **AND** 无法满足时排队并给出 `FABRIC_TOPOLOGY_UNSATISFIABLE`

#### Scenario: 不静默降低拓扑要求
- **GIVEN** 作业要求跨节点 IB 全互联
- **WHEN** 候选节点仅有 RoCE 且带宽不足
- **THEN** 平台拒绝或排队
- **AND** 不降级为 TCP 互联后声称已满足

### Requirement: [FABRIC-004] 数据与 GPU 直通
平台 SHALL 在目标支持 GPUDirect Storage / GPUDirect RDMA 时提供数据直通路径，用于绕过 CPU 的数据搬运；不支持时 SHALL 回退到常规路径并明确标注；直通能力 SHALL 纳入能力快照并在作业诊断中可见。

**Traceability:** STO-007, FABRIC-002, JOB-005

#### Scenario: 数据集直通 GPU 显存
- **GIVEN** 一个启用 GPUDirect Storage 的节点
- **WHEN** 训练作业加载数据集
- **THEN** 数据从存储直接进入 GPU 显存
- **AND** 作业诊断标注直通路径已启用

#### Scenario: 不支持时回退并标注
- **GIVEN** 目标不支持 GPUDirect
- **WHEN** 提交作业
- **THEN** 使用常规 IO 路径
- **AND** 诊断中标注 `GPUDIRECT_UNAVAILABLE`
```

### 4.3 扩展 `ai-extension/spec.md`（数据集资产与模型产出）

> **现状核对（2026-12-11 代码实测）**：`AI-002` 已定义 `ModelArtifact`/`ModelService`/`ModelEndpoint` 等模型侧对象，前端 `ModelRegistry.vue` 已存在；但**没有 Dataset 概念**（代码 `dataset` 0 命中），也没有"训练产出→模型登记"的链路。本节的增量是数据侧与产出侧，复用 `AI-002` 的 `ModelArtifact`，不另建模型事实源。

```markdown
### Requirement: [AI-007] 数据集资产与血缘
平台 SHALL 提供 Dataset 资产模型（版本、来源、格式、大小、校验和、访问控制），SHALL 与存储后端解耦（Dataset 可落在块/文件/对象存储上）；平台 SHALL 记录数据血缘：作业使用了哪些 Dataset 版本、产出了哪些 ModelArtifact。

**Traceability:** AI-002, STO-007, JOB-001

#### Scenario: 数据集版本固定
- **GIVEN** 一个已登记的数据集 v3
- **WHEN** 训练作业引用该数据集
- **THEN** 作业绑定 v3 的确切校验和
- **AND** 数据集后续更新不影响已提交作业

#### Scenario: 血缘可追溯
- **GIVEN** 一个已完成的训练作业
- **WHEN** 查询其血缘
- **THEN** 展示输入数据集版本与输出模型资产
- **AND** 支持从模型反查训练数据

### Requirement: [AI-008] 数据集预热与缓存
平台 SHALL 支持将数据集预热至节点本地存储，并 SHALL 在作业诊断中暴露缓存命中情况；预热 SHALL 经 Operation 执行且不影响正在运行的作业；缓存 SHALL 有容量上限与淘汰策略。

**Traceability:** AI-007, STO-009, OP-002

#### Scenario: 预热后首轮训练加速
- **GIVEN** 一个 2 TiB 数据集与 8 个训练节点
- **WHEN** 提交预热 Operation 并完成
- **THEN** 各节点本地缓存就绪
- **AND** 训练首轮 IO 等待显著低于未预热基线

#### Scenario: 缓存超限按策略淘汰
- **GIVEN** 本地缓存已满且新数据集需要预热
- **WHEN** 预热新数据集
- **THEN** 按 LRU 或显式策略淘汰旧缓存
- **AND** 淘汰事件记录审计

### Requirement: [AI-009] 模型产出登记
训练作业成功完成后，平台 SHALL 支持将产出（checkpoint、指标、配置）登记为 ModelArtifact 并绑定数据集版本与作业记录；登记 SHALL NOT 自动发布为可服务模型，发布 SHALL 经显式审批。

**Traceability:** AI-002, AI-007, JOB-003

#### Scenario: 训练产出自动登记
- **GIVEN** 一个成功完成的训练作业
- **WHEN** 作业进入 Succeeded 终态
- **THEN** 平台生成待登记的 ModelArtifact 记录
- **AND** 绑定 checkpoint 路径、指标与数据集版本

#### Scenario: 登记不等于发布
- **GIVEN** 一个已登记的 ModelArtifact
- **WHEN** 未执行发布审批
- **THEN** 该模型不出现在可服务模型列表
- **AND** 推理服务无法引用未发布模型
```

### 4.4 新领域 `cost-optimization/spec.md`（环境休眠与 FinOps）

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

### 4.5 扩展 `profile-upgrade/spec.md`（平台金丝雀升级）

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

### 4.6 扩展 `security-supply-chain/spec.md`（审计证据自动化）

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

### 4.7 扩展 `profile-scaling/spec.md`（原地资源自治）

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

### 4.8 扩展 `ai-extension/spec.md`（设备级 GPU 治理）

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

### 4.9 扩展 `identity-tenancy/spec.md`（创建即安全 + 免 sidecar mTLS）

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

### 4.10 扩展 `service-blueprint/spec.md`（IDP 产品语义）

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

### 4.11 新领域 `workload-scheduling/spec.md`（可配置算力调度）

> **来源说明**：本节不来自 v2.1，是 V3.9.0 起针对 AI 并行训练/推理场景补齐的增量。Volcano 在此只作为 `SchedulingProvider` 的一种实现，不作为平台事实源。

#### 4.11.0 设计前提：训练与推理不是静态分类，而是可配置的调度意图

把工作负载硬编码为"训练"或"推理"是当前最容易被做错的点：同一份模型资产在生命周期中会从训练转为推理，同一批 GPU 节点在不同时段可服务不同负载。因此本领域**不定义 workload type 枚举**，而定义 **SchedulingIntent（调度意图）**——一组可覆盖的能力声明，由平台解析为目标集群上的具体调度配置。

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

#### 4.11.1 三种转换语义

| 转换 | 触发 | 资源效果 | 关键前置 |
|---|---|---|---|
| **阶段转换** phaseTransition | 训练作业到达终态、checkpoint 就绪 | 同一资源池直接部署推理，避免二次采购与数据搬迁 | checkpoint 完整性校验通过 |
| **分时复用** timeWindowSharing | 时间窗策略命中（如日间推理 / 夜间训练） | 同一批 GPU 节点在时段间切换归属，提升日利用率 | 时间窗租约（lease）无冲突 |
| **弹性让渡** elasticYield | 推理负载低于阈值 | 推理缩至 `minReplicas`，让出资源给可抢占训练队列；高峰前预热回扩 | 不得低于最小副本与 HA 护栏 |

**约束一：DRA 资源不参与抢占。** Kubernetes 调度器**不为 DRA 资源提供抢占**（官方明确限制）。因此 `elasticYield` 与 `preemption` 维度在启用 DRA 的设备上 **SHALL NOT 依赖 DRA 完成资源回收**，必须由调度层（Volcano / Kueue / KAI 的 preemption 机制）承担，或在 DRA 路径下退化为"排队等待 + 显式释放"。实施时若误以为 DRA 能抢占，会出现"训练队列永远等不到资源"的僵局。

**约束二：调度器选型以"不替换 kube-scheduler"为优先。** 在满足需求的前提下 SHALL 优先选择不替换默认调度器的方案（如 **Kueue** 的队列 + Gang Admission），仅当确需完整 gang 调度与抢占栈时才引入替换型调度器（Volcano / KAI）。**同一集群 SHALL NOT 同时启用多个替换型调度器**——双调度器共存需要逐 Pod 显式 `schedulerName`，漏标即被默认调度器接管，故障难定位（见 SCHED-008）。

#### 4.11.2 四层配置解析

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

> **现状核对与缺口提示（2026-12-11 代码实测）**：**配额能力已实现**——`pkg/core/target.go` 的 `core.Quota{CPU, Memory, Storage, VGPU, VRAM, GPU}` 与 `cmd/apiserver/internal/application/tenant/service.go` 的租户→工作空间→命名空间三级校验链（含 `NamespaceQuotaFitsAllocation`、`UpsertTenantClusterAllocation`）均已落地。**真正的缺口在规格侧**：`identity-tenancy` 现有 spec 只有 TENANT-005~008，已实现的配额语义没有对应 Requirement，V3.8.6 基线中也无独立配额条款。因此本 change 的配额工作是**把既有实现沉淀为 spec 并作为队列映射的上游**，不是从零建设；同时不得以队列映射替代配额治理。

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

### 4.12 新领域 `accelerator-sharing/spec.md`（算力切分、一卡多租与算力看板）

> **来源说明**：本节不来自 v2.1，是 V3.9.0 起针对科研算力场景补齐的增量，覆盖 HAMi 集成、算力资源看板、一卡多租与国产 NPU/GPU 切分四项诉求。

#### 4.12.0 设计前提：三个必须分开的概念

「GPU 算力管理」常被当成一件事，实际是三层，混在一起必然做错：

| 层 | 职责 | hnb 现状（2026-12-11 实测） |
|---|---|---|
| **设备暴露** | 让 K8s 看见加速器（device plugin / DRA） | **应用市场已有入口**：`cmd/app-market/internal/seed/catalog.go` 含 `hami v2.10.0` 与 `gpu-operator v26.7.0` 两个 catalog 条目（均带 `Preflight: {"requiresGPU": true}`），`plugin-worker` 有 `case "gpu-operator"` 分支；缺的是**纳入智算治理**（版本矩阵、节点池准入、Conformance 标记） |
| **切分与共享** | 把一张卡切成多份，或让多 Pod 共享 | 空白，`VGPU`/`VRAM` 仅作配额求和 |
| **租用与治理** | 谁在什么期限内用多少、如何回收 | 仅配额记账（三级校验），无租约与回收 |

**第二个前提：异构设备的资源名不统一，必须可配置。** NVIDIA 用 `nvidia.com/gpumem`，昇腾用 `huawei.com/Ascend910B3-memory`，寒武纪用 `cambricon.com/mlu370.smlu.vmemory`，海光用 `hygon.com/dcumem`。**任何硬编码资源名的实现都会在第二种芯片上失效**，因此资源名映射必须是配置项（见 ACCEL-001）。

#### 4.12.1 HAMi 设备支持矩阵（v2.10/v2.11，官方文档 2026-11-06 核验）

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

#### 4.12.2 算力看板的三个口径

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

### 4.13 扩展 `workload-storage-control-plane/spec.md`（宏杉存储接入与动态配额）

> **现状核对（2026-12-11 代码实测）**：存储领域**已有完整模型，不应新建**——`workload-storage-control-plane` 的 STO-001~006 已定义驱动包/安装/后端/服务/StorageClass Binding 的分离模型、真实容量、受治理写操作与制品边界；`cmd/apiserver/internal/application/deliveryplan/planner.go` 已在计划阶段校验 `StorageClasses` 与 `CSIDrivers` 能力快照（缺失返回 `CAPABILITY_MISSING`），`Composition` 已含 `StorageClassName` 与 `StorageBytes`，并有 `QUOTA_EXCEEDED`。本节只补「后端可配置接入」与「阵列侧配额联动」两块。

#### 4.13.1 宏杉接口能力（官方资料核验）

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

## 5. change backlog 与依赖

| Change ID | 分级 | 影响领域 | 依赖 | 建议优先级 |
|---|---|---|---|---|
| `absorb-ai-workload-lifecycle` | T3 | `ai-workload`（新） | 应用市场可装 GPU Operator/HAMi；`absorb-device-level-gpu` | **最高（智算主干·轨道 A）** |
| `absorb-high-speed-fabric` | T3 | `high-speed-fabric`（新） | IB/RoCE 网络就绪；`absorb-ai-workload-lifecycle` | **高（轨道 B，决定多机可训）** |
| `absorb-data-asset-lineage` | T2 | `ai-extension` | `absorb-macrosan-storage`、`absorb-ai-workload-lifecycle` | **高**（数据供给前置） |
| `absorb-ai-job-resilience` | T2 | `ai-workload`、`observability-dr` | `absorb-ai-workload-lifecycle` | 中（轨道 C） |
| `absorb-audit-evidence-automation` | T2 | `security-supply-chain` | `close-production-lifecycle-gaps`（证据分级规则）；复用 `provider-conformance`（已归档）的 ConformanceEvidence 结构 | **最高（与 V1 门禁互补）** |
| `absorb-macrosan-storage` | T2 | `workload-storage-control-plane` | MacroSAN CSI Driver 部署；阵列 REST API 与配额接口可用性 | **高**（科研团队存储落地前置） |
| `absorb-workload-scheduling` | T3 | `workload-scheduling`（新） | `production-platform-hardening`（RT 能力快照）；目标集群 GPU device plugin 与调度器 Conformance | 中（AI 场景驱动） |
| `absorb-accelerator-sharing-hami` | T3 | `accelerator-sharing`（新） | `absorb-workload-scheduling`；HAMi 与目标设备 Conformance | 中（科研算力驱动） |
| `absorb-capacity-dashboard` | T2 | `accelerator-sharing`、`portal-experience` | `absorb-accelerator-sharing-hami`（提供设备与切片数据源） | 中 |
| `absorb-cost-optimization` | T2 | `cost-optimization`（新） | 无（复用 Read Model / Operation） | 高（V1 后） |
| `absorb-secure-tenant-baseline` | T1/T2 | `identity-tenancy` | `production-platform-hardening` 准入策略 | 中 |
| `absorb-idp-golden-path` | T2 | `service-blueprint`、`portal-experience` | `deliver-lightweight-platform-product-loop` S3 | 中 |
| `absorb-platform-canary-upgrade` | T2 | `profile-upgrade` | `unified-profile-upgrade-and-scaling`（已归档） | 中 |
| `absorb-scheduling-intent-conversion` | T3 | `workload-scheduling`、`service-blueprint` | `absorb-workload-scheduling`、`absorb-idp-golden-path` | 低（须前一 change 归档） |
| `absorb-inplace-resize` | T3 | `profile-scaling` | 目标 K8s ≥1.27 + Conformance | 低 |
| `absorb-device-level-gpu` | T3 | `ai-extension` | DRA（1.35 GA，底座 1.36.x 已满足）与设备污点 Conformance；ConsumableCapacity 等 Alpha 子特性开关 | 低 |

> 每个 change 必须声明 T0/T1/T2/T3、影响平面、依赖 change、迁移影响和回滚策略（V3.8.6 §2 rules.proposal），并在归档前运行 `openspec validate --all --strict` 与 verify。
>
> **依赖冲突提示**：`absorb-ai-workload-lifecycle` 与 `absorb-audit-evidence-automation` 同时标"最高"，但二者争夺的团队资源不同（前者是数据面/Provider 团队，后者是安全/CI 团队）。若为同一团队，**审计证据自动化优先**——它直接解 V1 门禁，而 V1 门禁是所有智算能力的上线前提。

---

## 6. 治理约束

1. **不吸收清单冻结**（§0.4）：任何 change 若引入 CAPI 单一入口、Kamaji HCP、k0s 底座或 KubeVirt 第四模式，必须先通过架构决议变更，不得按普通 change 推进。
2. **能力包可关闭性**：每项新增能力归档前必须证明关闭该能力包后 T0/T1 验收项仍全部通过。
3. **Alpha 特性开关化**：涉及 K8s Alpha 特性（InPlace resize、DRA Consumable Capacity）的能力默认关闭，启用前做兼容性检查，不进正式通道。
4. **证据分级不降级**：新增能力产生的证据必须遵守 lab / functional / production 分级；functional 证据不得用于生产授权（对齐 `PLC-001` 与 `CurrentEvidence`）。
5. **台账同步**：代码落地后必须同步勾选 tasks 并附证据，避免再次出现"代码已实现、tasks 为 0"的进度误判。
6. **反向核对（防重复建设）**：每个 change 立项前必须对代码做一次现状核对（关键符号检索 + 读实现），在 proposal 中明确标注该项属于 **已实现** / **仅有壳（有命名无语义）** / **空白** 三态之一。已实现的只补规格与证据，不重复建设；仅有壳的必须写清缺失语义。本版 §4.1/§4.2/§4.3/§4.5/§4.6/§4.8/§4.11/§4.12/§4.13 的"现状核对"即为该条款的实践。
7. **作业边界不可越（本版新增）**：任何 change 不得将作业运行态写入 Operation 状态机。作业的提交与取消可走 Operation，运行态（Queued/Running/Recovering/Succeeded/Failed）必须走 Read Model 投影。评审时若发现"用 Operation 承载长时任务"的设计，一律驳回——这不是风格问题，是会让状态机既不可靠也不可读的结构性错误。
8. **性能声明必须有实测（本版新增）**：任何涉及多机训练、RDMA、拓扑感知的能力，归档前必须提供**同环境下的对照实测**（如 RDMA vs TCP 的 AllReduce 吞吐、同域 vs 跨域的 step 耗时）。**禁止仅以"配置已生效"作为性能达标的证据**。

---

## 7. 验收与退出判据

V4.0 不新增阶段，只在本版能力包归档时追加以下判据：

| 能力 | 退出判据 |
|---|---|
| **作业生命周期** | 单机 8 卡作业可提交、运行、失败重试、登记模型；7 天作业不产生额外 Operation；作业状态全部来自 Read Model 投影 |
| **框架可插拔** | 至少 PyTorch + 一种其他框架（Ray 或 MPI）可切换，切换不修改平台核心代码、不重新发布 |
| **高速互联网络** | 三平面分离生效且未声明时不隐式接入；拓扑不满足时明确拒绝（非降级）；**RDMA 与 TCP 两路径有同环境对照实测数据** |
| **数据资产与血缘** | 数据集版本固定、可从模型反查训练数据；预热后首轮 IO 等待显著低于未预热基线 |
| **模型产出登记** | 训练产出登记与发布审批分离，未审批模型不可被推理服务引用 |
| 环境休眠 | dev/test 环境空闲归零、数据保留、唤醒恢复在非生产环境演练通过 |
| FinOps | 成本视图可追溯到 Provider 且租户隔离，预算降级路径有审计证据 |
| 平台金丝雀升级 | canary 健康度不达标时自动暂停且有真实演练报告 |
| 审计证据自动化 | 证据包绑定 release lock digest 且 functional 证据被门禁拒绝 |
| 原地资源自治 | 支持/不支持两路径均有测试，不支持时安全回退 |
| 设备级 GPU | 单设备下线不波及其他设备，AI 关闭后无残留 |
| 创建即安全 | 新租户命名空间自动注入基线，高安全租户强制独立集群 |
| IDP 黄金路径 | 模板化供给经 Operation 执行，事实源为 Read Model |
| 可配置算力调度 | 意图四层解析可覆盖且版本化；能力不支持时明确拒绝；gang 与非 gang 双路径均有测试 |
| 训练/推理转换复用 | 三类转换各有演练：阶段转换有 checkpoint 门、分时复用无租约冲突、弹性让渡守住最小副本；转换失败可回滚 |
| 调度按需启停 | 停用不影响已运行工作负载；关闭能力包后 T0/T1 验收全部通过 |
| 算力切分与租用 | 至少 NVIDIA + 一类国产芯片完成切分验证；不支持多卡切分的芯片被正确拒绝；停用切分后整卡路径仍可用 |
| 算力资源看板 | 物理/切片/真实三口径同时可见且不混淆；能识别"高分配低使用"的囤积场景 |
| 宏杉存储接入 | CSI 动态供给与阵列侧配额两条路径均有验证；配额接口不可用时标注"仅记账"；缩容低于用量被拒绝 |

所有新增能力包的归档，仍以 V3.8.5 §21.6 各阶段退出判据和 V3.8.6 DoD 为准，本表不替代、不放宽既有门禁。

---

## 8. 能力来源映射总表

### 8.1 v2.1 十项能力映射

| v2.1 能力 | 本版处理 | 目标领域 | 分级 |
|---|---|---|---|
| 8.1 AI 算力治理 | 部分吸收（设备级治理，DRA 已 GA） | `ai-extension` | T3 |
| 8.2 无重启资源自治 | 吸收（安全回退路径） | `profile-scaling` | T3 |
| 8.3 环境自动休眠 | 吸收 | `cost-optimization` | T2 |
| 8.4 FinOps 预算治理 | 吸收 | `cost-optimization` | T2 |
| 8.5 敌意多租户硬隔离 | 吸收（创建即安全 + 独立集群强制） | `identity-tenancy` | T1/T2 |
| 8.6 平台金丝雀升级 | 吸收 | `profile-upgrade` | T2 |
| 8.7 零信任工作负载身份 | 选择性吸收（免 sidecar，复用现有身份） | `identity-tenancy` | T2 |
| 8.8 审计证据自动化 | 吸收（最高优先级） | `security-supply-chain` | T2 |
| 8.9 IDP 开发者平台 | 选择性吸收（产品语义，不引 Backstage 事实源） | `service-blueprint`、`portal-experience` | T2 |
| 8.10 舰队联邦与边缘 | 已有覆盖，不新增（Karmada/GSLB/edge-pack 已存） | `multi-cluster`、`gslb`、`edge-pack` | — |
| §2–§6 架构与底座 | 不吸收（见 §0.4） | — | — |

### 8.2 智算场景增量（非 v2.1 来源）

| 领域 | Requirement | 解决的问题 | 分级 |
|---|---|---|---|
| `ai-workload` | `JOB-001~005` | 作业无处安放（断点一） | T2/T3 |
| `high-speed-fabric` | `FABRIC-001~004` | 多机训练跑不动（断点二） | T3 |
| `ai-extension`（扩展） | `AI-007~009` | 数据进不来、模型出不去（断点三） | T2 |
| `workload-scheduling` | `SCHED-001~009` | 训练/推理调度与资源复用 | T3 |
| `accelerator-sharing` | `ACCEL-001~006` | 切分、一卡多租与三口径看板 | T3 |
| `workload-storage-control-plane`（扩展） | `STO-007~009` | 宏杉存储接入与动态配额 | T2 |

> 这三处断点不是"锦上添花"，而是闭环的必要条件：缺 `JOB` 则算力无法被使用，缺 `FABRIC` 则多机训练性能不可用，缺 `DATA` 则训练数据与产出无法沉淀。

---

## 9. 参考文档

- `HNB_Cloud_开放可组装云原生平台项目落地方案_V3_8_5.md`（业务范围与阶段门槛）
- `HNB_Cloud_OpenSpec_实施基线_V3_8_6.md`（工程基线与 DoD）
- `HNB_Cloud_开放可组装云原生平台项目落地方案_V3_9_0.md`（本版的能力增量来源）
- `openspec/config.yaml`（现行基线声明）
- `docs/deployment/supported-capability-matrix.md`（真实支持矩阵与证据边界）
- `自研容器平台设计方案_v2.1.md`（能力来源，非架构输入）
- HAMi 官方文档（设备支持矩阵、资源名与切分模式，v2.10/v2.11，2026-11-06 核验）
- MacroSAN 官方资料（CSI Driver、万象 MC27000 多协议、Alpha700 MS-Lustre）
- Kubernetes 发布说明（DRA 自 v1.35 GA；调度器不为 DRA 资源提供抢占）
- Kueue / Volcano / KAI Scheduler 官方文档（调度器能力边界与 `schedulerName` 约定）
- Kubeflow / JobSet / Ray 官方文档（训练作业 CRD 形态与生命周期语义）
- NVIDIA NCCL 与 GPUDirect Storage 官方文档（集合通信与数据直通路径）
- SR-IOV / Multus / RoCE 相关规范（网络平面与 fabric 能力模型）

---
