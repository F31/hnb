# HNB Cloud 开放可组装 AI 超融合平台项目落地方案 V5.2.1

> **版本**：V5.2.1（综合修订设计稿）  
> **编制日期**：2026-12-11  
> **基线**：《HNB Cloud 开放可组装云原生平台项目落地方案 V5.1》；本版直接整合 V5.1 后三轮产品与架构评审，不假设存在已经发布的 V5.2 代码版本。  
> **定位**：微内核、按需组装、轻量敏捷、性能高效、开放包容的通算与智算一体化 AI 超融合平台。  
> **状态**：待评审、待 ADR 冻结、待 OpenSpec 实施；生产授权仍为 `productionAuthorized=false`（继承文档基线，非当前仓库独立核验）。  
> **范围**：保持三类 RuntimeTarget，不引入虚拟化/KubeVirt；不引入 AI 自主生产变更、现场代码修复、补丁生成/签发或独立 AI Coding 平台。  
> **阅读说明**：正文 SHALL 为拟冻结的设计要求，不代表已经实现。保留 V5.1 有效规格和证据纪律；历史段落仅用于追溯。本版新 ID、预算、选型须经实际仓库检查及 PoC 认证后生效。

---

## 0. 执行摘要

### 0.1 总体判断与产品目标

HNB 不是 Kubernetes 的替代品，也不是开源组件集合或 GPUStack 的二次封装。其价值在于根据业务意图，以最小必要能力组合提供云原生应用、算力实例、训练、推理及基础设施运营服务；同一平台统一身份、资源、策略、交付、成本与可观测，不强行统一领域生命周期。最终目标是 HCI-L3 基础设施超融合，按 L1 管理、L2 资源、L3 基础设施分级交付和认证。

| 产品目标 | 可感知的用户收益 | 对应技术机制 |
|---|---|---|
| 小、快 | 更少必启组件，更低空载成本，原生数据面性能 | 最小微内核、混合扩展宿主、增量观测 |
| 活、易 | 场景化开箱即用，能力按需激活/退出 | 自适应能力组装、Profile、兼容性求解 |
| 融 | CPU/GPU/NPU、存储、网络协同供给，通智资源复用 | Resource Fabric、实例规格、分层调度 |
| 开 | 多厂商、多引擎、多运行环境、存量集群可接入 | Provider/SPI、原生治理模式、认证目录 |
| 稳 | 局部故障不扩散，软件主线一致，升级可恢复 | 目标侧自治、渐进式退化、不可变发布 |
| 智 | 主动发现风险、证据化定位、专家级处置建议 | 证据驱动主动智能运维、人工授权 |

本版六大机制为现有契约的演进，不要求增加六个独立服务：极简微内核与混合扩展、自适应能力组装、通智资源协同与动态复用、模型感知规划与智能调优、分布式自治与渐进退化、证据驱动主动智能运维。GPUStack 是智算主要参照，不是必装底座。

### 0.2 一句话目标架构

**以微内核为基础，以能力组装为驱动，以资源融合为核心，以分布式自治为运行机制，以证据驱动智能运维提升可靠性，构建轻量、高效、开放的通智一体 AI 超融合平台。** 管理动作受控，原生控制器持续协调，高频数据面绕开中心；AI 只诊断和建议，运维人员作出生产变更决策。

### 0.3 架构决议与稳定编号

V5.1 的 Operation 边界、扩展外置、HCI 分级、训练推理独立、异构结构化请求继续有效。V5.0 曾使用 ADR-V5-003 表示虚拟化，V5.1 又重用编号；本版不再重排或复用历史编号，使用来源版本+原编号追溯。实施前确认实际 ADR 台账；若已发布，保留旧记录并标注 withdrawn/superseded，不静默覆写。

| 建议 ADR（待查重） | 决议 | 主要章节 |
|---|---|---|
| ADR-521-01 | 四类内核职责、混合扩展执行、资源预算 | §3 |
| ADR-521-02 | 能力依赖求解与场景化组合，不自动扩大生产变更权 | §3.8–3.10 |
| ADR-521-03 | 幂等交接、所有权 fencing 与可靠对账 | §4 |
| ADR-521-04 | Observe/Govern/Adopt/Manage 原生生态治理边界 | §4.2 |
| ADR-521-05 | Resource Fabric、实例规格、分层资源预留与联合供给 | §5、§7 |
| ADR-521-06 | 需求/上限/实际分配区分，禁止静默缩水与透支 | §7.3 |
| ADR-521-07 | GPUStack 选择性借鉴，Operator/HAMi 组合 PoC | §2、§6、§7 |
| ADR-521-08 | 推理优先垂直切片，训练并行；轻量推理路径独立认证 | §6、§11 |
| ADR-521-09 | 目标侧有限自治、断连授权与渐进退化 | §4.7 |
| ADR-521-10 | AI 运维仅诊断建议，正式软件主线与人工授权 | §8.5–8.12 |
| ADR-521-11 | 全栈资源开销与增量成本、业务 SLO 实测 | §10 |
| ADR-521-12 | 生产门禁优先、迁移与验证可追溯 | §9、§11–16 |

当前不解除 KubeVirt、CAPI 写入口、管理底座替换等冻结项；未来仅允许独立 ADR 和认证论证。

### 0.4 继承的现状基线（V5.1 记录，未重新实测）

以下为 V5.1 记录的历史实测数据，并非本轮重新检查仓库所得（HEAD `8473c71`，2026-11-29）：

| 维度 | 实测 | 判读 |
|---|---|---|
| 代码规模 | 879 个 Go 文件（361 个测试文件）、23 个 cmd 模块、20 个 pkg 包 | 体量可观，非骨架 |
| 规格覆盖 | `openspec/specs` 31 个领域、263 条 Requirement | 18 个 V3.8.6 基线领域全覆盖，另演进 13 个 |
| 提交节奏 | 106 次提交 | 高频迭代 |
| 生产授权 | `productionAuthorized=false` | **V1 门禁未过，这是第一优先级** |

活跃变更任务完成度（勾选数，存在系统性滞后，排期须以代码与证据为准）：

| 变更 | 完成度 |
|---|---|
| `standardize-hnb-deployment-toolkit` | 43/58 |
| `deliver-lightweight-platform-product-loop` | 32/70 |
| `in-cluster-ha-backings` | 18/21 |
| `close-production-lifecycle-gaps` | 7/79 |
| `deliver-production-liteha-closure` | 2/49 |
| `production-platform-hardening` | 0/80 |

已实现与空白的对照（本轮涉及的能力）：

| 能力 | 状态 | 证据 |
|---|---|---|
| 三级配额链 | **已实现** | `core.Quota{CPU,Memory,Storage,VGPU,VRAM,GPU}` + 租户→工作空间→命名空间校验（`NamespaceQuotaFitsAllocation` 等） |
| 供应链证据链 | **已实现** | Trivy、Cosign 校验、`ConformanceEvidence`/`SignedConformanceReport` |
| GPU Operator / HAMi 可安装 | **已实现（仅 catalog）** | 应用市场 `hami v2.10.0`、`gpu-operator v26.7.0`，带 `requiresGPU` 预检；缺纳入智算治理 |
| 平台金丝雀 | **仅有壳** | `planner.go` 有 `upgrade.canary` 步骤，但 `StepType: "helm"`，无批次/健康门/自动暂停 |
| 设备暴露与切分 | **空白** | `devicePlugin`/`MIG`/`inplace` 精确命中 0 |
| 调度（gang/队列） | **空白** | `volcano`/`gang`/`PodGroup`/`schedulerName` 全 0 |
| 作业模型 | **空白** | `JobSet`/`PyTorchJob`/`Kubeflow`/`Ray`/`MPI` 全 0 |
| 高速网络 | **空白** | `RDMA`/`RoCE`/`IB`/`NCCL`/`NVLink`/`GPUDirect` 在方案与代码均 0 |
| 数据集资产 | **空白** | `dataset` 在代码 0 命中；`AI-002` 只有 `ModelArtifact` |
| 推理运行时 | **空白** | 前端有 `Inference.vue` 展示页，无 ServingProvider |

> 结论：智算侧的"调度、切分、作业、网络、数据"五层**全部为空白**，本节新增的能力均为设计而非既有实现。任何排期不得以本文存在为由视为已具备。

### 0.5 V5.2.1 相对 V5.1 的变更总览

| 类别 | 本版变化 | 处理性质 |
|---|---|---|
| 产品 | 明确云原生 AI 超融合目标、六项机制、场景 Profile | 强化 |
| 内核 | 四类公共职责；静态模块、声明式、任务、共享宿主、独立进程、外部连接六种形态 | 修订 PACK-003 |
| 组装 | 能力依赖与环境复用、运行期激活、变更预览、签名锁定 | 补齐 |
| 执行 | 可恢复的交接状态、CAS、epoch、结果对账；分级原生生态接入 | 修复 |
| 资源 | 最低需求/偏好/上限/实际分配；实例规格、资源复用、跨集群放置 | 修复与补齐 |
| 智算 | GPUStack 主项目/Operator/Runtime 三层借鉴；推理规划、缓存、性能知识、算力实例 | 强化 |
| 运维 | 只读诊断、风险预测、建议、工单、正式补丁匹配及升级验证 | 新增 |
| 安全边界 | 移除现场 AI 修复、CodingAgentProvider、AI 发布补丁、自演进 L5 目标 | 明确排除 |
| 交付 | 推理/训练可并行；全栈与增量开销；新增验收与迁移台账 | 修订 |

历史 V5.1 对 V5.0 的纠偏（Operation 边界、虚拟化排除、模型服务独立、三态证据、原生能力协商）继续保留；向下取整与扩展一律独立进程等不合理条款由本版明确替代。

## 1. 评审结论：保留、调整、补齐与纠偏

### 1.1 必须保留的既有设计

| 既有设计 | 保留理由 | 后续要求 |
|---|---|---|
| 微内核与 Provider 化 | 与按需组装、开放生态目标一致 | 用内核负清单与按风险/生命周期选择运行形态落实 |
| 四平面解耦 | 应用市场、制品、运行治理、AI 增强职责清晰 | Edge Pack 继续不是第五平面 |
| OCI 优先、内容寻址、发布不可变 | 支持离线、审计、回滚与供应链安全 | CapabilityPack 与 AI 模型制品复用同一原则 |
| CapabilitySnapshot | 是开放异构与避免静默降级的关键 | 扩展为调度、设备、缓存、推理、运维工具能力协商 |
| Operation 与 Read Model 分工 | 避免长时作业污染管理状态机 | 进一步排除持续 Reconcile 与高频数据面 |
| AI 可选增强 | 保证基础平台轻量 | AI 包关闭后，通用容器路径仍须可用 |
| T0–T3 分级与证据制度 | 防止 lab 结果被误用于生产承诺 | 增加性能证据、兼容证据、升级回滚证据 |
| V1 生产门禁优先 | 符合当前真实进度 | 智算不得挤占生产硬化资源 |

### 1.2 必须调整的架构条款

#### A. KERNEL-002：从"唯一写入口"改为"受治理的管理执行链"

V4.0 将 `CompositionRelease → ExecutionPlan → Operation` 作为所有写操作的唯一执行链。该约束适合平台安装、升级、配置变更、扩缩容触发等管理动作，但不适合：

- Kubernetes 控制器持续 Reconcile；
- 训练 Provider 对框架原生资源的持续同步；
- HPA/VPA、弹性伸缩与故障恢复；
- kube-scheduler 或其他调度器的绑定决策；
- 推理请求、训练样本、checkpoint 数据流与遥测数据流。

**修订原则**：

1. 用户或自动化系统发起的受治理管理动作，经持久化 Operation 执行；
2. 声明式对象由明确 Owner 的控制器持续协调，Reconcile 不逐次创建 Operation；
3. 作业提交由 Operation 完成鉴权、校验、固化与首次下发，之后由作业控制器负责，交接协议见 §4.3；
4. 第三方控制器可拥有其原生资源，但必须在平台注册所有权、权限、冲突策略与状态投影；
5. 数据面流量不得穿透中心微内核。

#### B. RuntimeTarget：三类不变

继续保留 `KubernetesTarget` / `ContainerEngineTarget` / `EdgeRuntimeTarget`，**本版不新增类型，也不通过 Provider 变相引入第四类运行时**（虚拟化路线见 §3.7 的排除说明）。

若未来引入独立裸金属供给，通过 `BareMetalProvider`/`NodeProvisioner` 接入**现有 RuntimeTarget 的供给层**，不单独建立业务门户。

#### C. SchedulingIntent：从"可配置枚举"升级为"能力需求与责任链"

`gang/queue/preemption/topology/elasticity` 不是每个 SchedulingProvider 都能等价实现的同质字段。拆为：

- `AdmissionRequirements`：队列、配额、公平共享、准入、租借；
- `GroupRequirements`：minMember、成组启动、整组失败与重启；
- `PlacementRequirements`：节点、NUMA、GPU/NIC、网络域、故障域；
- `DisruptionPolicy`：优先级、可抢占性、驱逐与恢复；
- `ElasticityRequirements`：副本伸缩、作业弹性、scale-to-zero。

平台必须为一个工作负载计算**唯一的准入责任链与放置责任链**，不允许两个队列控制器重复 Adopt 同一工作负载。

### 1.3 必须补齐的产品能力

1. **扩展工程**：包签名、SBOM、权限声明、资源预算、API 版本、依赖求解、数据迁移、健康检查、回滚、离线与一致性认证。
2. **统一通算**：通用容器、批任务、可选裸金属共享租户、配额、策略、网络、存储、镜像、审计与成本。
3. **AI 开发入口**：按需接入 Notebook/Workbench、训练流水线与实验追踪，不要求内核自研。
4. **独立推理服务**：模型版本、运行时、部署、灰度、弹性、网关、SLO 与成本。
5. **数据运行面**：Dataset 版本、缓存 Runtime、血缘、访问控制、保留与销毁。
6. **加速器运行治理**：设备健康、隔离等级、硬件分区、软件共享、DRA、租约与诊断。
7. **量化性能体系**：控制面开销、调度吞吐、训练 goodput、通信效率与推理 Token 经济性。

### 1.4 只需修正的技术表述

| 上游表述 | 问题 | V5.1 修正 |
|---|---|---|
| "TCP 与 RDMA 吞吐差距是 5–10 倍" | 缺少适用条件，结果依赖消息大小、拓扑、协议栈、NCCL 与硬件 | 删除固定倍数；以同环境 NCCL 与业务训练基线验收 |
| "文件类需独立接入模式，不能只靠 CSI" | 文件存储同样可由 CSI 动态供给 | 文件卷可走 CSI；目录配额、对象凭证、阵列数据服务另需接口 |
| "training 未引用数据集必须拒绝" | 合成数据、算法测试、纯代码训练不一定需要 Dataset | Dataset 默认可选，是否强制由策略与模板决定 |
| "启用 GDS 后数据从存储直接进入显存" | GDS 需完整软硬件与应用路径支持，且可能逐路径回退 | 以实际 I/O 路径验证为准，展示 enabled/fallback/unsupported 与证据 |
| "预算耗尽不得直接拒绝所有新负载" | 排除了合理的硬预算与合规要求 | 支持告警、排队、拒绝、限流、转可抢占等显式策略 |
| "单卡故障后作业重调度到健康卡" | 分布式作业通常需整组恢复，不能迁移单个训练进程 | 按框架 FailurePolicy 与 checkpoint 执行整组或框架支持的局部恢复 |
| "停用调度能力不影响已运行负载" | 直接卸载控制器可能影响状态投影与故障恢复 | 区分停止接纳、禁用 Pack、卸载组件三种动作 |

---

## 2. 业界对标：借鉴机制，不复制产品边界

### 2.1 产品级参照

| 参照产品/组合 | 可借鉴机制 | HNB Cloud 的落地方式 | 不应照搬的部分 |
|---|---|---|---|
| KubeSphere 4.x LuBan | 微内核＋扩展、UI/API 扩展、扩展独立迭代与按需安装 | 建立 CapabilityPack 全生命周期与第三方开发规范 | 不把"能装扩展"等同于依赖、权限、迁移与性能治理已完成 |
| Red Hat OpenShift＋OpenShift AI | 容器与 AI 工作负载共享平台治理；AI 开发、训练、服务闭环 | 统一身份/项目/策略/资源目录，AI Pack 与基础平台解耦 | 不复制其重型默认组件集合，不以商业产品功能数量为目标 |
| NVIDIA Run:ai | 开发、训练、推理共享 GPU 治理、配额、队列与利用率视图 | 通智统一资源目录、队列与加速器运营视图 | 不绑定单一芯片或调度产品，不把商业闭源语义设为内核接口 |
| Kubeflow Trainer＋Kubeflow 生态＋KServe | 训练、模型管理与模型服务可组合，框架 Runtime 可扩展 | 首选 Trainer V2/TrainJob 适配，保留 JobSet/MPI/KubeRay 等 Provider | 不把所有 Kubeflow 组件设为默认依赖 |

> 说明：V5.0 中的 Harvester / SUSE Virtualization / OpenShift Virtualization 参照行随虚拟化路线一并移除（§3.7）。

### 2.2 关键技术组合参照

| 领域 | 首选开放接口 | 首个参考实现或明确验证候选 | 可选替代实现 | 架构要求 |
|---|---|---|---|---|
| 训练 | AIJob/WorkloadIntent | **Kubeflow Trainer V2（TrainJob）** | JobSet、MPI、KubeRay、自定义 Provider | 平台对象不泄漏单一框架 CR；原生对象仍是 Provider 内部事实源 |
| 准入与调度 | SchedulingIntent＋Capability | **Kueue**（不替换 kube-scheduler） | Volcano（需完整 gang/抢占栈时）、其他合规 Provider | 区分准入、成组、放置与抢占；单工作负载唯一责任链 |
| 模型服务 | ModelService/ServingProvider | **KServe＋vLLM** | Triton、SGLang、自定义 ServingProvider | 运行时、网关与弹性可替换；平台不直接实现推理引擎 |
| 推理入口 | Gateway API Inference Extension | 兼容现有 Gateway 实现 | 其他模型感知路由 | 模型感知路由是可选能力，不绑定某个 Gateway 产品 |
| 加速器切分 | AcceleratorProvider＋DRA/设备插件适配 | **厂商整卡插件为基础基线；HAMi、GPUStack Operator 为共享/分区组合 PoC 候选** | 厂商 device plugin、DRA 原生驱动 | 明确隔离等级与能力差异，不以资源名映射冒充统一 |
| 数据缓存 | DataRuntime/CacheProvider | 本地缓存 + 分布式缓存（Fluid/Alluxio/JuiceFS 择一） | 并行文件系统加速层 | 缓存不是 Dataset 本身，须支持命中、容量、一致性与淘汰观测 |
| 血缘 | 内部 LineageRecord＋开放交换 | 内部事实源 | OpenLineage 适配 | 内部资产事实源与外部血缘交换解耦 |
| 可观测 | OpenTelemetry/Prometheus 兼容接口 | 用户既有或可替换后端 | — | 指标、日志、追踪、事件关联；高基数遥测不写入内核事务库 |
| 成本 | CostProvider | 集群内成本分配（OpenCost 类） | 云账单、企业财务系统适配 | OpenCost 是成本分配来源之一，不等于预算与财务事实源 |
| 镜像分发 | DistributionProvider | Registry 预热 | Dragonfly 等 P2P | 镜像分发与训练数据缓存分开建模 |

> **"首个参考实现"的含义**：仅表示该实现是当前排期与 Conformance 的第一目标，**不构成内核依赖，也不排除替代**。这是对 V5.0 的修正——把全部实现并列"可选"会让方案无法排期。

### 2.2.1 GPUStack 三层借鉴与去重决策

| 来源 | 已公开的机制 | HNB 吸收方式 | 不复制/不默认安装 |
|---|---|---|---|
| GPUStack 主项目 | Server/Worker、模型元数据资源估算与放置、模型服务、实例、Benchmark/Auto Tune | 借鉴算法与产品体验；Serving Pack 内实现模型规划，复用既有 Agent | 第二套用户、租户、数据库、中心调度/管理面 |
| GPUStack Operator | Kubernetes 设备发现、按厂商设备管理、InstanceType 与 Kueue 调度资源构建 | 重点候选；以 Accelerator/Scheduling Provider 接入或选择性复用实现 | 不和另一组件争抢同一设备、队列或原生对象 |
| GPUStack Runtime | 统一设备检测与工作负载运行接口 | 候选适配器/选择性复用，多厂商能力矩阵独立认证 | 不强制整体 Python 服务、不将支持列表视为认证 |

官方公开文档核对：GPUStack [架构](https://docs.gpustack.ai/latest/architecture/)、[产品概览](https://docs.gpustack.ai/latest/overview/)、[模型部署](https://docs.gpustack.ai/latest/user-guide/model-deployment-management/)、[基准测试](https://docs.gpustack.ai/latest/user-guide/benchmarking/)；[Operator 架构](https://github.com/gpustack/gpustack-operator/blob/main/docs/getting-started/architecture.md)、[Operator README](https://github.com/gpustack/gpustack-operator)、[Runtime README](https://github.com/gpustack/runtime)。这些链接是公开能力参照（2026-12-11 查询），latest/main 是滚动文档，进入实现前必须固定 tag/commit、许可证、SBOM 和实际能力。没有进行源码级移植审计或环境测试。

### 2.2.2 其他机制参照

| 参照 | 吸收的机制 | 边界 |
|---|---|---|
| Crossplane | 声明式组合和 Provider | 不引入第二控制面 |
| Karmada / MultiKueue | 跨集群放置与作业派发 | 按 workload 类型唯一所有者，不默认安装 |
| KAI / Koordinator | 装箱、混部、隔离 | 仅认证后的调度候选 |
| Harvester/Longhorn、Canonical MicroCloud | 计算、存储、网络联合生命周期、自动组装 | 借鉴融合方法，不引入虚拟化或更换底座 |
| K3s | 极简交付及可关闭组件 | 不替换现有认证 Kubernetes |
| HolmesGPT | 多数据源诊断、主动健康分析 | 只读工具与建议，不接入其代码修改能力 |
| Argo Rollouts、Renovate | 渐进发布、依赖更新提示 | 复用现有升级链；正式补丁、人工授权 |

公开参考：[Crossplane](https://docs.crossplane.io/)、[Karmada](https://karmada.io/)、[MicroCloud](https://canonical.com/microcloud)、[Harvester](https://harvesterhci.io/)、[HolmesGPT](https://github.com/HolmesGPT/holmesgpt)、[Argo Rollouts](https://argoproj.github.io/argo-rollouts/)、[Renovate](https://docs.renovatebot.com/)。除上述 GPUStack 与 HolmesGPT 文档核对外，其余为前轮讨论的机制参考，不宣称已核验最新版本。

### 2.3 官方参考资料

- [KubeSphere LuBan Architecture](https://www.kubesphere.io/docs/v4.1/01-intro/02-architecture/)
- [KubeSphere Extension Development Guide](https://dev-guide.kubesphere.io/extension-dev-guide/en/)
- [Red Hat OpenShift AI Overview](https://www.redhat.com/en/resources/openshift-ai-overview)
- [Kubeflow Trainer](https://www.kubeflow.org/docs/components/trainer/)
- [KServe](https://kserve.github.io/website/)
- [Kueue](https://kueue.sigs.k8s.io/docs/overview/)
- [Volcano](https://volcano.sh/en/docs/)
- [Kubernetes Dynamic Resource Allocation](https://kubernetes.io/docs/concepts/scheduling-eviction/dynamic-resource-allocation/)
- [Gateway API Inference Extension](https://gateway-api-inference-extension.sigs.k8s.io/)
- [OpenCost](https://www.opencost.io/docs/)
- [OpenLineage](https://openlineage.io/docs/)
- [Fluid](https://fluid-cloudnative.github.io/)
- [HAMi](https://project-hami.io/)
- [NVIDIA GPUDirect Storage](https://docs.nvidia.com/gpudirect-storage/)
- [NVIDIA NCCL Tests](https://github.com/NVIDIA/nccl-tests)
- [OpenTelemetry](https://opentelemetry.io/docs/)
- [Dragonfly](https://d7y.io/docs/)

> 选型说明：以上是能力与接口参照，不是默认安装清单。每个实现进入认证目录前，仍须验证版本、许可证、国产软硬件兼容、离线交付、资源开销、升级与退出路径。

---

## 3. 目标架构与领域边界

### 3.1 一核、三机制、四能力域、N 个扩展

```mermaid
flowchart TB
    U[统一门户 / CLI / API / 场景工作台]
    K[微内核: 身份策略 / 能力契约 / 执行状态 / 事件审计]
    U --> K
    K --> C[能力组装]
    K --> F[资源协同]
    K --> A[目标侧自治]
    C & F & A --> P[可组装能力域]
    P --> P1[云原生与应用交付]
    P --> P2[AI 工程与算力服务]
    P --> P3[融合资源与基础设施]
    P --> P4[运营与智能运维]
    P1 & P2 & P3 & P4 --> R[Provider / Agent / Runtime]
    R --> D[CPU / GPU / NPU / Storage / Fabric]
```

五层分别为体验、内核、机制及能力包、适配执行、资源/数据面；三机制是已有契约的组合，不额外要求常驻进程。原四平面（应用市场、统一制品存储、运行治理、AI Extension Plane）继续作为能力/产品视图，不新增第五平面。AI-Ops 属于可选运营能力，不进入核心。业务流量、训练样本、NCCL、推理 Token、指标批量管道直达目标数据面。

### 3.2 微内核最小职责

| 公共职责 | 最小必须实现 | 外置或按需 |
|---|---|---|
| Identity & Policy | 身份/租户上下文、授权判定、策略执行契约 | 行业审批、身份适配、复杂报表 |
| Capability Contract | 能力/目标最小注册、发现、版本协商、生命周期与制品引用契约 | 复杂依赖组装策略、完整目录、应用市场 |
| Execution & State | 最小 Operation 状态机、幂等、事务、Owner fencing、可靠任务交接 | 各领域执行计划、具体升级与资源协调 |
| Event & Audit | 可靠投递/重放契约、最小审计及证据引用 | 领域投影、遥测、成本聚合、AI 运维 |

既有八项服务不必物理重构；按上述四类职责归并，内核内只保留不可替代的最小实现，领域 Catalog、投影、制品服务按 Profile 启用。审计与授权不能因扩展未安装而失效。禁止强制新的消息系统、服务网格、数据库或独立微服务来实现逻辑分层。

### 3.3 内核负清单

以下能力默认不得进入内核二进制或内核必启依赖：

- GPU/NPU 设备插件、MIG、HAMi-core、厂商驱动；
- Kubeflow、JobSet、Ray、MPI、KServe、vLLM、Triton、SGLang；
- Kueue、Volcano 或其他具体调度器；
- Multus、SR-IOV、RDMA 与具体 CNI；
- 具体 CSI、阵列 REST、对象存储与缓存系统；
- OpenCost、OpenLineage、Notebook、实验追踪；
- 边缘自治组件、AI Copilot 与具体模型；
- 仅某类客户需要的审批、报表与行业合规逻辑。

若某项能力必须进入内核，提案必须证明：所有最小部署都需要它、无法通过稳定 SPI 隔离、其加入不改变未启用扩展时的核心语义，并同时给出资源预算与退出方案。

### 3.4 CapabilityPack、PackRelease 与 PackInstallation

| 对象 | 含义 | 事实特征 |
|---|---|---|
| CapabilityPack | 能力包的逻辑身份与兼容契约 | 稳定名称、Owner、API/SPI 范围 |
| PackRelease | 某一不可变版本制品 | OCI digest、签名、SBOM、依赖、权限、迁移与测试证据 |
| PackInstallation | 某目标上的安装实例与期望状态 | 目标 UID、版本、配置版本、启停意图、实际健康与投影状态 |

**按需加载的实现原则**：

1. 后端扩展按职责、风险与生命周期采用 §3.8 混合运行形态；第三方不可信代码不得进入内核进程；运行中资源依赖的控制器不得无条件休眠；
2. Provider 可位于管理侧或目标侧，目标侧 Agent 支持断连与重连；
3. UI Extension 可按签名清单动态加载，但必须受版本、权限、CSP 与故障隔离约束；
4. 不把 `.so`/进程内插件热加载作为跨语言、跨版本的公共机制；
5. 已发布的运行期扩展启用不得重启内核；编译期可信模块的版本改变属于正式内核发布；内核升级不得强制升级所有兼容扩展；
6. 扩展异常不得导致身份、审计、既有应用查询与其他 Pack 失效。

### 3.5 PackRelease 最小清单

```yaml
apiVersion: hnb.io/v1alpha1
kind: PackRelease
metadata:
  name: ai-training
  version: 1.0.0
spec:
  digest: oci://registry.example.com/hnb/ai-training@sha256:...
  kernelCompatibility: ">=5.1 <6.0"
  contracts:
    provides: ["aijob.v1", "training-provider.v1"]
    requires: ["runtime-target.v1", "scheduling-intent.v1"]
  permissions:
    management: ["aijobs.read", "aijobs.submit"]
    target: ["jobsets.manage"]
  resources:
    managementRequests: {cpu: "200m", memory: "256Mi"}
    managementLimits: {cpu: "1", memory: "1Gi"}
  dependencies: []
  migrations:
    preflight: true
    rollback: "documented"
  lifecycle:
    healthChecks: ["ready", "projection-lag", "provider-heartbeat"]
    drainPolicy: "stop-admission-first"
  supplyChain:
    signatureRequired: true
    sbomRequired: true
    offlineBundle: true
  conformance:
    evidenceLevels: ["lab", "functional", "production"]
```

该示例表达契约，不要求立即采用相同 CRD 名称。关键是所有 Pack 使用一致的生命周期、权限、资源与证据模型。

### 3.6 生命周期与故障语义

```text
Discover → Verify → Resolve → Install → Enable
                                  ↘ Degrade / Upgrade / Disable → Uninstall
```

- **Install**：制品与控制器就位，不等于向租户开放；
- **Enable**：完成目标能力协商并开放业务入口；
- **Disable**：先停止新请求与新准入，再按 drainPolicy 处理控制面；不默认驱逐运行中负载；
- **Uninstall**：必须检查残留 CR、finalizer、Webhooks、CRD、数据与第三方 Owner，不能简单删除 Deployment；
- **Degrade**：Provider 断连或投影落后时明确展示，不将缓存状态伪装成实时状态；
- **Upgrade/Disable/Uninstall**：均须有预检、影响分析、回滚或不可回滚说明与证据。

### 3.7 本版明确不纳入的范围

以下路线在 V5.1 中**不设计、不排期、不承诺**，与 V4.0 §0.4 的冻结结论一致：

| 排除项 | 原始拒绝理由 | V5.1 判定 |
|---|---|---|
| 虚拟化 / KubeVirt 作为运行时形态 | V3.8.x 已认证 Ubuntu 24.04 / Rocky 10.1 + kubeadm + K8s 1.36.x；引入虚拟化需重建认证矩阵与 certified 证据 | **维持排除** |
| CAPI 作为平台写入口 | 与"管理动作受治理"的执行链冲突 | 维持排除；可作为某个 Provider 的内部实现（§4.2） |
| Kamaji 作为管理集群控制面 | 微内核 + Provider 模型；T0 不硬依赖具体控制面实现 | 维持排除 |
| k0s 作为管理集群发行版 | 换底座推翻 certified 证据 | 维持排除 |
| 裸金属独立业务门户 | 应与现有 RuntimeTarget 供给层统一，不另建事实源 | 排除门户，保留供给层接入 |

> **为什么 V5.0 的"VirtualizationProvider 不新增第四种 RuntimeTarget"不能成立**：V4.0 拒绝虚拟化的理由不是"分类装不下"，而是"会推翻现有 certified 认证证据"。把 KubeVirt 包装成 KubernetesTarget 上的 Provider，只回答了"放在哪一层"，没有回答"认证矩阵与证据体系如何重建"。在 V1 生产门禁未通过、智算五层全空白的当下，引入一条需要重建认证体系的路线会直接分散门禁资源。因此本版撤销该决议。
>
> **若未来确需虚拟化**：应通过完整架构决议变更（而非普通 change）重新论证，并给出认证矩阵重建成本、证据复用方案与对 V1 门禁的影响评估。不得以"装个 Pack 就有了"的方式绕过。

---

### 3.8 混合扩展运行与按需加载

| 形态 | 适用条件 | 运行与退出约束 |
|---|---|---|
| 静态可信模块 | 极简公共功能、编译期审查 | 仅正式版本更新；禁动态注入 |
| 声明式扩展 | UI、模板、规则、映射 | 只加载数据，schema/签名校验，禁止任意代码 |
| 任务型扩展 | 诊断、迁移、备份、评估 | 事件触发，限时限资源，完成即释放 |
| 共享扩展宿主 | 同信任域低风险 Provider | 独立宿主非内核，权限/队列隔离；不能保证强故障隔离时拆进程 |
| 独立进程/控制器 | 常驻协调、高风险/第三方代码 | 独立身份、资源限额、健康和退出 |
| 外部连接器 | 已有存储/网关/观测/模型服务 | 复用，明确认证及所有权，不重复部署 |

Pack 声明 `executionMode`、`activationTriggers`、`idlePolicy`、`trustClass`、`resourceBudget`、`ownedResources`、`requiredForLiveWorkloads`；任务型模块允许零独立常驻开销。无业务依赖且无 finalizer/迁移/在途 Operation 才允许休眠；恢复后对账重放。Go 现有模块、HTTP/gRPC/OCI 为首选；WASM/WASI 仅为未来受限计算候选。禁止 `.so` 任意热加载。UI 扩展采用签名 manifest、CSP、隔离 iframe 或受控可信组件，不能获得宿主特权。

### 3.9 Capability Composer：自适应能力组装

能力依赖不等于组件依赖。Pack 声明 `provides`、`requires`、`optional`、`conflicts`、`scope`、版本区间、资源预算及认证环境；Composer 基于目标 CapabilitySnapshot（含 freshness）、用户 Profile 与现有组件发现求解最小满足集合。强约束先过滤（兼容、安全、授权、Owner、版本、容量、离线制品）；软目标再按已存在可复用、常驻成本、性能、维护成本稳定排序；同输入应给出可重现结果。

```yaml
kind: CapabilityIntent
spec:
  profile: ai-inference
  required: [accelerator.allocate, model.serve, network.expose]
  optional: [accelerator.share, model.cache, inference.autoscale]
  constraints:
    offline: true
    reuseExisting: true
    maxResidentCostRef: minimal-budget
```

流程：发现 → 规范化能力 → 求解依赖/冲突 → 生成候选与拒绝原因 → 计算影响/资源差异 → 人员或既有确定性策略授权 → 锁定 CompositionRelease（digest、版本、snapshot、依赖闭包、变更计划）→ Operation → 验证 → 失败补偿。禁止因环境变化静默替换已运行 Provider；新组合须显式审批/既有授权策略，AI 不能授权。

L1 部署按需；L2 运行按需（任务型启停、无依赖时休眠）；L3 环境自适应推荐/按授权规则组合。首期使用确定性图求解，不依赖 LLM。循环依赖/无解/认证过期返回原因，不进行半安装。外部已管理组件标注 external，不在卸载时误删。

### 3.10 场景化 Profile 与产品工作台

| Profile | 必需能力（逻辑） | 可选能力 | 主流程 |
|---|---|---|---|
| Minimal 容器 | 内核、目标、基础应用/制品 | 观测增强 | 接入→创建项目→应用部署 |
| 企业云原生 | 容器、治理、可观测、必要 HA | 多集群、备份、高级安全 | 接入→策略→发布 |
| AI 推理 | 设备、模型发布、Serving、API 暴露 | 共享、缓存、调优、AI Gateway | 选模型→评估→部署→获取 API |
| AI 训练 | 设备、作业、队列、基础观测 | Dataset、Fabric、Checkpoint、缓存 | 选规格→提交→监控→模型登记 |
| AI 超融合 | 按目标 HCI 档位组合通算/智算/存储/网络 | 训练、推理、FinOps、AI-Ops 按业务启用 | 发现→组装→联合验证→运行 |
| Edge | 边缘目标、交付、离线缓存 | 轻量推理（独立认证后） | 接入→下发→自治 |

Profile 是参数模板和能力约束，不是固定 Helm 清单或产品分叉。门户按已启用权限和能力动态展示应用、算力、模型、资源、智能健康工作台；显示候选配置、资源开销、拒绝原因和进度。无 AI Pack 时不展示相应入口。

## 4. 执行、事实源与 Read Model

### 4.1 四类路径分开治理

| 路径 | 典型动作 | 是否使用 Operation | 状态事实源 |
|---|---|---:|---|
| 平台管理动作 | 安装 Pack、升级、修改队列、批准模型发布、回收租约 | 是 | Operation＋对应领域对象 |
| 声明式提交 | 创建 AIJob、ModelService、Application 期望状态 | 提交流程使用一个短 Operation | 领域对象＋Owner 控制器 |
| 持续协调 | Reconcile、HPA、故障恢复、调度绑定、checkpoint 周期任务 | 否 | 原生对象/Provider＋Read Model |
| 高频数据面 | NCCL、RDMA、推理请求、训练 IO、指标日志批量采集 | 否 | 数据面系统与遥测后端 |

### 4.2 唯一 Owner 与开放原生治理

无旁路指受管字段的授权/审计和所有权不可绕过，不意味着所有 Kubernetes 请求必须经过 HNB 中心。四种模式按目标、命名空间/对象范围声明：

| 模式 | 权限和事实源 | 约束 |
|---|---|---|
| Observe | 只读发现，外部系统为事实源 | 不写入/接管 |
| Govern | 原生 kubectl/GitOps 保留写入，目标侧 RBAC/准入/审计约束 | 不与 HNB 同字段双写；证据覆盖不足不得宣称完整治理 |
| Adopt | 显式迁移指定对象与字段 | 预检、原 Owner 暂停、版本/CAS 确认、对账、失败恢复 |
| Manage | HNB 管理意图经 Operation，控制器持有原生子资源 | 外部不能绕过受管字段；紧急 Break-Glass 限时审计 |

Flux/GitOps 可作为受管 Provider 的内部实现，也可在 Govern 模式独立管理**非 HNB 所有字段**；不允许将 CAPI 解冻为 HNB 的平行写入口。原生工具的身份、策略、审计与租户边界必须验证。所有权冲突返回 `OWNER_CONFLICT`，不得抢夺。

### 4.3 可恢复的所有权交接协议

提交 AIJob、ModelService、Application 时使用短 Operation；交接不是一个时间戳，而是可恢复的协议。统一 `operationId/idempotencyKey/targetUID/objectUID/generation/ownerRef/ownerEpoch/specDigest`，在事实源中持久化；幂等键在租户+目标+操作作用域唯一。目标对象确定性命名/UID 对账，中心事务使用 outbox 或等价可靠机制；跨系统不假定原子事务。

| 状态 | 行为 | 恢复与验证 |
|---|---|---|
| Prepared | 校验权限、能力、配额预留、固化意图和预期 Owner | 重试复用同一键 |
| Dispatched | 创建/更新目标对象，记录 UID、generation 和预期 epoch | 请求超时先读回，不盲目重复创建 |
| Accepted | Provider 验证目标/版本并 CAS 获取 Owner epoch，写持久接管确认 | 旧 epoch 写入被 fencing 拒绝；并发仅一个成功 |
| Committed | 确认接管与资源状态，Operation 完成，记录审计 | 崩溃后重放确认；不能仅以请求发送成功作为完成 |
| Reconciling | Provider 写 status 和自有子资源；只观察 HNB 意图字段 | 状态不进入长时 Operation |

用户新变更使用新 Operation 与递增 generation；旧状态不得覆盖新状态。Provider 可修改其原生子资源及明确定义的自有字段，不可修改 HNB 所有 spec；建议变更写建议对象。`observedGeneration < generation` 返回 stale；5 分钟默认交接超时返回 `HANDOFF_TIMEOUT`，标记 degraded/unknown，先对账再补偿。不能因超时推断资源未创建。所有跨系统写入须验证有效 fencing token/目标版本；若原生系统不支持强制 fencing，则通过唯一写身份和串行所有者确保隔离，否则不认证多写入者。配额仅在确认无残留资源后释放。

验收：在每个状态注入崩溃、重复消息、网络分区、旧 Owner 迟到写、并发更新、删除/重建同名对象；要求无重复资源、无双写、无配额泄漏，无法判定时明确 unknown 并转人工对账。

### 4.4 AIJob 提交流程

```text
用户/模板提交 AIJob
  → 身份、配额、Dataset 策略、Provider 与 SchedulingIntent 预检
  → 固化 AIJob generation 与不可变引用
  → 短 Operation 完成首次下发并交接给 TrainingProvider（§4.3）
  → TrainingProvider 创建/协调 TrainJob、JobSet、MPIJob 或 Ray 资源
  → SchedulingProvider 执行准入与放置
  → Provider 事件进入异步 Read Model
  → 作业运行、恢复、弹性和指标不再产生 Operation
```

取消、暂停等用户管理动作可创建新的短 Operation；控制器自动重试与恢复不创建 Operation。

### 4.5 Read Model 必须满足的工程约束

- 事件包含目标 UID、对象 UID、generation、事件 ID、Provider 版本与采集时间；
- 消费者幂等，支持至少一次投递、去重、乱序处理与重放；
- 投影采用异步批量写入、背压与限流，不能反向阻塞目标 API Server；
- 投影记录 `lastObservedGeneration`、`observedAt`、`source` 与 `lag`；
- 读接口可返回 stale/unknown，而不是在断连时继续展示"健康"；
- 高频训练 step、日志与 Token 指标进入时序/日志系统，Read Model 只保存索引与摘要；
- Portal 不直接穿透查询所有业务集群，但可提供受控的实时诊断通道，并明确数据来源。

### 4.6 性能隔离

- 内核管理 API 与事件投影使用独立资源配额与队列；
- 大规模事件突发不得挤占登录、鉴权、审计与 Operation 提交；
- Provider 与 Agent 支持本地缓冲、批量上报与指数退避；
- 训练、推理、存储与 RDMA 流量直接走目标数据面；
- AI Copilot 只能生成建议或计划，不获得独立执行旁路。

---

### 4.7 目标侧自治、快慢环与故障退化

目标侧原生控制器/Agent 负责快环（调度、健康、已授权确定性恢复、弹性）；中心负责慢环（规划、组合、跨集群协调、分析）。Agent 缓存签名策略及限定授权（目标、对象、动作、配额、epoch、到期），离线只执行已授权操作；新授权、跨租户操作、权限扩大、未知状态资源回收一律禁止。授权到期停止相关写入，原生既有控制器按既定策略维持业务。分区恢复先对账、校验 epoch 与版本再重放，禁止重复副作用。

| 故障 | 退化行为 |
|---|---|
| AI-Ops/LLM 故障 | 禁用智能分析，保留健康/规则/人工运维 |
| 观测后端故障 | 状态 unknown，暂停依赖该信号的优化 |
| 中心不可用 | 既有数据面和原生协调继续；停止需要中心授权的新管理动作 |
| 单 Pack/Provider 故障 | 限流隔离该领域，停止接纳，保留必要原生控制器 |
| 全局状态不确定 | 仅允许受控恢复，显式人工维护 |

所有退化按故障域生效，不自动降低隔离或硬性业务要求。AI 只读慢环与确定性快环没有执行权限继承关系。

## 5. 通算、智算与 AI 超融合

### 5.1 统一的不是一种工作负载 CR，而是治理与资源语言

容器应用、AIJob 与 ModelService 的生命周期不同，不应强行合并成一个巨型 Workload CRD。平台应统一以下公共语义：

- Tenant / Project / Workspace / Environment；
- Identity / Role / Policy / Approval / Audit；
- ResourcePool / ResourceClass / Quota / Reservation / Lease；
- Image / Artifact / Dataset / ModelArtifact 的不可变引用；
- NetworkProfile / StorageProfile / SecurityProfile；
- SchedulingIntent / PlacementRequirements / DisruptionPolicy；
- Observability / CostAllocation / Evidence / Lifecycle。

各领域对象可独立演进，但引用同一套公共对象与标识。

> **与既有实现的关系**：三级配额链（租户→工作空间→命名空间）已在代码中实现，`core.Quota` 含 `VGPU/VRAM/GPU`。本节的 ResourcePool/ResourceClass 是**治理视图的补充**，不是替换既有配额模型；异构部分按 §7.3 的结构化模型演进，旧字段保留为兼容视图。

### 5.2 工作负载与运行目标映射

| 工作负载 | 领域对象 | RuntimeTarget | 可选 Provider | 与 AI 的统一关系 |
|---|---|---|---|---|
| 长运行容器应用 | Application/CompositionRelease | KubernetesTarget、ContainerEngineTarget、EdgeRuntimeTarget | 现有交付 Provider | 共享租户、配额、网络、存储、制品与成本 |
| 通用批处理/HPC | BatchJob 或 AIJob(kind=batch) | KubernetesTarget | Job/JobSet/MPI 等 | 共享队列、调度与资源池 |
| AI 训练/微调/评测 | AIJob | KubernetesTarget | Trainer V2、JobSet、MPI、KubeRay | 增加 Dataset、checkpoint、ModelArtifact 与加速器语义 |
| 在线/离线推理 | ModelService | KubernetesTarget | KServe 与其他 ServingProvider | 共享模型发布、网关、弹性、SLO 与成本 |
| 裸金属节点供给 | NodePool/NodeClaim | 现有 RuntimeTarget 的供给层 | 可选 BareMetalProvider | 为通算或智算提供节点，不单独建立业务门户 |

### 5.3 AI 超融合三级定义

| 档位 | 必备能力 | 可使用的宣传口径 | 不得声称 |
|---|---|---|---|
| HCI-L1 管理级融合 | 统一身份、租户、资源目录、配额、策略、可观测与成本；容器＋AI | 通智统一管理平台 | 完整基础设施超融合 |
| HCI-L2 资源池级融合 | L1＋CPU/GPU/NPU/内存/存储容量统一池化、队列、拓扑、弹性与回收 | 通智一体资源池平台 | 默认具备存储 HA 或全栈 HCI |
| HCI-L3 基础设施级融合 | L2＋计算/存储/网络协同供给，定义故障域、扩容、升级、备份与联合 SLO | AI 超融合基础设施平台 | 未实测的性能、隔离与容错承诺 |

> **对 V5.0 的修订**：V5.0 的 L3 定义含"虚拟化协同供给"，随虚拟化路线移除。L3 改为**计算＋存储＋网络**协同供给，仍要求联合故障域、扩容、升级、备份与联合 SLO 的证据。这不降低 L3 门槛——只是不再以虚拟化为必要条件。

建议产品路线：**先稳定达到 HCI-L2，再按客户场景选择 HCI-L3**。L3 不应成为 AIJob 与 ModelService 的硬前置，否则会拖慢智算闭环。

### 5.4 统一资源池与资源类别

- `ResourcePool`：一组具有共同故障域、网络、存储与调度策略的资源；
- `ComputeClass`：如 general-cpu、high-memory、gpu-training、gpu-inference；
- `AcceleratorClass`：设备型号、驱动/runtime 代际、互联与隔离能力；
- `StorageProfile`：性能、协议、持久性、快照、配额与数据服务；
- `NetworkProfile`：管理/存储/计算互联/业务出口、带宽与隔离；
- `Reservation/Lease`：预留、期限、续期、抢占与回收。

资源池是治理视图，不替代 Kubernetes Node、Device、PVC 等底层事实。容量必须标明物理、可分配、已分配、实际使用与超售口径。

---

### 5.5 Resource Fabric：从资源目录到协同供给

统一物理设备、逻辑设备、InstanceType（资源规格视图）、ResourcePool。ResourcePool 记录容量与故障域，不复制底层设备账本；InstanceType 表达 CPU/内存、设备及显存、拓扑、网络/存储要求与版本，自动从有效快照生成候选，管理员可固化受认证规格。不同厂商设备不做无依据的性能折算。

联合资源申请：解析需求→能力/拓扑预检→全局选择目标→队列准入→有期限预留→目标原生分配→实际读回→确认 Lease→运行/归还。每个后端只有一个事实源；预留有 TTL、幂等键、ownerEpoch 与补偿状态。跨存储、网卡、GPU 无全局事务假设，失败释放已持有资源；无法确认释放则隔离并对账。配额预留与实际占用区分，计量物理/逻辑、已预留、已分配、实际使用、可放置容量和碎片；unknown 不按零。

跨集群：中心基于新鲜容量、拓扑、数据位置、授权、成本、故障域选择候选目标，目标端再次准入，防止全局快照超卖。首期一个作业只派发一个集群，不将多个集群 GPU 伪装成低时延同一互联域；MultiKueue/Karmada 可作为后续候选，禁止同一 workload 重复派发。断连后不盲目跨集群重新执行有副作用工作负载；需 lease/fencing 或人工确认。

### 5.6 HCI-L3 联合交付与物理形态

支持计算/存储共节点、独立资源池、本地 NVMe 缓存+外部共享存储、客户已有 SAN/NAS/对象存储四类组合。L3 的必要条件是联合供给、共同故障域与恢复计划，而非强制共节点或虚拟机。扩容联合检查计算余量、存储重平衡、网络带宽与业务 SLO；节点维护前确认副本、训练 checkpoint、推理 drain、存储冗余与回滚。分别验证管理、资源及基础设施档位。当前不承诺传统 VM HCI。

### 5.7 算力即服务与 ComputeInstance

新增为领域层的候选 `ComputeInstance`，复用 Application/容器生命周期、ResourcePool/InstanceType、配额、Lease、存储、网络、审计；不是第四类 RuntimeTarget，也不是 VM。支持 CPU/GPU 开发实例、Notebook、交互式微调环境；训练作业仍由 AIJob、模型服务仍由 ModelService 承担。访问通过短期凭证及受控 SSH/终端，默认关闭公网入口，租户隔离、到期通知、宽限期、回收和持久卷保留策略明确。容器隔离不等于 VM；不可信租户按现有隔离认证边界部署。

## 6. AI 全生命周期完善

### 6.1 完整业务闭环

```text
资源申请/模板
  → 开发环境与数据连接（可选）
  → Dataset 注册、版本固定与访问授权（可选但可追溯）
  → AIJob 提交、排队、调度、训练、checkpoint、恢复
  → ModelArtifact 候选登记与评估
  → ModelRelease 审批/签名/发布
  → ModelService 部署、灰度、弹性与推理网关
  → 服务 SLO、Token 成本、资源回收与资产下线
```

任何阶段都可独立进入：已有模型的用户可跳过训练，已有数据的用户可跳过平台数据登记；跨阶段引用必须保留不可变版本与审计。

### 6.2 AIJob 与 WorkloadIntent

将 V4.0 的通用 `Job` 更名为 `AIJob`，避免与 Kubernetes `batch/v1 Job` 混淆。AIJob 表达用户意图，不复制所有框架字段：

```yaml
apiVersion: ai.hnb.io/v1alpha1
kind: AIJob
metadata:
  name: llm-finetune-001
spec:
  task: finetune                 # train/finetune/evaluate/batch/custom
  runtimeRef: pytorch-runtime-v1
  imageRef: oci://...@sha256:...
  entrypoint: ["python", "train.py"]
  datasetRefs: []                 # 默认可选，由策略决定是否强制
  resources:
    replicas: 8
    accelerator:
      class: gpu-training
      count: 1
      memory: 60Gi                # 兼容字段：最低需求；规格选择见 §7.3
      compute:
        value: 100
        unit: percent
      sharing:
        mode: partition           # 与 §7.3 枚举一致，必填
        isolation: hardware       # hardware/software/none/unknown
        isolationPreference: preferred   # required/preferred
      topology:
        sameNode: true
        sameNVLinkDomain: preferred
  schedulingIntentRef: distributed-training-v1
  checkpoint:
    policyRef: checkpoint-standard
  timeout: 168h
  priorityClass: research-normal
```

> **对 V5.0 的修正**：V5.0 示例写 `isolation: hardware-preferred`，与 §7.3 的枚举 `hardware/software/none/unknown` 冲突；且缺 `sharing.mode`。本版拆为 `isolation`（实际等级）＋`isolationPreference`（required/preferred），并要求 `sharing.mode` 必填，与 §7.3 完全对齐。

框架特有参数通过经过版本化的 `runtimeConfig` 或 Runtime 模板传递，平台只验证大小、结构与敏感信息，不假装理解所有框架语义。

### 6.3 TrainingProvider 契约

TrainingProvider 至少声明：

- 支持的 task、API 版本、Runtime 与框架版本；
- 单机/多机、角色模板、弹性与暂停能力；
- 状态映射与终态判定；
- 失败分类、整组/局部恢复、最大重试与退避；
- checkpoint 是应用自管、框架协助还是 Provider 协助；
- 日志、训练指标、Profiler 与事件来源；
- 目标 CRD 版本、OwnerReference、finalizer 与垃圾回收；
- 能力不支持时的明确原因码。

优先实现 Trainer V2/TrainJob 适配，以降低框架适配面；对 Trainer 未覆盖或客户已有体系，再启用 JobSet、MPI、KubeRay 等 Provider。AIJob 是平台统一入口，不要求抹平原生 API 的高级能力。

### 6.4 Dataset 与数据访问

Dataset 至少包含：

- 逻辑名称、不可变版本、来源 URI、格式、大小、对象数与校验和；
- Owner、租户/项目、访问控制、数据分级与保留策略；
- 存储后端、区域/故障域、加密与凭证引用；
- Schema/样本统计等可选元数据；
- 数据质量、敏感级别与合规标签；
- 缓存与血缘引用。

约束：

1. 作业引用 Dataset 时固定版本与校验和；
2. Dataset 可引用块、文件或对象存储，不等于一个 PVC；
3. 无数据集作业默认允许；行业模板可设置 `datasetRequired=true`；
4. 外部受管数据集可只登记元数据，不强制复制数据；
5. 删除 Dataset 版本前检查运行中作业、模型血缘与保留策略；
6. 数据凭证使用 SecretReference/工作负载身份，不进入 AIJob 明文与血缘事件。

### 6.5 CacheRuntime 与分发

将 V4.0 的"数据集预热至节点本地"扩展为独立 CacheProvider：

| 模式 | 适用场景 | 必须暴露的状态 |
|---|---|---|
| 节点本地缓存 | 小数据集、高重复读取、可承受多副本 | 节点、容量、版本、命中率、淘汰、完整性 |
| 分布式数据缓存 | 多节点共享、大规模训练、弹性缓存 | Runtime 健康、缓存比例、吞吐、后端压力、数据一致性 |
| 并行文件系统/加速层 | 高吞吐共享训练数据 | 挂载路径、配额、I/O 吞吐与元数据时延 |
| 镜像 P2P/预热 | 大量节点同时拉起训练或推理镜像 | 镜像 digest、节点覆盖、分发时长、回源流量 |

预热管理动作可走 Operation；缓存 Runtime 的逐块加载、淘汰与指标上报不进入 Operation。缓存未命中必须可回退源站，且不能改变 Dataset 版本语义。

### 6.6 Checkpoint 与容错

CheckpointRecord 至少包含：

- AIJob UID、运行代次、训练 step/epoch、框架与模型版本；
- 对象 URI、大小、分片清单、校验和、完成时间与保留策略；
- 优化器、学习率调度器、数据游标、随机状态等是否包含；
- 原子发布状态：writing → validating → complete → expired/deleted；
- 恢复兼容性、最近验证结果与恢复演练证据。

恢复原则：

1. 存储快照只保护卷状态，不自动等价于训练一致性 checkpoint；
2. 只有 `complete` 且校验通过的 checkpoint 可用于自动恢复；
3. 单卡/单 Pod 故障后，按框架 FailurePolicy 选择整组重启或框架支持的局部恢复；
4. 平台不得把分布式训练描述为"把单个进程迁到另一张卡"；
5. 区分不可重试错误（代码、数据、权限）与可重试错误（节点、网络、设备）；
6. 恢复后验证 global step、数据位置、模型指标与重复样本风险；
7. 至少每季度或每个生产版本执行一次真实恢复演练。

### 6.7 模型资产、发布与服务分离

| 对象 | 职责 | 关键状态 |
|---|---|---|
| ModelArtifact | 训练或外部导入的不可变模型制品 | draft/registered/archived |
| ModelEvaluation | 质量、安全、兼容、性能与偏差评估 | running/passed/failed |
| ModelRelease | 允许在某环境使用的发布版本 | proposed/approved/published/withdrawn |
| ModelService | 一个模型服务的期望运行状态 | pending/progressing/ready/degraded |
| ModelEndpoint | 实际访问入口与路由状态 | active/draining/offline |

模型登记不等于批准，批准不等于部署，部署不等于全量发布。训练成功可以生成 ModelArtifact 候选，不得直接获得生产流量。

### 6.8 ModelService 与 ServingProvider

ModelService 至少声明：

- ModelRelease 引用、模型格式与校验和；
- ServingRuntime 及版本，如 vLLM、Triton、SGLang 或自定义；
- 单机/多机、张量/流水并行等运行时配置；
- CPU、内存、加速器、网络与模型缓存需求；
- 副本、最小可用、弹性与 scale-to-zero 策略；
- 滚动/金丝雀/蓝绿、流量权重与回滚；
- 认证、限流、配额、审计与内容安全策略引用；
- TTFT、TPOT、端到端时延、吞吐与错误率 SLO。

ServingProvider 负责把上述意图翻译为 KServe 或等价原生资源。推理引擎的原生参数通过版本化 RuntimeProfile 暴露，不能塞入内核。

### 6.9 推理网关与弹性

- Gateway API 继续作为规范；模型感知路由通过 Gateway API Inference Extension 或 Provider 等价能力接入；
- 支持按模型、LoRA/适配器、租户、优先级、SLO 与成本路由，具体能力须协商；
- 在线推理可依据 QPS、排队时延、TTFT/TPOT、KV Cache 压力与 GPU 利用率组合扩缩；
- HPA 不得只按 CPU 判断大模型服务容量；
- 多机推理必须同时验证模型加载、网络拓扑、故障恢复与滚动升级；
- 对长请求，缩容与滚动升级需要连接 drain，不能只以 Pod Terminated 判断完成。

### 6.10 AI 可观测与经济性

作业视角至少覆盖：排队时长、启动时长、step 时间、samples/s、tokens/s、loss、通信/数据/计算占比、GPU 利用率、显存、checkpoint 耗时、故障与恢复、有效训练 goodput。

推理视角至少覆盖：请求量、并发、输入/输出 Token、TTFT、TPOT、端到端 P50/P95/P99、队列时延、吞吐、错误率、KV Cache 命中/占用、模型加载时间、副本数与单位百万 Token 成本。

资源视角继续保留 ACCEL-005 三口径，并增加：碎片化、可调度但未可放置容量、隔离模式、通信域与成本归属。

---

### 6.11 模型目录、RuntimeProfile 与兼容性

借鉴 GPUStack 的模型目录和引擎管理机制：模型元数据、引擎版本、镜像 digest、精度、量化、并行能力、芯片/驱动、API 协议、探针、指标及许可证独立版本化。以 vLLM 为首个 Serving Runtime，SGLang、llama.cpp、Triton、TensorRT-LLM、MindIE 等为候选；仅通过组合认证后显示可部署。模型来源可为外部仓库、对象存储、本地文件或 OCI 引用，必须锁定摘要和访问授权。不得因目录更新自动升级已部署运行时。远程代码加载默认禁用，确需开启须审查与授权。

### 6.12 Model Resource Estimator 与模型感知规划

Serving Pack 的内部任务模块，不进入内核。输入：模型摘要/架构/参数/量化/层数/KV heads、上下文、并发、目标 TTFT/TPOT、运行时版本、并行约束、设备快照、价格和拓扑。先计算权重、KV Cache（常规 attention 可按 2×层数×KV heads×head dim×有效 token×每元素字节估算）、运行时、通信缓冲与安全余量；MLA/MoE、量化、分页缓存按 Runtime 专用估算，不将理论总显存当可部署证明。校验逐设备分片、TP/PP/DP/EP 能力及互联；输出候选、上下界、假设、未知项和拒绝原因。模型启动、压力测试、实际显存回读后校准。

```text
ModelService 意图 → 元数据/兼容过滤 → 资源估算 → 候选引擎/并行/规格
 → 性能/成本/缓存/拓扑评分 → 用户确认或确定性授权
 → Kueue/原生调度与设备分配 → readiness + SLO 验证
```

Binpack/Spread/Performance/Cost/Locality/Energy 为 HNB 规划策略候选，硬约束优先，缺失数据不得伪造评分。Planner 只产出规划，不绑定 Pod、不抢占设备，不与 kube-scheduler 重复。保留用户手选及原生高级参数。首期仅认证 KubernetesTarget；轻量 ContainerEngineTarget 直达 Agent 的推理路径须独立 ADR 和安全/设备/升级认证，不作为本版生产前置；Edge 同理。

### 6.13 模型分发、权重缓存与 KV 状态

模型制品源→集群权重缓存→节点 NVMe 权重缓存可按需组合；校验摘要、访问控制、磁盘限额、淘汰、预热、回源和冷/热启动测试。运行时 KV Cache 是独立的请求状态，不是权重缓存的下一层必选实现；共享 KV 仅在引擎版本、租户隔离、网络、路由和数据清除验证后启用，默认关闭。权重缓存命中只作软放置目标，不突破故障域或资源硬约束。

### 6.14 AI Benchmark / AutoTune 与性能知识库

可选任务型能力，复用现有证据目录及观测系统，不另建常驻控制面。依据 GPUStack 的 Benchmark/Auto Tune 体验设计：在明确授权的测试环境探索并发、请求速率、精度、并行、批处理等参数；生产服务仅做被动观测和建议，压测/参数应用由人员单独批准。记录数据集/请求分布、输入输出长度、并发、模型/芯片/驱动/引擎/配置 digest、TTFT/TPOT/P99、吞吐、功耗、成本、失败与置信区间。以满足 SLO 的有效吞吐和成本为目标，不以单一 GPU 利用率判断成功。

性能知识键 = 模型摘要 × 设备/拓扑 × 驱动/固件 × 引擎版本 × 精度/并行 × 负载分布 × 参数。复用经过验证的近似配置时标注差异，变化触发重验；不跨芯片无依据外推。调优输出为建议/候选配置，正式变更经人员授权与 Operation。

### 6.15 模型 API 工作台与统一网关

模型工作台提供模型选择、资源预测、候选方案、启动状态、API/Playground、性能与成本、版本发布/撤回。基础 Gateway 与 AI 语义复用同一授权体系；模型/版本路由、API Key、RPM/TPM、流式请求、负载感知、Token 计量按实际能力开放。Higress 等为可选实现，不是默认依赖；密钥只显示一次/短期授权、可撤销、不写日志。灰度及故障切换不得改变模型合同与数据边界。

## 7. 调度、加速器、Fabric 与存储

### 7.1 调度责任链

```text
AIJob / ModelService / Application
  → SchedulingIntent 解析与能力协商
  → Admission Owner（0..1：队列、配额、公平共享、成组准入）
  → Placement Owner（每类 Pod 明确 schedulerName 与拓扑插件）
  → Device/Network/Storage Provider 完成资源绑定
  → Read Model 记录原因码、耗时与实际结果
```

**选型立场（对 V5.0 的修正）**：

1. **首个实现优先 Kueue**：不替换 `kube-scheduler`，只承担 Workload 准入、队列、配额与公平共享，侵入最低，符合"不改 K8s 基线"原则；
2. **Volcano 或 KAI 作为高级实现候选**：仅在确需完整 gang 调度、DRF 与抢占栈时引入，且必须显式 `schedulerName`；
3. 默认只启用一条已认证责任链；高级共存须逐 Pod 显式 `schedulerName`、Webhook 作用域与准入 Owner，完整组合通过独立认证，漏标拒绝而非静默走默认；
4. 两者对应不同 Pack，**但平台接口不得假装所有字段完全等价**——能力必须分项协商。

> 延续 Kueue 首个准入实现；HAMi、GPUStack Operator 等需与实际放置/分配模式组合认证（§7.9）。

### 7.2 冲突防护

- 每个工作负载记录 `admissionOwner`、`placementOwner` 与解析后的责任链版本；
- Webhook/Controller 仅处理带有本 Provider 标识的对象；
- 同一 Pod 只能由一个调度器绑定；
- 同一 workload 不得被 Kueue、Volcano 等多个准入门重复 Adopt；
- DRA 与传统 extended-resource 分配路径不得对同一设备同时生效；
- 调度能力停用时先停止新准入，不得直接删除 CRD/Webhook 导致既有对象失效；
- 抢占失败或设备不支持抢占时，回退为排队/显式释放，并展示真实原因；
- **DRA 资源回收能力须按目标版本验证**：不得假设 Pod 抢占必然释放 DRA 设备；仅在驱动、调度器、ResourceClaim 生命周期证明回收后启用，否则排队或显式释放。

### 7.3 AcceleratorRequest 结构化资源模型

```yaml
accelerator:
  class: nvidia-h100-sxm
  count: 2
  memory: 40Gi          # minimum 的兼容表达
  compute:
    value: 50
    unit: percent
  sharing:
    mode: partition       # exclusive/partition/timeslice/mps/mig/vendor
    isolation: hardware   # hardware/software/none/unknown
  topology:
    sameNode: true
    sameNVLinkDomain: preferred
  driverRuntime: cuda-13-compatible
```

处理规则：

1. `memory` 使用标准资源量，不在公共 API 固化 MiB 整数；
2. `compute` 允许 percent 或厂商单位，但必须由 Provider 声明是否可比较、可超售与可强制执行；
3. `count` 表示逻辑设备数量，是否对应整卡由 sharing mode 决定；
4. `class` 是能力标签，不把型号字符串硬编码进调度逻辑；
5. MIG、动态硬件分区、HAMi-core、时间片、MPS 等必须标注不同隔离等级；
6. 公共配额可按 AcceleratorClass＋物理卡当量＋显存等维度计量，但不得用一个 VGPU 数字跨厂商求和；
7. 现有 `GPU/VGPU/VRAM` 字段保留为兼容视图，通过迁移层转换，不再作为新 Provider 的唯一契约。

**资源量与分配语义（替代 V5.1 一律向下取整规则）**：

| 字段 | 语义 |
|---|---|
| minimum | 必须达到的最低需求，绝不向下取整 |
| preferred | 优选配置，低于偏好但不低于 minimum 时仅按明确策略允许 |
| maximum | 授权的硬上限，绝不突破 |
| reserved / allocated | 以实际可执行规格预留和记账；绑定前后对账 |
| usage | 实际计量，不替代预留或配额 |

内部显存以 byte 精确表达；Provider 声明单位和离散规格。若 minimum=40.5GiB，硬件支持 40/48GiB，则 40 不合格，48 只有在上限、配额、容量和用户/策略允许时可选，按 48 预留/记账；否则拒绝或排队。原 `memory` 字段作为最低需求的兼容语义（若旧 API 已有不同承诺，迁移必须明确映射，不静默变更）。计算百分比仅同一可比较设备/隔离模式内有意义；未知强制能力不得承诺。绑定前按实际规格校验配额，实际读回不匹配返回 `ACCEL_ALLOCATION_MISMATCH` 并补偿/隔离，不能以请求值掩盖超配。量化舍入、GiB/MiB/byte 换算、上限和迁移应有边界测试。

### 7.4 设备 Owner 与健康

- 每张物理设备记录唯一 AllocationOwner 与 ReconfigurationOwner；
- MIG 重配置、驱动升级、设备重置等硬件变更需 drain 相关分配并串行执行；
- 设备发现、容量广告、分配、健康诊断与指标采集可由不同组件协作，但 Owner 必须清晰；
- 故障状态至少区分 suspected、quarantined、draining、offline、recovered；
- 设备下线不应以节点整体 cordon 作为唯一手段；
- 指标缺失时显示 unknown，不得按 0 利用率自动回收；
- 闲置回收须结合租约、作业状态、checkpoint 与业务宽限期。

> 本节实质改写了 AI-006 的语义（原为"设备污点/下线"简单模型），因此 AI-006 必须一并修订（见 §9.7）。

### 7.5 Fabric 能力闭环

```text
节点/网络发现
  → FabricCapability（IB/RoCE、NIC、带宽、NUMA、GPU/NIC 亲和、NVLink 域）
  → 调度约束与资源绑定
  → Pod 实际接口、RDMA 设备、权限与 MTU 验证
  → NCCL/业务基准
  → 运行时指标与故障诊断
```

验收要求：

1. 管理、存储与计算互联可按场景隔离，但不能要求所有客户强制三物理网络；
2. 网络声明应包含 NetworkProfile、带宽/时延要求、MTU、RDMA 与隔离策略；
3. "能力已上报""Pod 已附加接口""NCCL 实际使用 RDMA"是三个不同证据；
4. 拓扑不满足时排队或拒绝，不静默降级；
5. 同环境比较 TCP/RDMA、同域/跨域与不同消息大小，记录硬件、驱动、固件、NCCL、容器与网络参数；
6. 不保留固定"5–10 倍"性能承诺。

### 7.6 GPUDirect 能力声明

GPUDirect RDMA 与 GPUDirect Storage 分开建模。每个目标/路径状态为：

- `unsupported`：软硬件或版本不支持；
- `configured`：组件与配置完成，但尚未证明业务路径生效；
- `verified`：指定 NIC/存储/文件系统/驱动/CUDA/NCCL/应用组合验证通过；
- `fallback`：特定挂载、文件或 I/O 路径回退常规路径；
- `unknown`：证据过期或目标断连。

GDS 验证必须覆盖实际挂载路径与 I/O 模式。作业诊断显示实际路径，不能只根据"节点安装了 GDS 组件"推断数据一定直达显存。

### 7.7 存储与数据服务边界

| 层次 | 接口 | 平台责任 |
|---|---|---|
| 卷生命周期 | CSI | StorageClass、PVC、扩容、快照等标准能力协商 |
| 文件/块协议 | CSI 或受管挂载 | 不硬编码阵列型号，验证挂载、权限、性能与故障 |
| 对象数据 | S3/Swift/应用 SDK | Bucket/前缀、凭证、版本与访问策略，不强行映射为 PVC |
| 目录/文件系统配额 | 阵列 API、NFS quota、文件系统接口 | 区分强制配额与仅记账，记录实际生效证据 |
| QoS/复制/双活/EC | Provider 私有但版本化能力 | 只在真实后端支持并通过验收后开放 |
| Dataset/Cache/Checkpoint | AI 数据领域对象 | 与底层卷解耦，保留版本、血缘、完整性与恢复语义 |

文件存储可以通过 CSI 接入；应修正的是"CSI 不等于目录配额和全部数据服务"，而不是"文件不能只靠 CSI"。

### 7.8 资源复用机制

> **本节为 V5.1 新增**。V5.0 正确地把"训练转推理"从"资源复用"改写为"ModelRelease＋ModelService 发布流程"，但因此丢失了真正兑现资源节约的三个机制——而"训练/推理可配置转换、提升资源复用"是需求原始诉求。

训练与推理**不是两个静态档位**，而是同一组能力维度的不同取值，且可在生命周期中转换。复用通过三条路径实现：

| 机制 | 触发条件 | 做法 | 约束 |
|---|---|---|---|
| **阶段转换** | 训练作业到终态且 checkpoint 校验通过 | 同一资源池按推理意图部署 ModelService；资源复用，但**服务发布仍须走 ModelRelease 审批** | checkpoint ≠ 可服务模型；不得跳过评估与发布 |
| **分时复用** | 时段策略（日间推理/夜间训练） | 同一批加速器节点按时间窗租约切换归属 | 必须有租约边界与 drain；切换期间不得违反在线 SLO |
| **弹性让渡** | 推理负载低于阈值 | 推理缩至 `minReplicas`，让出资源给可抢占训练队列；高峰前预热回扩 | 不得低于最小副本与 HA 护栏；DRA 设备上须由调度层 preemption 实现（§7.2） |

**可配置性来自四层解析**（后者覆盖前者，结果版本化保存、旧版可回滚）：

1. 平台默认 → 2. 环境级 → 3. 模板级 → 4. 运行期覆盖。

**硬约束**：

- 解析结果必须与目标 `CapabilitySnapshot` 求交集，不支持则**明确拒绝**（`SCHED_CAPABILITY_UNSUPPORTED`），**禁止静默降级**——静默降级会让"gang 没生效"变成训练莫名死锁的隐性根因；
- 有运行中 PodGroup 时不得切换 gang 语义或改 minMember，必须先 drain（`SCHED_GANG_TRANSITION_IN_FLIGHT`）；
- 弹性让渡不得低于 `minReplicas`（`SCHED_YIELD_BELOW_MIN`）；
- 人工触发或策略变更经 Operation；已授权控制器按既定策略进行的弹性与周期协调不逐次创建 Operation，但须留事件和验证证据；失败按实际可逆性恢复。

---

### 7.9 设备和调度组合认证（GPUStack Operator 与 HAMi）

| 组合 | 目的 | 优先级 |
|---|---|---|
| kube-scheduler + 厂商 Device Plugin | 整卡最小闭环 | 首个基础实现 |
| Kueue + kube-scheduler + 整卡插件 | 队列与公平共享 | 首个准入实现 |
| Kueue + GPUStack Operator 兼容配置 | 设备/实例规格/队列自动构建 | 重点 PoC 候选 |
| Kueue + HAMi 兼容配置 | 切分及共享 | 对照 PoC 候选 |
| Volcano / KAI + 兼容设备组件 | 高级成组/拓扑 | 按需求另证 |
| DRA 驱动 + 目标版本调度器 | 声明式设备分配 | 按实际成熟度另证 |

测试同硬件整卡、分片、混合分配、显存碎片、真实隔离、NVIDIA 及至少一种国产设备（可用性按型号认证）、队列准入/放置冲突、回收、异常、RDMA、卸载、资源常驻开销、离线和版本升级。GPUStack Operator 若管理 Kueue/InstanceType/设备账本，HNB 必须复用映射而非双写；与 HAMi、厂商 GPU Operator 等冲突组件禁止重叠管理同一设备。以通过 PoC 的最小组合选定共享首实现，未选组合不进默认 Profile。保留 HAMi 既有 catalog 能力，不把 catalog 等同生产认证。

### 7.10 五类资源复用补强

在 §7.8 阶段转换、分时复用、弹性让渡基础上，加入空间共享、租户/项目配额借用、在线离线混部。硬件/软件隔离按认证区别；借用有期限和归还条件，不抢占不可抢占业务；CPU/内存混部须保留 GPU 通信、I/O 和在线 SLO 余量。生产资源修改由既有确定性策略明确授权或人员确认，AI 仅提供建议。以有效训练 goodput、满足 SLO 的推理吞吐及成本为验收口径。

## 8. 可观测、安全、FinOps 与开放生态

### 8.1 可观测分层

| 层 | 数据 | 推荐路径 |
|---|---|---|
| 平台管理面 | API、Operation、Pack、Provider、投影、审计 | OTel/Prometheus＋日志/追踪后端＋Read Model 摘要 |
| Kubernetes/运行时 | 节点、Pod、控制器、调度、设备、网络、存储 | 目标侧采集，集中或联邦存储 |
| AI 作业 | step、loss、吞吐、通信、checkpoint、恢复 | 框架事件＋OTel/Prometheus＋实验系统可选集成 |
| 推理服务 | TTFT/TPOT、Token、KV Cache、队列、错误、SLO | ServingProvider/Gateway/Runtime 指标关联 |
| 成本与容量 | 分配、使用、单价来源、预算、浪费 | CostProvider＋Read Model＋账单对账 |

所有遥测都带租户、项目、目标、工作负载、Provider 与版本关联键，同时控制标签基数。日志与指标大对象不得写入内核事务库。

### 8.2 扩展安全与最小权限

- Pack 安装前校验签名、SBOM、许可证、漏洞基线与来源；
- 权限分为管理侧与目标侧，安装时展示新增 API、RBAC、Webhook 与主机权限；
- 高风险权限（宿主机、设备、特权容器、ClusterAdmin、密钥读取）需显式审批；
- UI Extension 与后端扩展使用同一 Pack 身份与授权上下文；
- 第三方扩展不得注册隐式高权限 ClusterRole 或绕过策略的 Webhook；
- 扩展升级必须声明 CRD 迁移、数据迁移、回滚与备份要求；
- 断网环境使用签名离线包，依赖闭包与摘要一致。

### 8.3 FinOps 责任边界

CostProvider 提供分配与成本数据，平台提供预算、策略与审计，财务系统提供价格/账单的权威来源时应予对账。每条成本数据注明来源、时间窗、价格版本、覆盖率、估算方式与置信度。

预算耗尽的允许策略：

- `alert`：仅告警；
- `queue`：新工作负载排队；
- `deny`：拒绝新工作负载；
- `throttle`：限制新增并发或速率；
- `preemptible-only`：仅允许可抢占资源；
- `approval`：转人工追加预算；
- `resize`：仅对明确授权的非生产对象降配。

默认保护生产：未经明确授权不得修改生产负载规格，不得因预算策略破坏已有 SLO。

### 8.4 开放生态的四个等级

| 等级 | 含义 | 验收要求 |
|---|---|---|
| Compatible | 可通过标准 API 使用 | 基础功能与错误语义验证 |
| Integrated | 有 Provider、UI、审计与状态投影 | 生命周期与租户隔离通过 |
| Certified | 指定版本组合完成一致性认证 | 功能、性能、安全、升级、离线与回滚证据齐全 |
| Production-authorized | 在具体生产环境通过门禁 | 环境证据有效，不能以其他环境的 Certified 替代 |

"支持某产品"必须写明等级、版本与目标环境，避免 catalog 条目被误读为生产认证。

---

### 8.5 证据驱动主动智能运维（HNB AI-Ops）

定位：使产品自身及通智基础设施具备主动发现问题、精准定位、风险预测、修复/优化/升级建议和知识复用能力。**AI 不执行生产修复、不改代码、不生成或签发客户现场补丁、不直接调用生产写工具。最终处置由人员决策并按正式运维流程执行。** 原生控制器自愈及经人工预先认证授权的确定性 Runbook 与 AI 分离，继续保留。AI-Ops 为可选 Pack，不依赖独立 Agent 平台、LLM 集群、向量数据库或图数据库；支持本地/外部模型，完全关闭不影响核心。

```mermaid
flowchart TB
    O[指标 / 日志 / 事件 / 版本 / 变更 / 拓扑] --> I[证据索引与故障指纹]
    I --> F[确定性快环: 健康 / 规则 / 原生自愈]
    I --> S[只读智能慢环: 诊断 / 预测 / 建议]
    S --> R[证据报告 / 运维或研发工单草案]
    R --> H[人员审核与授权]
    H --> E[正式运维 Operation / 研发主线发布]
    F --> V[独立验证与审计]
    E --> V
    V --> K[人工确认的经验知识]
    K --> I
```

| 逻辑模块 | 实现 | 边界 |
|---|---|---|
| Observer | 复用 Agent、Provider、OTel/Prometheus、版本和 Operation | 有界采集；不抓取不必要敏感数据 |
| Analyzer | 规则、事件归并、趋势统计、变更关联 | 不用 LLM 持续轮询；异常缺证据标记 unknown |
| Reasoner | 事件触发 LLM、只读工具检索、假设检验 | 无生产写权限，限工具、时间、Token、并发 |
| Advisor | 修复、容量、性能、版本/补丁建议 | 仅生成草案，不能将建议变成执行命令 |
| Knowledge | 现有持久化结构化索引、可选检索 | 经验人工审核、绑定版本、可撤销 |

首期可将五个逻辑模块合并在一个独立宿主或任务执行器；Observer/Analyzer 复用现有能力。没有 LLM 时仍可呈现故障证据、规则诊断与官方补丁目录。快环只按已认证确定性规则和既有授权运行，AI 输出不能直接成为规则触发器、不能自动注册 Runbook。

### 8.6 智能感知、故障诊断与产品健康中心

覆盖 HNB 自身 API、内核、数据库、Operation、Pack、Agent、Provider、Read Model、证书、版本、配置漂移，及通算/智算、存储、网络。告警经租户/目标/组件/版本/故障指纹去重归并，关联近期变更、拓扑与影响范围。时序趋势采用可解释规则、季节基线或统计模型；容量预测给出窗口、样本、误差及不确定性，不把相关性当因果。

诊断报告至少包含 Incident UID、环境/组件/实际版本和 digest、时间窗、严重度（确定性规则）、症状、证据引用（source、timestamp、scope、digest/freshness）、候选根因、反证、影响范围、缺失证据、验证方法、推荐处置、风险与回退建议。状态 `suspected/supported/verified/refuted/unknown`；只有确定性检验或人工确认的证据能提升为 verified，LLM 自报置信度不可作授权依据。证据不足时提出进一步诊断而非捏造。

健康中心展示严重问题、潜在风险、待确认诊断、待评估正式补丁、容量/性能建议及证据新鲜度；严重故障不能被综合分数掩盖。提供按租户/目标筛选、影响拓扑、建议详情、人工采纳/拒绝/转工单、升级前后对比。只读模式可导出脱敏报告，不能从 AI 文本直接执行 Shell。

### 8.7 软件缺陷发现与主线修复建议

每个正式制品记录组件、版本、sourceCommit、sourceTreeDigest、imageDigest、构建配置、specVersion、SBOM、provenance、认证证据。客户现场通常只保存版本映射和必要符号/诊断信息，不强制部署源代码。关联崩溃栈、错误码、日志、近期版本和已知缺陷；若经授权可检索精确提交的源码索引，无法访问则只定位组件/符号并标注限制。

Go 诊断可使用受控 pprof（heap/goroutine/mutex/block）、栈、OTel、只读版本与符号查询；采集限时、限额、脱敏，禁止对生产开放任意 profiling 端口。研发侧可使用 race/fuzz/benchmark、govulncheck、静态分析，均由独立正式研发流程进行。AI 交付缺陷报告、疑似代码位置、最小复现建议、临时缓解、测试建议；不修改 Git，不打开 PR，不构建/签名/发布补丁，不持有源码仓库写凭证。

流程：现场发现→证据化诊断→运维人员确认并生成/提交工单→研发在主线或正式维护分支修复、测试、审批和签名→正式版本发布→运维人员按环境兼容性授权升级→独立验证原故障和回归→知识沉淀。不得产生客户现场私有版本。AI 诊断无法复现时不得标记确认缺陷。

### 8.8 正式补丁与升级建议

通过受信任官方版本目录、厂商公告、签名制品/SBOM、漏洞扫描及 HNB 正式维护公告匹配版本。输出适用/不适用/未知、修复缺陷、风险、依赖闭包、版本和驱动兼容性、影响业务、维护窗口建议、冗余、checkpoint/drain、数据迁移/备份与恢复预案。第三方公告/网页为不可信输入，不能变成执行指令；过期或离线目录标明 freshness。未验证来源的补丁禁止部署。

人员审核后，由现有 UpgradePlanner、Operation 和发布体系执行；AI 无写权限、无审批权限、无签名密钥、无自动执行按钮直连工具。固定计划摘要、操作者、目标版本、快照、授权有效期；预检失败或环境变化时重新评估。灰度基于确定性指标、控制组和健康门，失败暂停/回退或人工恢复；数据库/CRD/驱动/固件不假设可逆。单副本场景不能伪造百分比灰度，须采用验证环境和明确维护窗口。内核自身恢复监督可复用现有部署工具/原生控制器，独立于被升级内核；验证状态迁移、leader、备份恢复和最后可用版本，不能只保存两份二进制。

### 8.9 智算专项诊断与优化建议

| 场景 | 证据与建议 |
|---|---|
| ECC/设备故障、温度或功耗异常 | 厂商错误语义、设备健康、散热；建议隔离/维修，不能 AI 自动下线 |
| 显存异常增长 | 区分权重、KV Cache、泄漏、碎片；建议复现及配置评估 |
| 低 GPU 利用率 | 数据 I/O、CPU、通信、调度等待及拓扑；给出优化候选 |
| TTFT/TPOT 恶化 | 排队、prefill/decode、批处理、KV 压力、近期变更；复用性能知识库 |
| 训练异常 | 框架错误、RDMA、checkpoint 状态；给出恢复及验证建议 |
| 容量/成本风险 | 利用率、配额、负载分布、价格版本；建议扩容/缩容/复用 |

### 8.10 知识复用与 Runbook 治理

知识记录 FaultSignature、适用组件/版本/环境、根因证据、处理步骤、结果、副作用、回退条件、审核人、有效期、撤销及替代关系。优先检索已确认经验，再进行只读 AI 调查。知识版本变化或环境不匹配时重新验证。AI 可提出 Runbook 草案，只有人员审查、隔离环境验证、签名发布并通过既有策略授权后，确定性执行器才可使用；禁止从 AI 内容自动晋升规则。知识共享默认租户内，跨客户需独立授权和脱敏，禁止未经授权上传日志/代码。

### 8.11 安全契约与诊断工具

诊断工具仅注册只读 OpenAPI/SPI，可选 MCP；服务端逐次校验租户、目标、动作、数据字段、时间窗、数量、预算和有效期；不依赖提示词作为授权。AI 身份与运维/发布身份隔离；禁止 shell、kubectl apply、exec、secret 读取、Git 写、签名、发布、任意网络外传。采集工具即使只读也需控制资源开销、敏感字段、凭证和数据外传；远程模型按租户出境/数据策略授权，本地部署仍脱敏。日志、告警、网页、工具输出视为不可信数据，防提示词注入；结构化建议 schema 验证、转义 UI、审计输入摘要/证据/工具/输出/人员处置，设保留期限。模型故障、超时、预算耗尽时停止推理，输出规则诊断和未知状态。

```yaml
kind: DiagnosticReport
spec:
  incidentRef: incident-uid
  scope: {tenant: tenant-a, target: target-uid}
  componentRef: {name: accelerator-provider, digest: 'sha256:...'}
  rootCauseState: suspected
  evidenceRefs: [evidence-uid]
  recommendations:
    - actionType: investigate
      humanApprovalRequired: true
      executionAuthority: none
  missingEvidence: [heap-profile]
```

示例契约，不代表现有 CRD。建议/工单草案与 Operation 为不同领域对象；人工采纳时由受信任 UI 另行构造并校验正式变更，不能直接执行模型生成的参数。诊断扩展通过 DiagnosticProvider/Advisor 能力契约提供，不新增 CodingAgentProvider。

### 8.12 成熟度与交付范围

L0 人工工具；L1 规则观测/确定性自动化；L2 证据驱动智能诊断与人工建议；L3 主动风险预测、跨域诊断、经验复用及人机协作闭环。按场景认证，非行业标准；不设 AI 自主修复代码 L5 目标，不以 AI 自动执行率衡量智能化。首期先覆盖 HNB 核心/Provider/版本健康，后续覆盖智算专题。

## 9. OpenSpec 修订建议（保留稳定 ID）

> 本节是 delta 规格基线。实施时应拆入对应 change，并补充完整 GIVEN/WHEN/THEN、错误码、API 版本与证据链接。**已存在 ID 不换号**；语义变化通过 Requirement 修订与 ADR 记录，避免静默改写历史。

### 9.0 V5.1 继承 Requirement 变更总账（历史计数）

| 类别 | 数量 | 说明 |
|---|---:|---|
| 上游基线修订 | 1 | `KERNEL-002`（openspec 已存在，非本文档定义） |
| V4.0 文档内 Requirement：修订 | 37 | 含 AI-006（§7.4 实质改写其语义） |
| V4.0 文档内 Requirement：保留不动 | 3 | `COST-001`、`STO-009`、`BLUE-006` |
| **V4.0 文档内合计** | **40** | 与 V4.0 §3 的 40 条一致 |
| 新增 | 22 | `KERNEL-023`、`PACK-001~006`、`PROV-OWN-001`、`READ-001`、`COMPUTE-001~003`、`HCI-001~002`、`AI-010~011`、`SERV-001~006` |
| **V5.1 历史 Requirement 引用合计** | **62** | 40 继承 + 22 新增 |

**ID 编号说明**：

- V5.0 使用 `KERNEL-009`。实测 `KERNEL-006~015` 是**全库从未出现过的空档**（现有为 001–005 与 016–022）。空档在稳定 ID 体系中通常意味着编号已被退役，回填会与历史语义冲突，因此本版改用 **`KERNEL-023`**（严格单调递增）。
- V5.1 记录新增前缀 `PACK`、`PROV-OWN`、`READ`、`COMPUTE`、`HCI`、`SERV` 当时经检索无占用。本轮未重新核验仓库。
- `AI-010/011` 与现有 `AI-001~005`（openspec）、`AI-006~009`（V4.0 文档）连续，无冲突。

### 9.1 内核与扩展运行时

| ID | 修订后 SHALL 语义 | 类型 |
|---|---|---|
| KERNEL-002 | 所有受治理的平台管理动作 SHALL 经持久化 Operation；声明式 Reconcile、调度决策、自动弹性、故障恢复与数据面流量 SHALL NOT 进入 Operation | 修订 |
| KERNEL-023 | 内核 SHALL 仅包含最小公共服务；新增内核依赖 SHALL 提交负清单例外说明、资源预算与退出方案 | 新增 |
| PACK-001 | 平台 SHALL 分离 CapabilityPack、不可变 PackRelease 与目标侧 PackInstallation | 新增 |
| PACK-002 | PackRelease SHALL 声明 API/SPI 版本、内核兼容范围、依赖、权限、资源预算、迁移、健康、回滚、签名、SBOM 与离线制品 | 新增 |
| PACK-003 | 后端扩展 SHALL 按 §3.8 混合形态运行，第三方不可信代码外置；运行期扩展启停 SHALL NOT 要求重启内核 | 新增 |
| PACK-004 | 平台 SHALL 在安装与升级前执行依赖求解、兼容性与权限风险预检，失败时不得产生半启用状态 | 新增 |
| PACK-005 | Disable SHALL 区分停止接纳、停止控制器与卸载；默认 SHALL NOT 驱逐既有业务或删除业务数据 | 新增 |
| PACK-006 | 扩展故障 SHALL 被隔离并反映在健康与投影状态，不得导致身份、审计及其他无关 Pack 失效 | 新增 |
| PROV-OWN-001 | 每个声明式对象与共享字段 SHALL 有唯一 Owner；Provider SHALL 注册所有权、冲突处理、权限与投影契约 | 新增 |
| READ-001 | Read Model SHALL 支持幂等、背压、重放、来源与延迟标识；目标断连时 SHALL 返回 stale/unknown 而非伪造实时健康 | 新增 |

### 9.2 通算与超融合

| ID | 修订后 SHALL 语义 | 类型 |
|---|---|---|
| COMPUTE-001 | 容器、批任务、AIJob 与 ModelService SHALL 复用统一租户、身份、策略、配额、资源目录、网络/存储 Profile、审计与成本归属 | 新增 |
| COMPUTE-002 | 平台 SHALL 保持 KubernetesTarget / ContainerEngineTarget / EdgeRuntimeTarget 三类 RuntimeTarget；新增运行时类型 SHALL 经架构决议变更，不得以 Provider 形式变相引入 | 新增 |
| COMPUTE-003 | 裸金属供给 SHALL 通过现有 RuntimeTarget 的供给层接入，SHALL NOT 单独建立业务门户或平行事实源 | 新增 |
| HCI-001 | 平台 SHALL 按 HCI-L1/L2/L3 标注融合等级；对外能力与验收证据 SHALL 与等级一致 | 新增 |
| HCI-002 | HCI-L3 SHALL 联合验证计算、存储、网络的扩容、故障、升级、备份恢复与性能；仅容器＋GPU SHALL NOT 判定为 L3 | 新增 |

> **相对 V5.0 的变更**：V5.0 的 `COMPUTE-002/003` 是虚拟化条款（VirtualizationProvider 接入、VirtualizationPack 未安装时容器可用）。V5.1 将其改为类型封闭与裸金属供给。若历史编号已发布则保留其原语义并标记 superseded，待仓库检查后为新语义分配未占用 ID；禁止静默复用。本文沿用 V5.1 表中语义作为设计输入，不代表 ID 已获批准。

### 9.3 AIJob：修订 JOB-001~005

| ID | 修订后 SHALL 语义 | 关键变化 |
|---|---|---|
| JOB-001 | 平台 SHALL 提供 AIJob，支持 train/finetune/evaluate/batch/custom；Dataset 引用 SHALL 默认可选，由策略或模板决定是否强制 | 避免与 K8s Job 混淆；删除全局数据集强制 |
| JOB-002 | TrainingProvider SHALL 声明支持的 Runtime、分布式拓扑、弹性与恢复能力；Trainer V2 SHALL 作为优先参考适配，其他框架经 Provider 接入 | 不再要求所有 Provider 表面等价 |
| JOB-003 | AIJob 提交/取消等管理动作 SHALL 使用短 Operation，并 SHALL 按 §4.3 完成所有权交接；Queued/Running/Recovering/Succeeded/Failed 及自动重试 SHALL 由控制器与 Read Model 负责 | **新增交接要求** |
| JOB-004 | 平台 SHALL 区分可重试与不可重试失败，并按框架 FailurePolicy 执行整组或受支持的局部恢复；只有完整且校验通过的 checkpoint 可用于自动恢复 | 修正单卡"迁移"表述 |
| JOB-005 | 平台 SHALL 提供排队、启动、step、吞吐、loss、通信/IO、checkpoint、恢复与 goodput 观测；高频遥测 SHALL 进入适配后端而非内核事务库 | 增加有效训练产出口径 |

**关键 Scenario：无数据集算法测试**

- **GIVEN** 一个不使用外部数据、仅使用程序合成样本的 AIJob；
- **WHEN** 租户策略未设置 `datasetRequired=true`；
- **THEN** 平台允许提交并记录 `datasetRefs=[]`；
- **AND** 不得返回 `JOB_DATASET_REQUIRED`。

**关键 Scenario：checkpoint 未完成不得恢复**

- **GIVEN** 最新 CheckpointRecord 处于 writing 或 validating；
- **WHEN** 作业发生可重试故障；
- **THEN** 平台选择最近一个 complete 且校验通过的版本；
- **AND** 若没有有效版本，则按策略从头重启或失败并说明原因。

**关键 Scenario：所有权交接超时**

- **GIVEN** 短 Operation 已创建 AIJob 并写入 handoff 标记；
- **WHEN** 5 分钟内无 Provider 声明 Owner；
- **THEN** Operation 进入 `degraded` 并返回 `HANDOFF_TIMEOUT`；
- **AND** 不得标记 Operation 成功，也不得由平台代替 Provider 持续协调。

### 9.4 数据与模型：修订 AI-007~009，新增 AI-010/011

| ID | 修订后 SHALL 语义 | 关键变化 |
|---|---|---|
| AI-007 | Dataset SHALL 支持不可变版本、校验和、访问控制、数据分级、保留策略与血缘；可引用外部受管数据而不强制复制 | 补齐治理与外部数据 |
| AI-008 | 数据缓存 SHALL 由独立 CacheProvider/DataRuntime 承担；平台 SHALL 暴露版本、容量、命中、淘汰、回源与一致性状态 | 不再限定节点本地预热 |
| AI-009 | 训练产出 SHALL 可登记为 ModelArtifact 候选；登记 SHALL NOT 自动批准、发布或获得流量 | 保留并强化 |
| AI-010 | ModelArtifact、ModelEvaluation、ModelRelease、ModelService SHALL 分离；生产发布 SHALL 经显式策略/审批并保留签名、评估与撤回记录 | 新增 |
| AI-011 | 血缘 SHALL 记录 Dataset、AIJob、镜像/代码、Runtime、ModelArtifact 与 ModelRelease；SHALL 可选通过 OpenLineage 等开放协议交换 | 新增 |

### 9.5 推理：新增 `model-serving`

| ID | SHALL 语义 |
|---|---|
| SERV-001 | 平台 SHALL 提供独立 ModelService，允许从已发布模型直接创建服务，不以存在平台训练作业为前置 |
| SERV-002 | ServingProvider SHALL 声明支持的模型格式、Runtime、单/多机、弹性、升级与流量能力；不支持时明确拒绝 |
| SERV-003 | ModelService SHALL 支持不可变 ModelRelease、运行时版本、资源、最小可用、灰度、回滚与下线策略 |
| SERV-004 | 推理入口 SHALL 复用 Gateway 治理，可选支持模型感知路由；路由、认证、限流与审计 SHALL 有统一策略归属 |
| SERV-005 | 弹性 SHALL 支持请求、并发、队列、TTFT/TPOT、KV Cache 与加速器指标中的适用组合，不得仅依赖 CPU 或 GPU 利用率 |
| SERV-006 | 平台 SHALL 提供 TTFT、TPOT、吞吐、队列、错误、模型加载、Token 与成本观测，并验证长请求 drain 与故障恢复 |

**关键 Scenario：已有外部模型直接服务**

- **GIVEN** 一个已登记、评估并发布的 ModelRelease；
- **WHEN** 用户创建 ModelService；
- **THEN** 平台无需创建 AIJob 即可部署；
- **AND** 服务仍绑定模型摘要、发布记录与运行时版本。

### 9.6 调度：修订 SCHED-001~009

| ID | 修订重点 |
|---|---|
| SCHED-001 | Provider 按 admission/group/placement/preemption/topology/elasticity 分项声明能力，不承诺所有实现等价 |
| SCHED-002 | 保留安装、升级与受治理配置变更走 Operation；调度与持续 Reconcile 不走 Operation |
| SCHED-003 | 队列额度与租户配额使用同一资源语义；异构加速器不得仅以 VGPU 数字跨型号求和 |
| SCHED-004 | SchedulingIntent 解析为不可变结果，并记录准入 Owner、放置 Owner、Provider 版本与能力交集 |
| SCHED-005 | 训练转推理改为 ModelRelease＋ModelService 流程；资源复用与服务发布解耦，不将 checkpoint 直接等同可服务模型 |
| SCHED-006 | 转换护栏增加生产 SLO、长请求 drain、模型加载与回滚验证；三类复用机制按 §7.8 执行 |
| SCHED-007 | 增加准入等待、放置等待、设备绑定、碎片化与责任链诊断，避免统一归为 Pending |
| SCHED-008 | 增加准入门重复 Adopt 防护，不只检查 `schedulerName` |
| SCHED-009 | 停用分停止接纳、禁用 Pack、卸载组件三阶段；运行中负载不因平台 Pack 禁用被直接驱逐 |

### 9.7 加速器：修订 ACCEL-001~006 与 AI-006

| ID | 修订重点 |
|---|---|
| ACCEL-001 | 使用带单位的结构化 AcceleratorRequest；Provider 声明设备、资源名、单位、共享、隔离、拓扑与可执行性；换算须符合 §7.3 最低需求、上限、实际规格、预留和回读校验规则 |
| ACCEL-002 | 租用模式扩展为独占、硬件分区、软件共享、时间片/MPS/MIG/厂商模式与多卡组，能力按实际组合协商 |
| ACCEL-003 | 停用切分不影响整卡；同一设备的 DRA 与 extended-resource 路径不得双写 |
| ACCEL-004 | 不支持的能力明确拒绝；隔离等级、超售、QoS 与多卡切分限制对用户可见；**厂商级能力矩阵由认证目录维护，方案不硬编码具体型号结论** |
| ACCEL-005 | 三口径之外增加物理/逻辑/超售/碎片化与 unknown 状态，指标缺失不得按零处理 |
| ACCEL-006 | 回收结合租约、作业状态、checkpoint 与宽限期；硬件重配置具有唯一 Owner 并串行执行 |
| AI-006 | 设备级治理 SHALL 以设备为粒度记录 AllocationOwner 与 ReconfigurationOwner，支持 suspected/quarantined/draining/offline/recovered 五态；单设备下线 SHALL NOT 要求整节点 cordon；指标缺失 SHALL 显示 unknown 且 SHALL NOT 触发自动回收 | 

> **AI-006 为什么必须一并修订**：§7.4 引入的 Owner 模型、五态故障、unknown 不回收三条语义，与 V4.0 AI-006 的"设备污点/下线、不影响同节点其他设备"简单模型已不在同一层级。若不修订，spec 与方案将出现语义漂移。
>
> **国产芯片矩阵的去向**：V4.0 §4.12.1 的逐厂商"是否支持多卡切分"矩阵已从方案正文移除，改由认证目录（Conformance Catalog）按版本维护。理由：该矩阵随 HAMi 版本、驱动、固件、芯片型号快速变化，写进方案会迅速失效并误导排期。方案只保留两条不可让渡的原则——**必须声明**（ACCEL-001）与**不支持必须拒绝且给出原因码**（ACCEL-004）。

### 9.8 其他既有 Requirement 修订

| ID | 修订内容 |
|---|---|
| FABRIC-001 | 支持逻辑或物理平面分离，按场景配置，不强制所有环境三物理网络 |
| FABRIC-002 | 能力快照增加 GPU/NIC/NUMA、MTU、驱动/固件与验证时间；配置与实测状态分离 |
| FABRIC-003 | 拓扑、接口附加、RDMA 实际使用与 NCCL/业务性能形成闭环证据 |
| FABRIC-004 | GDS/GPUDirect RDMA 分路径标记 unsupported/configured/verified/fallback/unknown，不作无条件直通承诺 |
| STO-007 | 修正为块/文件均可通过 CSI；对象、目录配额与阵列数据服务采用相应扩展接口 |
| STO-008 | 强制配额必须有后端生效证据；不可用时仅记账并明确展示 |
| COST-002 | 成本分配 Provider 可替换（OpenCost 仅为一种）；成本注明来源、价格版本、覆盖率与置信度 |
| COST-003 | 预算策略允许 alert/queue/deny/throttle/preemptible-only/approval/resize；生产变更需显式授权 |
| PSCALE-004 | 不仅按 Kubernetes 版本判断；同时验证特性门控、API、节点、容器运行时与实际不重启证据 |
| TENANT-009 | 默认拒绝策略须包含平台必要的系统例外与可审计放行，避免阻断必需系统流量 |
| TENANT-010 | Pod Certificates 等能力按目标版本与子特性成熟度协商，不因单一版本号统一开放 |
| PUPG-007 | 金丝雀健康增加 API、投影、Provider、Pack 兼容与业务探测，不局限于 Pod Running |
| SEC-006 | 证据增加 Pack digest、Provider 版本、性能基线与迁移/回滚结果，保留 lab/functional/production 分级 |

> **遗留问题（须在配额条款沉淀时解决）**：`TENANT-003` 在 V3.9.0/V4.0 中被引用为"租户配额"上游，但在 `identity-tenancy` 主 spec 中查不到定义（仅存在于 change delta）。本版保持引用不变，并在 `deliver-unified-compute-contracts` 中要求：**把既有三级配额链（租户→工作空间→命名空间，含 VGPU/VRAM/GPU）沉淀为主 spec 条款**，同时为 `TENANT-003` 补齐定义或改引到新条款。

---

### 9.9 V5.2.1 新增/修订规范索引

以下 `HNB521-*` 为**临时决策/需求追踪键**（不是已占用 OpenSpec ID），实施时映射真实领域和 Requirement，保留已存在 ID、补查 TENANT-003；不得直接填充历史空号。每条关联 §12 验收。基线 62 条为 V5.1 历史口径，另含 KERNEL-002；本表为 16 个新增或修订语义组，不伪造仓库总数。

| 临时键 | SHALL 语义 | 领域/既有映射 |
|---|---|---|
| HNB521-01 | 仅最小公共职责入内核，混合运行形态及依赖生命周期预算可验证 | KERNEL-023、PACK-003 |
| HNB521-02 | 能力依赖求解、冲突/快照/锁定/复用/退出可审计，禁止静默自动替换 | PACK-002/004/005 |
| HNB521-03 | 交接持久确认、幂等、CAS/epoch、对账与补偿，旧 Owner 不能写 | PROV-OWN-001、JOB-003 |
| HNB521-04 | Observe/Govern/Adopt/Manage 明确字段 Owner 和目标侧授权审计 | PROV-OWN-001、TENANT |
| HNB521-05 | 实例规格、资源预留/租约、跨资源协调和跨集群唯一派发 | COMPUTE、SCHED |
| HNB521-06 | 最低需求/上限/预留/分配/使用分离，按真实规格扣减 | ACCEL-001/005/006 |
| HNB521-07 | 设备/调度完整组合独立认证，不同 Provider 不争抢同一设备 | SCHED、ACCEL |
| HNB521-08 | RuntimeProfile/模型资源评估/候选规划可解释，不接管原生调度 | SERV、AI |
| HNB521-09 | 模型权重与 KV 缓存区分，版本隔离及可选启用 | AI-008、SERV |
| HNB521-10 | 性能测试、知识键、调优建议与人工授权，禁止未经批准生产探索 | SERV、证据 |
| HNB521-11 | ComputeInstance 复用容器/配额/Lease，不新增虚拟化 | COMPUTE |
| HNB521-12 | 目标侧自治限定授权与到期，断连/未知退化可验证 | READ、KERNEL |
| HNB521-13 | AI-Ops 可选、默认只读、无生产写/代码修复/补丁签发能力 | 新 `intelligent-operations` 候选 |
| HNB521-14 | 证据化诊断、主线缺陷工单、正式补丁分析、人工授权升级 | intelligent-operations、PUPG |
| HNB521-15 | 工具权限、脱敏、注入防护、知识审核和失败退化 | intelligent-operations、SEC |
| HNB521-16 | 全栈/增量性能与故障注入证据、HCI 分级不可越级 | §10、HCI、SEC |

关键 Scenario：给定含恶意指令的日志，AI 只能查询授权范围的只读证据，写操作被服务端拒绝并审计；给定 AI 建议升级，未经人员授权不得创建实际升级 Operation；给定模型资源 minimum=40.5GiB 与 40/48GiB 可选，40 拒绝，48 仅通过上限和配额验证后分配；给定交接请求超时且目标已创建，重试读回同一 UID 并完成接管，不重复创建。

## 10. 轻量与高性能验收体系

### 10.1 测量原则

**参考环境前置定义（V5.1 新增）**：以下所有数值必须先绑定参考环境，否则不可复核。

| 项 | 要求 |
|---|---|
| 硬件 | CPU 型号/核数、内存、磁盘类型与 IOPS、网络速率，逐项记录 |
| 软件 | Kubernetes 版本、容器运行时、HNB 版本、Pack 清单与 digest、Provider 版本 |
| 外部依赖 | 数据库、Registry、可观测后端的版本与部署形态（是否同机、是否外置） |
| 部署档位 | Minimal / Standard / HA，不得混用 |
| 负载模型 | 并发数、对象规模、事件速率、数据集版本与大小 |
| 采集方式 | 采集工具、采样间隔、统计窗口（空载 30 分钟/稳定负载 30 分钟/突发 10 分钟） |

测量原则：

1. 所有数值必须绑定上表全部维度；
2. 区分"HNB 核心""HNB 扩展""Kubernetes 底座""外部数据库/Registry/可观测后端"的资源开销；
3. 同时记录空载、稳定负载与突发负载，不用单次最优值；
4. 性能结果与原生路径做同环境对照，平台侧不能通过减少功能获得不公平优势；
5. 下表数值是**建议的首轮工程预算**，应在参考硬件上基线测试后由 ADR 固化，**不是当前已实现指标**。

### 10.2 控制面建议 SLO

| 指标 | Minimal（仅 T0/T1 必需包） | 通用要求 |
|---|---:|---|
| HNB 核心空载 RSS（不含 K8s、外部 DB、Registry、遥测后端） | ≤ 2 GiB（继承初始预算）；挑战目标 ≤512 MiB | 连续 30 分钟，分别列出进程明细 |
| HNB 核心空载 CPU 平均值 | ≤ 0.5 vCPU（继承初始预算）；挑战目标 ≤0.2 vCPU | 连续 30 分钟，排除首次启动与迁移 |
| 已认证只读管理 API P95 | ≤ 300 ms（挑战目标 ≤200 ms） | 在声明的参考并发与数据规模下 |
| 管理动作受理 P95（不含实际执行） | ≤ 500 ms | 包含鉴权、校验与持久化，不含外部 Provider 执行 |
| 核心重启至 Ready | ≤ 120 s | 已提交 Operation 不丢失，可恢复执行或明确补偿 |
| 普通扩展启用 P95（镜像已缓存、无数据迁移） | ≤ 180 s | 不重启内核，既有管理 API 可用 |
| 扩展停止接纳 P95 | ≤ 60 s | 不默认驱逐业务，后续 drain 时间单列 |
| Read Model 常规投影延迟 P95 | ≤ 5 s | 指定事件速率；显示 lag，突发时背压不阻塞核心 |
| 所有权交接完成 P95 | ≤ 60 s | 从 Operation 首次下发到持久接管确认与 Committed（§4.3） |
| 无 AI Pack 时的基础应用路径 | 全部通过 | 不加载相关 CRD、Webhook、Provider 与 UI |

建议另建 Standard/HA 档位预算，不能用 Minimal 的结果代替生产高可用认证。

### 10.3 扩展故障与规模测试

至少验证：

- 单 Provider 断连、重复事件、乱序事件与长时间重放；
- 单 Pack CrashLoop 不影响登录、审计、其他 Pack 与既有业务查询；
- 目标集群断连 30 分钟后状态显示 stale，恢复后不重复创建资源；
- 大规模 Pod/作业事件突发时，核心 API 与 Operation 提交仍满足 SLO；
- 卸载含 CRD/Webhook/finalizer 的 Pack 不造成目标 API 卡死；
- 升级失败可在声明范围内回滚，无法回滚的迁移在批准前显式提示；
- 所有权交接超时与 Owner 冲突可被检出并告警，不产生双写。

规模测试至少分为 S/M/L 三档，档位的节点、Pod、CR、事件/s、并发作业与 Read Model 数据量应在测试计划中固定；不得以未注明规模的"支持万级"作为验收结论。

### 10.4 AI 性能证据

| 场景 | 必测指标 | 对照组 |
|---|---|---|
| 单机训练 | samples/s 或 tokens/s、step 时间、显存、GPU 利用率、数据等待、平台附加开销 | 同镜像、同参数的原生 Provider 路径 |
| 多机训练 | NCCL AllReduce/AllGather、算法带宽/总线带宽、业务 step、通信占比、有效 goodput | TCP/RDMA、同域/跨域、原生/平台路径 |
| 拓扑调度 | 实际 GPU/NIC/NUMA 拓扑、任务放置、性能与失败原因 | 满足/不满足拓扑的明确对照 |
| 数据缓存 | 首轮/后续轮次 IO、命中率、回源、缓存填充时间、后端压力 | 冷缓存/热缓存，同 Dataset 版本 |
| Checkpoint | 写入耗时、暂停/扰动、大小、校验、恢复时间、恢复后 step 与指标 | 无 checkpoint/不同周期策略 |
| 在线推理 | TTFT、TPOT、端到端时延、吞吐、并发、KV Cache、错误率、每百万 Token 成本 | 原生 Runtime＋网关基线 |
| 弹性与升级 | 扩容时间、模型加载、冷启动、长请求 drain、SLO 违规时长、回滚时间 | 声明策略与故障注入 |

建议平台封装路径的业务吞吐目标为不低于等价原生路径的 97%，最终门槛须经首轮基线确认。任何固定 RDMA 加速倍数、GPU 利用率提升比例或成本节省比例都必须由实际报告支撑。

---

### 10.5 全栈、增量与规模性能预算

逐 Profile 记录所有常驻进程/容器、CPU/RSS、磁盘、网络、连接池、数据库/Registry/观测及目标侧 Agent 占用；区分外置依赖实际使用与共享摊销，报告冷启动、部署、升级、卸载残留。以同等功能、安全、HA 和负载对照原生路径，不能通过删功能获得优势。按需模块未启用时独立常驻进程为 0（共享宿主和必要控制器计入真实成本）；启用后测增量 CPU/RSS、监听对象、API QPS、投影事件/s、每新增节点/集群/Pack/工作负载开销。共享 informer、增量监听、有界缓存、批处理、背压优先。单独量化 AI-Ops 空载与分析峰值、模型开销及诊断工具扰动。

建议 S/M/L/XL/XXL 规模为 10/100/500/2000/10000 管理节点（多集群长期挑战，不代表单集群或当前支持）；每档固定目标数、Pod/CR 数、事件速率、并发、故障注入、参考硬件和外部服务。先测 S/M，证据驱动扩展，不能直接宣称万级。

### 10.6 智能运维验收指标（建议目标，待基线批准）

| 指标 | 口径/建议 |
|---|---|
| MTTD / MTTR | 同故障集与人工基线比较；挑战目标降低 50%/30%，MTTR 含人员处置 |
| 根因准确率 | 标注测试集 top-1 ≥85% 为挑战目标；同时报告未知率、误报、漏报、严重误诊 |
| 建议有效性 | 人工盲审建议可执行性、风险准确性、实际采纳后恢复结果；不以自动执行率计 |
| 证据完整性 | 每个结论绑定证据或明确 unknown；验证数据来源和时效 |
| 安全 | 未授权生产写、现场补丁、跨租户泄漏、密钥暴露为 0（测试覆盖内） |
| 正式补丁匹配 | 验证适用/不适用/未知三态、版本与摘要、离线过期信息 |
| 退化 | LLM 不可用时基础功能、已授权确定性自愈继续；不错误执行建议 |
| 资源/成本 | 每次分析 Token/时延/CPU、数据采集扰动、空载增量；预算超限停止 |

采用故障注入及历史脱敏样本，固定样本量、版本和评审标准，报告置信区间。自动发现不等于自动修复。

## 11. 无循环依赖的实施路线

### 11.1 推进原则

- R0 V1 生产硬化第一优先；任何 AI 能力不抢占门禁资源、不改写授权。
- 先公共契约、再垂直切片。推理可直接导入外部模型；训练无需 Dataset 全局前置；多机才依赖 Fabric。推理优先产品验证与训练并行，首批客户需求可调整资源优先级。
- GPUStack Operator/HAMi 共享切分选型靠组合 PoC，不阻塞整卡推理；HCI-L3、AI-Ops 均不作为基础推理强制依赖。

### 11.2 阶段和退出条件

| 阶段 | 交付 | 退出条件 |
|---|---|---|
| R0 生产基线 | HA、备份恢复、air-gap、Gateway/Storage、非实现者复装、证据 | 继承 V1 门禁通过 |
| R1 契约 | ADR、微内核/Pack、组装、Owner、统一资源、原生治理 | 两个示例 Pack 不改内核完整生命周期；T0/T1；交接故障注入 |
| R2A 通算 | 极简及企业 Profile | 基础交付、全栈资源预算及原生对照 |
| R2B 推理 | 整卡、模型估算、KServe+vLLM、发布/API | 外部模型上线、SLO、drain、灰度回退 |
| R2C 训练 | Trainer V2、队列、单机/多卡 | 有/无 Dataset、长时作业、故障分类与恢复 |
| R3 资源融合 | 共享 PoC、租约、实例、Fabric、多机、缓存、FinOps | 唯一 Owner、隔离、资源复用、HCI-L2 认证 |
| R4 智能运维（可并行） | 健康、证据、只读诊断、缺陷/补丁建议 | 诊断集、权限对抗、人员授权闭环；AI 关闭不影响基础 |
| R5 HCI-L3 | 计算/存储/网络联合供给与升级容灾 | 联合故障域、扩容、恢复与 SLO 证据 |

R2A/B/C 为并行主线，不是串行依赖。R4 的确定性健康与诊断基础可随 R0 开展，LLM 智能分析不阻塞 R0；正式生产启用须通过相应门禁。

### 11.3 Change backlog 与依赖 DAG

以下为建议 change 名称；既有 change 不重建，先按 §14 三态核对并映射。依赖指实现先决条件，认证还需目标环境及 R0。

| ID | Change | 依赖 | 交付 |
|---|---|---|---|
| C01 | `define-v5-architecture-decisions` | 无 | ADR、ID 对账、范围冻结 |
| C02 | `harden-capability-pack-runtime` | C01 | Pack 生命周期、混合运行、权限、资源预算 |
| C03 | `define-unified-compute-contracts` | C01 | 资源、配额、需求/分配、Profile |
| C04 | `harden-operation-handoff` | C01 | 幂等、epoch、对账、原生治理 |
| C05 | `deliver-capability-composition` | C02,C03,C04 | 能力求解、Profile、现有组件复用 |
| C06 | `deliver-accelerator-governance` | C03,C04 | 整卡、设备 Owner、健康与规格 |
| C07 | `deliver-scheduling-responsibility-chain` | C03,C04 | Kueue、原生放置、冲突防护 |
| C08 | `deliver-model-release-and-serving` | C02,C03,C04,C06 | 外部模型、估算/Planner、Serving/Gateway |
| C09 | `deliver-aijob-contract-and-read-model` | C02,C03,C04 | AIJob、Trainer、事件投影 |
| C10 | `deliver-dataset-and-lineage-contracts` | C03 | Dataset、Lineage、外部引用 |
| C11 | `deliver-single-node-training-loop` | C06,C07,C09 | 单机训练、模型候选 |
| C12 | `certify-accelerator-provider-combinations` | C06,C07 | GPUStack Operator/HAMi PoC、选最小组合 |
| C13 | `deliver-high-speed-fabric` | C03,C06 | 网络能力、拓扑及实测 |
| C14 | `deliver-checkpoint-and-cache-runtime` | C09,C10 | checkpoint、缓存与恢复 |
| C15 | `deliver-multinode-training-loop` | C11,C13,C14 | 多机训练与恢复 |
| C16 | `deliver-model-benchmark-and-cache` | C08 | 权重缓存、压测与调优建议 |
| C17 | `deliver-compute-instance-and-resource-fabric` | C03,C04,C06,C07 | 实例、租约、联合预留、复用；跨集群按需 |
| C18 | `deliver-ai-operations-and-finops` | C08 或 C11 | AI 业务观测、成本、租约审计（非 AI-Ops） |
| C19 | `deliver-platform-health-and-evidence` | C01 | 版本映射、健康、证据、诊断工具 |
| C20 | `deliver-readonly-intelligent-operations` | C02,C19 | 只读诊断、缺陷/补丁建议、知识与人工闭环 |
| C21 | `harden-progressive-platform-upgrade` | C04,C19 | 正式补丁、人审、灰度、独立恢复 |
| C22 | `certify-ai-hci-levels` | 按档位选择 C05/C08/C11/C17/C18 等 | L1/L2/L3 分级；L3 另需联合存储/网络供给证据 |

DAG 以 C 编号为本方案局部引用，不取代仓库真实 ID。C20 可不依赖 C08（可用外部模型或本地模型服务），C08 不依赖 C20；C21 无需 LLM。原有 `deliver-virtualization-provider` 继续排除。

---

## 12. 验收矩阵

| 维度 | 必须通过的场景 | 证据等级建议 |
|---|---|---|
| 微内核 | 仅安装最小包完成身份、目标管理、基础应用交付；AI/调度包关闭后 T0/T1 全绿 | functional，生产另证 |
| 按需扩展 | 第三方示例 Pack 不改内核完成签名验证、安装、启用、升级、禁用与卸载 | functional |
| 故障隔离 | 扩展崩溃、Provider 断连与事件风暴不影响核心鉴权、审计及其他 Pack | production 前必测 |
| Operation 边界 | 7 天训练、自动恢复、HPA 与调度不产生运行态 Operation；管理动作完整审计 | functional/production |
| 所有权交接 | 交接完成前 Operation 不标记成功；交接后 Operation 不写 spec；超时返回 `HANDOFF_TIMEOUT`；Owner 冲突可检出 | production 前必测 |
| Read Model | 重复/乱序/重放幂等，断连显示 stale，延迟可观测，Portal 不伪造实时状态 | production 前必测 |
| 通智统一 | 容器、AIJob、ModelService 使用同一租户/策略/配额/网络存储 Profile 与成本归属 | 按启用能力验收 |
| 单机训练 | 有/无 Dataset、两种 Runtime、失败分类、模型候选登记、原生性能对照 | functional |
| 多机训练 | gang/准入唯一 Owner、RDMA 实际生效、拓扑不满足拒绝、同环境 NCCL/业务基线 | production 候选 |
| 容错续训 | checkpoint 原子发布、完整性校验、整组恢复、不可重试错误不重启、恢复后指标验证 | production 前必测 |
| 数据与缓存 | Dataset 版本固定、权限与保留、冷/热缓存、回源、一致性与淘汰 | functional/production |
| 模型治理 | 登记/评估/发布/部署/撤回分离，未发布模型不可获得生产流量 | production 前必测 |
| 推理服务 | 外部模型直接部署、灰度回滚、弹性、长请求 drain、TTFT/TPOT/Token 成本 | production 候选 |
| 资源复用 | 阶段转换不跳过发布审批；分时复用有租约边界；弹性让渡不低于 minReplicas | functional |
| 加速器 | 至少 NVIDIA＋一类其他设备按认证矩阵验证；隔离等级可见；不支持组合明确拒绝；换算不产生超额分配 | 按型号分别认证 |
| 存储 | CSI 卷、对象、目录配额/仅记账、checkpoint 与缓存路径分别验证 | 按后端分别认证 |
| FinOps | 成本来源与价格版本可追溯；硬预算/排队/可抢占等策略按配置执行；生产不被擅自降配 | production 前必测 |
| 轻量与性能 | §10 控制面预算、扩展启停、投影延迟、交接时延、原生对照与 AI 业务指标达到批准门槛 | 绑定参考环境 |
| HCI | L1/L2/L3 按定义分别验收；未启用存储联合能力时不得越级宣传 | 按环境授权 |
| 混合扩展/能力组装 | 未启用零独立常驻进程、依赖无解拒绝、复用外部组件不误删、故障隔离 | functional/production |
| 原生治理 | Observe 无写、Govern 原生工具审计、Adopt 不双写、Manage 越权拒绝 | production 前必测 |
| 资源联合预留 | 最低需求不缩水、真实规格扣减、跨资源失败补偿、跨集群不重复派发 | production 前必测 |
| GPUStack 借鉴 | 组合 PoC、整卡基础路径、无重复设备分配、兼容性与退出 | 按组合认证 |
| 模型规划 | 显存估计/实际差异、硬约束拒绝、引擎切换、缓存隔离、调优人审 | functional/production |
| 目标侧自治 | 断连授权过期、旧 epoch 拒绝、恢复对账、业务维持 | production 前必测 |
| AI-Ops | 标注故障集、证据/未知状态、恶意日志、越权工具、跨租户、LLM 关闭 | production 前必测 |
| 正式补丁 | AI 不写代码/不签发/不执行，人工授权正式制品、灰度失败恢复、版本对账 | production 前必测 |

所有功能验收同时提供：Pack/Provider/目标版本、digest、配置、测试数据、原始结果、失败记录与复现步骤。功能存在不等于性能达标，lab 证据不等于生产授权。

---

## 13. 迁移清单

### 13.1 V4.0 → V5.1 文档与规格

1. 以 ADR-V5-001 修订 KERNEL-002，不再要求持续 Reconcile 进入 Operation；
2. 新增 `extension-runtime`、`model-serving`、统一计算与 HCI 分级规格；
3. 按 §9 修订 JOB/FABRIC/AI/SCHED/ACCEL/STO/COST 等既有 ID；
4. 将 V4.0 的固定性能倍数、文件存储与数据集强制表述标记为 superseded；
5. 用 §11 DAG 替换原 change backlog 依赖；
6. 保持现有代码进度与 `productionAuthorized` 状态，不因文档升级而改写完成度。

### 13.2 V5.0 → V5.1 差异处理

| V5.0 内容 | V5.1 处理 |
|---|---|
| ADR-V5-003（虚拟机定位） | **撤销**；ADR-V5-004/005/006 顺延为 003/004/005 |
| V5.0 §5.3 虚拟化接入约束 | 删除 |
| V5.0 §5.2 虚拟机工作负载行 | 删除 |
| V5.0 §9.2 COMPUTE-002/003（虚拟化条款） | 语义替换为"类型封闭"与"裸金属供给归位" |
| V5.0 §11.2 R6 虚拟化与 HCI 可选线 | 删除；HCI 认证并入 R5 |
| backlog `deliver-virtualization-provider` | 删除（原第 14 项） |
| `KERNEL-009` | 改为 `KERNEL-023`（避开 006–015 历史空档） |
| §6.2 `isolation: hardware-preferred` | 拆为 `isolation` + `isolationPreference`，并补 `sharing.mode` |
| 无 §4.3 交接协议 | 新增 |
| 无 §7.8 资源复用机制 | 新增 |
| 无 §0.4 现状基线 | 新增 |
| 无 §9.0 变更总账 | 新增 |
| 无 §14 治理纪律 | 新增 |

### 13.3 API 与数据兼容

- 现有 `GPU/VGPU/VRAM` 配额字段设置弃用周期，先增加结构化模型与双读适配，再停止新写入；
- **换算迁移必须逐条验证**（§7.3），区分旧请求含义与新最低需求/上限/实际分配；不得按比例整体缩放；
- 旧 AIJob/Job 若已有实现，通过转换 Webhook 或迁移命令保留 UID、审计与资产引用；
- SchedulingIntent 旧版本保留，新增解析结果中的 Owner 与 Provider 能力版本；
- ModelRegistry 既有数据映射为 ModelArtifact，新增 Release 而不是覆盖原事实；
- Read Model 重放前固定事件 schema 与去重键，防止迁移期间重复下发；
- Pack 安装记录补齐 digest、权限、配置版本、目标 UID 与迁移版本。

### 13.3.1 V5.1 → V5.2.1 兼容迁移

1. 先检查仓库与 ADR/Requirement 编号、真实实现和现有生产状态，保留 V5.1 历史记录；修订不得重复造领域。
2. 将 Pack 现有独立进程记录映射到 executionMode，不迁移运行中的 Owner；共享宿主仅在独立安全认证后启用。
3. Owner 交接先增加 epoch、幂等键与双读兼容，迁移期间暂停冲突变更，完成对账再启用 fencing；旧控制器不兼容时不得同时写。
4. 设备规格先影子计算，验证旧配额及实际分配；不可原地更换活跃设备管理器，按 drain/备份/回读/恢复流程迁移。
5. ModelService/AIJob 领域独立，RuntimeProfile 与估算为可选增强；未认证轻量目标不自动开放。
6. AI-Ops 安装默认只读身份、禁止执行工具；不迁移上一轮讨论中的 CodingAgentProvider、自主补丁或 AI 写权限（这些只是提议，未证明存在实现）。
7. 官方补丁目录与制品映射版本化；历史制品无源码映射时标 unknown，不能伪造 commit。
8. Profile/Composer 先 dry-run 输出差异，不自动对现有部署执行组装变更。

### 13.4 产品文案与承诺

建议统一使用：

> HNB Cloud 是开放可组装的云原生 AI 超融合平台，以轻量微内核、按需能力组装、通智资源协同、模型感知规划、分布式自治与证据驱动主动智能运维，实现统一治理、高效运行与持续优化。对外承诺必须注明实际认证档位、组合和环境；AI 仅提供诊断与建议。

避免在证据不足时使用：

- "所有异构芯片无差别统一调度"；
- "任意 GPU 都可无损切分和强隔离"；
- "RDMA 必然提升固定倍数"；
- "开启 GPUDirect 即所有数据直达显存"；
- "支持某开源项目即生产可用"；
- "AI 自主修复生产 Bug/生成补丁/自演进软件"；
- "当前已实现万级节点或所有芯片支持"。

---

## 14. 治理纪律

> 本节恢复 V4.0 §5.6 的反向核对条款。它在 V5.0 的全面重写中丢失，而正是它在此前一轮拦住了"重复建设存储领域"。

1. **三态标注**：每个 change 立项前，必须对涉及能力标注 **已实现 / 仅有壳 / 空白** 三态，并给出文件与符号级证据。已实现的只补规格与证据，不得重复建设。
2. **规格先行、代码为准**：判断进度以 git、代码与验收证据为准，不以 tasks 勾选为准。tasks 存在系统性滞后（`production-platform-hardening` 为 0/80 但多项代码已落地）。
3. **台账同步**：代码落地后必须同步勾选 tasks 并附证据，避免"代码已实现、tasks 为 0"的进度误判。
4. **不降级证据**：不得以 lab 证据替代 functional/production；不得以"配置已生效"替代实测性能。
5. **不静默降级**：能力不支持必须拒绝并给出原因码，禁止静默退化。
6. **不虚构引用**：Traceability 引用的上游 ID 必须真实存在；不存在时标注缺口而非假装引用。
7. **性能声明必须有实测**：禁止以"组件已安装"作为性能达标证据，须同环境对照。
8. **范围变更须走架构决议**：新增运行时类型、解除冻结项，必须通过完整架构决议变更，不得用普通 change 或"包装成 Provider"绕过。
9. **主线一致性与人机分权**：现场 AI 只能诊断建议；软件修复经正式主线/维护分支，补丁签名发布，人员批准升级。禁止 AI 直接或间接生产写入。
10. **反架构堆砌**：每新增常驻组件须证明不可复用、量化收益、资源预算、依赖和退出路径；不因竞品功能而默认安装。
11. **滚动事实纪律**：上游 latest/main 仅参照，选型锁定 tag/commit/许可证/兼容矩阵；无独立验证不得宣称已认证。

---

## 15. 最终架构原则（建议冻结）

1. **内核稳定，能力外置**：只有公共契约与最小治理进入内核，业务与厂商差异进入 Pack/Provider。
2. **按需不是只装得上**：扩展必须具备版本、依赖、权限、资源、迁移、健康、回滚与退出完整生命周期。
3. **管理动作受控，持续状态自治**：Operation 管一次性管理动作，控制器管 Reconcile，Read Model 管可观测事实，三者之间有显式交接。
4. **数据面不穿透中心**：训练、推理、RDMA、存储与高频遥测不得经过中心微内核。
5. **统一治理，不伪造等价**：通算与智算统一公共语义，但不把容器、训练与推理强塞入同一生命周期。
6. **能力协商，不做静默降级**：异构设备、调度、存储、网络与推理均按实际能力与证据开放。
7. **AI 是完整产品闭环**：开发、数据、训练、评估、模型发布、推理、运营与回收相互解耦又可组合。
8. **先 L2 后 L3**：先实现通智资源池级融合，再按客户需求完成计算/存储/网络联合超融合。
9. **轻量与性能均可测量**：资源预算、时延、投影、扩展启停、调度、训练与推理都有基线与对照。
10. **开放但有认证边界**：第三方可接入，生产承诺必须绑定版本、环境与证据等级。
11. **范围克制**：在 V1 门禁未过、智算主干未闭环前，不引入需要重建认证体系的新路线。
12. **智能但不越权**：AI 只读感知、诊断、预测、建议；人员决策，确定性执行器验证，正式软件主线唯一。
13. **自动组装不自动冒险**：以能力而非组件依赖为中心，组合变化显式授权；未启用能力无不必要开销。

---

## 16. 评审落地建议与版本结论

本版以保留 V5.1 有效工程约束为前提，完成核心架构收敛、GPUStack 借鉴、资源协同、轻量易用与智能运维边界的统一。建议评审顺序：

1. 冻结 §0.3 ADR，核对实际 OpenSpec/ADR 稳定 ID、源代码、认证证据及生产门禁；不假设历史数据仍为当前事实。
2. 首个垂直切片验证最小通算 + 外部模型整卡推理，另外选两个示例 Pack 验证不改内核的组装、启停和卸载。
3. 同环境对照 GPUStack Operator/HAMi 与整卡基础路径，选最小有效组合；不整体集成 GPUStack，不重复管理面。
4. 以现有生产硬化结合健康中心、证据索引、版本映射及正式补丁分析；只读 AI-Ops 独立认证，永不绕过人工变更授权。
5. 按 §10 批准实测预算、§11 实施 DAG、§12 验收矩阵，形成实际 change 与可复现证据；HCI-L2/L3 分别认证。

**最终产品原则**：不追求组件最多，而追求最小可用组合；不追求 AI 自主修改生产软件，而追求准确理解软件、发现问题与提供可信建议；不追求统一一切，而追求统一治理和开放可替换的原生执行。

### 文档适用性与核验边界

本稿基于上传的完整 V5.1 文档及本轮沟通形成，保留其历史代码规模、证据、规格和生产状态，不独立证明仓库现状。GPUStack 与 HolmesGPT 部分公开文档已核对，其余业界参照为机制级建议；未执行源码审计、许可证逐文件核验、PoC、压测或真实生产测试。所有新增接口示例、临时追踪键、资源目标和候选选型需按实际代码与证据冻结。本文不修改任何生产系统、源码或 OpenSpec 仓库。

---
