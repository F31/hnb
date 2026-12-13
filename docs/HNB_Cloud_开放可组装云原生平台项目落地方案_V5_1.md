# HNB Cloud 开放可组装云原生平台项目落地方案 V5.1

> **方案版本**：V5.1
> **文档性质**：基于 V5.0（评审完善稿）的审视与修订稿；自包含，可作为下一轮 ADR、OpenSpec change 与实施排期的共同输入
> **编制日期**：2026-12-11
> **上游输入**：`HNB_Cloud_开放可组装云原生平台项目落地方案_V4_0.md`、`..._V5_0_评审完善稿.md`
> **目标定位**：微内核、按需组装、轻量敏捷、性能高效、开放兼容的**通算与智算一体化平台**
> **范围边界**：本版**不包含虚拟化（KubeVirt 等）路线**，沿用 V4.0 §0.4 的冻结结论，理由见 §3.7
> **重要声明**：本文是设计与规格修订稿，不代表相关代码已实现，也不改写 V4.0 记录的真实进度；`productionAuthorized=false` 与 V1 生产门禁优先级保持不变

---

## 0. 执行摘要

### 0.1 总体判断

V4.0 的工程治理基础应继续保留：微内核与 Provider 化、不可变发布与 OCI 制品、CapabilitySnapshot 能力协商、证据分级与阶段门禁、"作业不是 Operation""调度决策不是 Operation"、智算可关闭且关闭后 T0/T1 仍须通过。

V5.0 在此基础上做了有价值的纠偏与补强（详见 §1.1）。但经逐节审视，仍有以下八个结构性问题未闭合，其中第 8 项是 V5.0 自身引入的新缺口：

| 序号 | 结构性问题 | 风险 | V5.1 处理 |
|---|---|---|---|
| 1 | 内核最小职责、扩展运行形态与扩展兼容契约不够具体 | 能力继续向核心堆积，形成"名义微内核" | 内核负清单、PackRelease/PackInstallation 分离、独立进程扩展与兼容协商（§3.2–3.6） |
| 2 | "所有写操作必须经持久化 Operation"过度绝对化 | 与声明式 Reconcile 冲突，中心链路成为吞吐与可用性瓶颈 | Operation 限定为受治理的管理动作；持续协调、调度、数据面退出 Operation（§1.2 A、§4.1） |
| 3 | 推理仅作为训练闭环末端与调度转换结果 | 无法独立承载模型上线、灰度、弹性和流量治理 | 新增独立 ModelService/ServingProvider/ModelRelease 领域（§6.7–6.9） |
| 4 | 队列准入、成组调度、Pod 放置与抢占被混为一个 Provider 能力 | Kueue、Volcano 等实现难以等价替换，易出现多控制器冲突 | 拆分准入责任链与放置责任链，按能力协商，不假装接口等价（§1.2 C、§7.1） |
| 5 | `VGPU=1–100` 被当作通用异构资源语义 | 无法表达显存、算力、隔离、拓扑与厂商差异 | 结构化 AcceleratorRequest + Provider 能力模型（§7.3） |
| 6 | 数据缓存、checkpoint、模型登记与发布边界不完整 | "接入存储"被误认为数据平台，"训练成功"被误认为可上线 | Dataset/Cache/Checkpoint/ModelArtifact/ModelRelease 分层（§6.4–6.7） |
| 7 | "轻量、高性能"缺少统一测量口径 | 只能证明功能存在，不能证明平台高效 | 控制面预算、投影延迟、扩展启停、调度与 AI 业务基准（§10） |
| 8 | **KERNEL-002 修订后，Operation 与控制器之间的所有权交接语义未定义** | 出现"Operation 已下发、控制器不接管"或"双方重复写同一字段"的悬空态 | 新增所有权交接协议：交接记录、generation 契约、写权限封闭（§4.3） |

### 0.2 一句话目标架构

**HNB Cloud 内核只负责身份、策略、目录、发布、执行、事件与投影等稳定公共契约；容器、训练、推理、存储、网络、加速器、边缘与成本治理均通过可独立生命周期的能力包与 Provider 按需接入；管理动作受控，声明式状态持续协调，高吞吐数据面不经过中心内核。**

### 0.3 本版必须通过的架构决议

| ADR | 决议主题 | 建议结论 | 对上游的影响 |
|---|---|---|---|
| ADR-V5-001 | Operation 的边界 | 撤销"所有写操作均进入 Operation"，改为"所有受治理的平台管理动作进入 Operation" | 修订 KERNEL-002 及相关 Traceability |
| ADR-V5-002 | 扩展运行模型 | 后端扩展以独立进程/控制器/Agent 为主，禁止把不可移植的进程内动态库热加载作为核心机制 | 新增 `extension-runtime` 规格（PACK-*） |
| ADR-V5-003 | AI 超融合范围 | 分管理级、资源池级、基础设施级三档，宣传与验收必须标明档位 | 新增 HCI-001/002 |
| ADR-V5-004 | 训练与推理对象 | AIJob 与 ModelService 分离；模型登记、发布、部署、下线分离 | 修订 JOB-*，新增 SERV-*、AI-010/011 |
| ADR-V5-005 | 异构资源语义 | 废除通用 `VGPU` 百分比承诺，采用结构化请求与 Provider 能力差异 | 修订 ACCEL-* 与配额模型 |

> **相对 V5.0 的 ADR 变更**：V5.0 的 `ADR-V5-003（虚拟机定位：KubeVirt 作为 VirtualizationProvider）`**已撤销**。原 ADR-V5-004/005/006 顺延为 V5.1 的 003/004/005。撤销理由见 §3.7——该决议未回应 V4.0 拒绝虚拟化的原始理由（认证底座与 certified 证据），仅以"不新增第四种 RuntimeTarget"绕开了分类问题，属逻辑跳跃。

### 0.4 现状基线（实测，非推断）

本方案的所有"已实现/空白"判断以下列实测数据为准（HEAD `8473c71`，2026-11-29）：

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

### 0.5 V5.1 相对 V5.0 的变更（审视结论摘要）

| 类别 | 变更 | 原因 |
|---|---|---|
| 范围移除 | 删除全部 KubeVirt/虚拟化设计（ADR-V5-003 原、V5.0 §5.3、VM 工作负载行、R6 阶段、`deliver-virtualization-provider`、COMPUTE-002/003 虚拟化条款、文案与验收中的 VM） | 用户指令；且原冻结理由未被回应（§3.7） |
| 逻辑修复 | 新增 §4.3 所有权交接协议 | V5.0 修订 KERNEL-002 后未定义 Operation→Controller 交接，属自引入缺口 |
| 逻辑修复 | 新增 §7.8 资源复用机制 | V5.0 把"训练转推理"正确改为发布流程后，分时复用与弹性让渡两个真正兑现资源节约的机制丢失 |
| 逻辑修复 | 恢复首实现定位：Kueue（调度）、HAMi（切分）、KServe+vLLM（服务） | V5.0 把全部实现并列"可选"，等于没有决定，无法排期 |
| 完整性 | 新增 §0.4 现状基线 | V5.0 只有免责声明，缺实测进度，读者无法判断能力真伪 |
| 完整性 | 新增 §9.0 Requirement 变更总账 | V5.0 按领域散列修订，无总账，无法审计覆盖面 |
| 完整性 | 新增 §14 治理纪律（含三态标注） | V4.0 §5.6 的反向核对条款在重写中丢失，而它正是上一轮拦住"重复建设存储领域"的机制 |
| 完整性 | 补 AI-006 修订 | §7.4 实质改写设备治理语义（AllocationOwner/5 故障态/unknown 不按 0 回收），但 §9 漏列 AI-006 |
| 合理性 | `KERNEL-009` 改为 `KERNEL-023` | 006–015 是全库从未使用的历史空档，空档通常意味着编号已退役，不应回填 |
| 合理性 | §7.3 补换算舍入规则 | 改用量纲后，`40.5Gi → gpumem` 存在舍入，向上取整会造成超额分配 |
| 合理性 | 统一 `isolation` 枚举与 `sharing.mode` | V5.0 §6.2 示例 `hardware-preferred` 与 §7.3 枚举 `hardware/software/none/unknown` 不一致 |
| 合理性 | 收紧 §4.2 "CAPI/Flux 可作为 Provider 实现"的表述 | 原表述过宽，易被读成解冻 CAPI 写入口 |
| 合理性 | §10 补参考硬件与测量口径前置定义 | 无参考硬件却给出 ≤2GiB/≤0.5vCPU，数值不可复核 |
| 说明 | 国产芯片多卡切分矩阵移入认证目录 | 矩阵易腐烂，方案只保留"必须声明 + 明确拒绝"原则 |

---

## 1. 评审结论：保留、调整、补齐与纠偏

### 1.1 必须保留的既有设计

| 既有设计 | 保留理由 | 后续要求 |
|---|---|---|
| 微内核与 Provider 化 | 与按需组装、开放生态目标一致 | 用内核负清单与独立扩展进程落实，而非只保留概念 |
| 四平面解耦 | 应用市场、制品、运行治理、AI 增强职责清晰 | Edge Pack 继续不是第五平面 |
| OCI 优先、内容寻址、发布不可变 | 支持离线、审计、回滚与供应链安全 | CapabilityPack 与 AI 模型制品复用同一原则 |
| CapabilitySnapshot | 是开放异构与避免静默降级的关键 | 扩展为调度、设备、缓存、推理能力协商 |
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

| 领域 | 首选开放接口 | 首个参考实现（本版指定） | 可选替代实现 | 架构要求 |
|---|---|---|---|---|
| 训练 | AIJob/WorkloadIntent | **Kubeflow Trainer V2（TrainJob）** | JobSet、MPI、KubeRay、自定义 Provider | 平台对象不泄漏单一框架 CR；原生对象仍是 Provider 内部事实源 |
| 准入与调度 | SchedulingIntent＋Capability | **Kueue**（不替换 kube-scheduler） | Volcano（需完整 gang/抢占栈时）、其他合规 Provider | 区分准入、成组、放置与抢占；单工作负载唯一责任链 |
| 模型服务 | ModelService/ServingProvider | **KServe＋vLLM** | Triton、SGLang、自定义 ServingProvider | 运行时、网关与弹性可替换；平台不直接实现推理引擎 |
| 推理入口 | Gateway API Inference Extension | 兼容现有 Gateway 实现 | 其他模型感知路由 | 模型感知路由是可选能力，不绑定某个 Gateway 产品 |
| 加速器切分 | AcceleratorProvider＋DRA/设备插件适配 | **HAMi**（vCUDA 软隔离 + MIG 动态） | 厂商 device plugin、DRA 原生驱动 | 明确隔离等级与能力差异，不以资源名映射冒充统一 |
| 数据缓存 | DataRuntime/CacheProvider | 本地缓存 + 分布式缓存（Fluid/Alluxio/JuiceFS 择一） | 并行文件系统加速层 | 缓存不是 Dataset 本身，须支持命中、容量、一致性与淘汰观测 |
| 血缘 | 内部 LineageRecord＋开放交换 | 内部事实源 | OpenLineage 适配 | 内部资产事实源与外部血缘交换解耦 |
| 可观测 | OpenTelemetry/Prometheus 兼容接口 | 用户既有或可替换后端 | — | 指标、日志、追踪、事件关联；高基数遥测不写入内核事务库 |
| 成本 | CostProvider | 集群内成本分配（OpenCost 类） | 云账单、企业财务系统适配 | OpenCost 是成本分配来源之一，不等于预算与财务事实源 |
| 镜像分发 | DistributionProvider | Registry 预热 | Dragonfly 等 P2P | 镜像分发与训练数据缓存分开建模 |

> **"首个参考实现"的含义**：仅表示该实现是当前排期与 Conformance 的第一目标，**不构成内核依赖，也不排除替代**。这是对 V5.0 的修正——把全部实现并列"可选"会让方案无法排期。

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

### 3.1 五层架构，四平面保持不变

```text
┌─────────────────────────────────────────────────────────────────────┐
│ 体验层：Portal / CLI / API / 第三方门户 / UI Extension              │
├─────────────────────────────────────────────────────────────────────┤
│ HNB Microkernel                                                     │
│ 身份与租户｜策略与授权｜资源目录｜不可变发布｜计划与 Operation       │
│ Pack 注册与依赖｜事件总线｜Read Model 投影契约｜审计｜证据索引        │
├─────────────────────────────────────────────────────────────────────┤
│ Capability Packs（默认最小安装，按 Profile/场景启用）                │
│ 应用交付｜多集群｜网络｜存储｜可观测｜安全｜成本｜边缘               │
│ 加速器｜调度｜AI 训练｜数据缓存｜模型登记｜推理服务                  │
├─────────────────────────────────────────────────────────────────────┤
│ Runtime / Provider / Agent                                          │
│ KubernetesTarget｜ContainerEngineTarget｜EdgeRuntimeTarget          │
│ Training/Serving/Scheduling/Storage/Network/Accelerator Providers   │
├─────────────────────────────────────────────────────────────────────┤
│ 数据面：业务流量｜训练样本与 checkpoint｜RDMA/NCCL｜推理 Token        │
│ 指标/日志/追踪批量管道（不穿透中心微内核）                           │
└─────────────────────────────────────────────────────────────────────┘

四平面仍为：应用市场、统一制品存储、运行治理、AI Extension Plane。
上图是职责分层，不新增第五平面；Edge Pack 为可选能力。
```

### 3.2 微内核最小职责

| 内核服务 | 必须负责 | 不应负责 |
|---|---|---|
| Identity & Tenancy | 身份、租户、项目、服务账号、授权上下文 | 具体训练框架权限与推理引擎内部用户 |
| Policy & Admission | 管理动作授权、策略包、风险等级与审批策略 | 每个 Pod 的持续 Reconcile |
| Catalog & Resource Directory | RuntimeTarget、Pack、Provider、资产与能力的统一索引 | 保存全部高频指标或全部 Kubernetes 对象 |
| Release & Artifact Reference | 不可变版本、摘要、依赖锁、签名与 SBOM 引用 | 训练框架、模型运行时的业务逻辑 |
| Planner & Operation | 管理动作计划、执行、补偿、重试与审计 | 长时训练状态、调度循环、推理请求 |
| Pack Manager | 注册、解析依赖、安装/启停/升级/卸载编排 | 承载所有扩展业务代码 |
| Event & Projection Contract | 事件信封、幂等、顺序、重放、投影健康 | 同步聚合所有集群状态到核心写事务 |
| Audit & Evidence Index | 管理动作审计、证据元数据与完整性校验 | 保存无上限原始日志与大对象 |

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

若某项能力必须进入内核，提案必须证明：所有最小部署都需要它、无法通过稳定 SPI 隔离、关闭后内核仍具备一致语义，并同时给出资源预算与退出方案。

### 3.4 CapabilityPack、PackRelease 与 PackInstallation

| 对象 | 含义 | 事实特征 |
|---|---|---|
| CapabilityPack | 能力包的逻辑身份与兼容契约 | 稳定名称、Owner、API/SPI 范围 |
| PackRelease | 某一不可变版本制品 | OCI digest、签名、SBOM、依赖、权限、迁移与测试证据 |
| PackInstallation | 某目标上的安装实例与期望状态 | 目标 UID、版本、配置版本、启停意图、实际健康与投影状态 |

**按需加载的实现原则**：

1. 后端业务扩展以独立 Deployment/Service、控制器或 Agent 为主，可独立安装、启停与升级；
2. Provider 可位于管理侧或目标侧，目标侧 Agent 支持断连与重连；
3. UI Extension 可按签名清单动态加载，但必须受版本、权限、CSP 与故障隔离约束；
4. 不把 `.so`/进程内插件热加载作为跨语言、跨版本的公共机制；
5. 启用扩展不得重启整个内核；内核升级不得强制升级全部扩展；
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

## 4. 执行、事实源与 Read Model

### 4.1 四类路径分开治理

| 路径 | 典型动作 | 是否使用 Operation | 状态事实源 |
|---|---|---:|---|
| 平台管理动作 | 安装 Pack、升级、修改队列、批准模型发布、回收租约 | 是 | Operation＋对应领域对象 |
| 声明式提交 | 创建 AIJob、ModelService、Application 期望状态 | 提交流程使用一个短 Operation | 领域对象＋Owner 控制器 |
| 持续协调 | Reconcile、HPA、故障恢复、调度绑定、checkpoint 周期任务 | 否 | 原生对象/Provider＋Read Model |
| 高频数据面 | NCCL、RDMA、推理请求、训练 IO、指标日志批量采集 | 否 | 数据面系统与遥测后端 |

### 4.2 唯一 Owner 与无旁路的正确含义

"无旁路"不应解释为所有请求都经过同一个中心服务，而应解释为：

1. 同一对象或字段只有一个声明式 Owner；
2. 所有 Owner 均注册其权限、API 版本、冲突处理与状态投影；
3. 管理动作不可绕过身份、策略、审计与不可变发布；
4. 外部 GitOps/Flux 等声明式工具**只能作为某个 Provider 的内部实现**，不得成为平台写入口，不得与 HNB 双写同一字段；
5. 紧急运维通道必须显式 Break-Glass、限时授权并事后对账。

> **对 V5.0 表述的收紧**：V5.0 原文把"CAPI"与 GitOps/Flux 并列称为"可作为 Provider 的声明式实现"，容易被读成解冻 CAPI。V4.0 的冻结针对的是"**CAPI 作为 HNB 的写入口事实源**"，不是"CAPI 代码不可出现在任何 Provider 内"。本版按后者表述，避免歧义，同时不放宽冻结边界。

### 4.3 所有权交接协议

> **本节为 V5.1 新增**。V5.0 把"所有写操作经 Operation"改为"管理动作经 Operation"后，必然出现"Operation 写完之后归谁"的交接问题，但 V5.0 未定义，形成悬空态。

对每个"提交类"管理动作（AIJob、ModelService、Application），平台 SHALL 执行显式交接：

| 阶段 | 写入方 | 规则 |
|---|---|---|
| 提交与固化 | Operation | 校验身份、配额、策略、能力；固化不可变引用与初始 `generation` |
| 首次下发 | Operation | 创建/更新领域对象，写入 `spec` 与 `handoff` 标记 |
| 交接完成 | Operation → Provider 控制器 | Operation 标记 `handoff.completedAt`、`handoff.ownerRef`、`handoff.generation` |
| 持续协调 | Provider 控制器 | 只增量更新 `status` 与自身拥有的子资源，不再改动 `spec` |
| 用户变更 | 新的短 Operation | 递增 `generation`，重复交接 |

**硬约束**：

1. Operation 在 `handoff.completedAt` 之后 **SHALL NOT** 再写同一对象的 `spec` 字段；违反视为越权写，须产生审计事件并拒绝。
2. Provider 控制器 **SHALL NOT** 修改 `spec`；如需修正期望状态，只能写 `status` 中的 `proposedSpec` 并等待用户或策略确认。
3. 交接超时（默认 5 分钟）未完成，Operation 进入 `degraded` 并暴露 `HANDOFF_TIMEOUT`，**不得**标记为成功。
4. 同一对象存在多个候选 Owner 时，以 `handoff.ownerRef` 为准；其他控制器必须主动放弃并记录。
5. `observedGeneration < generation` 时，读接口必须返回 `stale`，不得展示为已生效。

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
      memory: 60Gi                # 标准资源量；单位换算规则见 §7.3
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
2. **Volcano 作为第二实现**：仅在确需完整 gang 调度、DRF 与抢占栈时引入，且必须显式 `schedulerName`；
3. **同一集群 SHALL NOT 同时启用多个替换型调度器**；双调度器共存需逐 Pod 显式 `schedulerName`，漏标即被默认调度器接管，故障极难定位；
4. 两者对应不同 Pack，**但平台接口不得假装所有字段完全等价**——能力必须分项协商。

> V5.0 把 Kueue 与 Volcano 并列为"可对应不同 Pack"而未给倾向，等于没有决定，无法排期。本版恢复 V4.0 已确认的优先次序。

### 7.2 冲突防护

- 每个工作负载记录 `admissionOwner`、`placementOwner` 与解析后的责任链版本；
- Webhook/Controller 仅处理带有本 Provider 标识的对象；
- 同一 Pod 只能由一个调度器绑定；
- 同一 workload 不得被 Kueue、Volcano 等多个准入门重复 Adopt；
- DRA 与传统 extended-resource 分配路径不得对同一设备同时生效；
- 调度能力停用时先停止新准入，不得直接删除 CRD/Webhook 导致既有对象失效；
- 抢占失败或设备不支持抢占时，回退为排队/显式释放，并展示真实原因；
- **DRA 资源不参与抢占**：`elasticYield` 与 `preemption` 在启用 DRA 的设备上 SHALL NOT 依赖 DRA 完成回收，必须由调度层 preemption 承担，或退化为"排队等待 + 显式释放"。

### 7.3 AcceleratorRequest 结构化资源模型

```yaml
accelerator:
  class: nvidia-h100-sxm
  count: 2
  memory: 40Gi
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

**单位换算规则（V5.1 新增，必须实现）**：

| 规则 | 要求 |
|---|---|
| 权威单位 | 平台内部以标准资源量（byte 精确）为唯一权威；对外展示可换算 GiB |
| Provider 单位声明 | Provider 必须声明其资源名与单位（如 `nvidia.com/gpumem` = MiB 整数） |
| 换算方向 | 平台量 → Provider 量必须**无损**；无法无损时按**向下取整**，并向用户提示实际分配值 |
| 禁止 | SHALL NOT 向上取整后仍按请求值记账——会导致超额分配与配额透支 |
| 校验 | 换算后必须回读校验：`实际分配 ≤ 请求`，否则拒绝并返回 `ACCEL_ROUNDING_OVERCOMMIT` |
| 记账 | 配额扣减以**实际分配值**为准，不以请求值扣减 |

> 这是 V4.0 `VRAM=MiB 整数` 契约的演进：V4.0 直接以 MiB 为记账单位（对齐 HAMi），V5.1 改以标准量纲为权威单位并显式定义换算。两者都能避免单位歧义，但 V5.1 的方案能同时支持显存与算力两类量纲，且不会因为将来出现非 MiB 粒度的设备而返工。**旧字段迁移时必须按上表逐条验证，不得直接按比例缩放。**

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
- 所有转换经 Operation 执行，失败可回滚到上一 intent 版本。

---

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

## 9. OpenSpec 修订建议（保留稳定 ID）

> 本节是 delta 规格基线。实施时应拆入对应 change，并补充完整 GIVEN/WHEN/THEN、错误码、API 版本与证据链接。**已存在 ID 不换号**；语义变化通过 Requirement 修订与 ADR 记录，避免静默改写历史。

### 9.0 Requirement 变更总账

| 类别 | 数量 | 说明 |
|---|---:|---|
| 上游基线修订 | 1 | `KERNEL-002`（openspec 已存在，非本文档定义） |
| V4.0 文档内 Requirement：修订 | 37 | 含 AI-006（§7.4 实质改写其语义） |
| V4.0 文档内 Requirement：保留不动 | 3 | `COST-001`、`STO-009`、`BLUE-006` |
| **V4.0 文档内合计** | **40** | 与 V4.0 §3 的 40 条一致 |
| 新增 | 22 | `KERNEL-023`、`PACK-001~006`、`PROV-OWN-001`、`READ-001`、`COMPUTE-001~003`、`HCI-001~002`、`AI-010~011`、`SERV-001~006` |
| **本版纳入的 Requirement 引用合计** | **62** | 40 继承 + 22 新增 |

**ID 编号说明**：

- V5.0 使用 `KERNEL-009`。实测 `KERNEL-006~015` 是**全库从未出现过的空档**（现有为 001–005 与 016–022）。空档在稳定 ID 体系中通常意味着编号已被退役，回填会与历史语义冲突，因此本版改用 **`KERNEL-023`**（严格单调递增）。
- 新增前缀 `PACK`、`PROV-OWN`、`READ`、`COMPUTE`、`HCI`、`SERV` 均经全库检索确认零占用。
- `AI-010/011` 与现有 `AI-001~005`（openspec）、`AI-006~009`（V4.0 文档）连续，无冲突。

### 9.1 内核与扩展运行时

| ID | 修订后 SHALL 语义 | 类型 |
|---|---|---|
| KERNEL-002 | 所有受治理的平台管理动作 SHALL 经持久化 Operation；声明式 Reconcile、调度决策、自动弹性、故障恢复与数据面流量 SHALL NOT 进入 Operation | 修订 |
| KERNEL-023 | 内核 SHALL 仅包含最小公共服务；新增内核依赖 SHALL 提交负清单例外说明、资源预算与退出方案 | 新增 |
| PACK-001 | 平台 SHALL 分离 CapabilityPack、不可变 PackRelease 与目标侧 PackInstallation | 新增 |
| PACK-002 | PackRelease SHALL 声明 API/SPI 版本、内核兼容范围、依赖、权限、资源预算、迁移、健康、回滚、签名、SBOM 与离线制品 | 新增 |
| PACK-003 | 后端扩展 SHALL 以独立进程/控制器/Agent 运行；启用或停用扩展 SHALL NOT 要求整体重启内核 | 新增 |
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

> **相对 V5.0 的变更**：V5.0 的 `COMPUTE-002/003` 是虚拟化条款（VirtualizationProvider 接入、VirtualizationPack 未安装时容器可用）。本版改为**类型封闭**与**裸金属供给归位**两条，语义完全替换，不保留虚拟化表述。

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
| ACCEL-001 | 使用带单位的结构化 AcceleratorRequest；Provider 声明设备、资源名、单位、共享、隔离、拓扑与可执行性；换算须符合 §7.3 的无损/向下取整与回读校验规则 |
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
| HNB 核心空载 RSS（不含 K8s、外部 DB、Registry、遥测后端） | ≤ 2 GiB | 连续 30 分钟，分别列出进程明细 |
| HNB 核心空载 CPU 平均值 | ≤ 0.5 vCPU | 连续 30 分钟，排除首次启动与迁移 |
| 已认证只读管理 API P95 | ≤ 300 ms | 在声明的参考并发与数据规模下 |
| 管理动作受理 P95（不含实际执行） | ≤ 500 ms | 包含鉴权、校验与持久化，不含外部 Provider 执行 |
| 核心重启至 Ready | ≤ 120 s | 已提交 Operation 不丢失，可恢复执行或明确补偿 |
| 普通扩展启用 P95（镜像已缓存、无数据迁移） | ≤ 180 s | 不重启内核，既有管理 API 可用 |
| 扩展停止接纳 P95 | ≤ 60 s | 不默认驱逐业务，后续 drain 时间单列 |
| Read Model 常规投影延迟 P95 | ≤ 5 s | 指定事件速率；显示 lag，突发时背压不阻塞核心 |
| 所有权交接完成 P95 | ≤ 60 s | 从 Operation 首次下发到 Provider 声明 Owner（§4.3） |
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

## 11. 无循环依赖的实施路线

### 11.1 推进原则

- V1 生产硬化仍是第一优先级，本文不改变现有生产授权状态；
- 先冻结契约与资源语义，再实现 Provider，避免多个团队围绕错误模型并行开发；
- 单机 AIJob 不依赖高速 Fabric，多机业务验收才依赖 Fabric；
- Dataset 不是 AIJob 全局前置，因此数据资产与作业可并行；
- ModelService 可从外部已发布模型起步，不依赖训练链路全部完成；
- 智算主干与 HCI-L3 认证解耦，避免形成大一统发布。

### 11.2 推荐阶段

| 阶段 | 范围 | 主要交付 | 退出门槛 |
|---|---|---|---|
| R0：生产基线 | 既有 V1 门禁 | HA、备份恢复、air-gap、Gateway/Storage、非实现者复装、证据 | 原 V1 生产门禁通过，智算不抢占资源 |
| R1：架构纠偏与契约 | ADR-V5-001~005、KERNEL/PACK/READ、统一资源模型 | 内核负清单、Pack 清单、扩展生命周期、Operation 边界与交接协议、AIJob/ModelService API 草案 | 两个示例 Pack 不改内核完成安装/启停/升级；关闭后 T0/T1 全绿；交接协议有测试用例 |
| R2：单机通智闭环 | AIJob、Trainer/JobSet Provider、基础设备、可选 Dataset、模型候选 | 单机与单机多卡训练、状态投影、失败分类、ModelArtifact | 7 天长时作业不占用运行态 Operation；无数据集场景可跑；至少两种 Runtime 可插拔 |
| R3：多机高性能 | SchedulingIntent、Fabric、拓扑、checkpoint、CacheProvider | 多机训练、唯一调度责任链、RDMA/NCCL 验证、恢复演练 | 同环境基线达标；整组恢复与 checkpoint 校验通过；无静默降级 |
| R4：模型发布与推理 | ModelEvaluation/Release、ModelService、ServingProvider、Gateway | 外部模型直接部署、训练模型发布、灰度、弹性、SLO 与成本 | 登记/发布/部署隔离；滚动与回滚、长请求 drain、推理指标齐全 |
| R5：生产运营与超融合认证 | 三口径看板、FinOps、租约、审计证据、故障与升级、HCI 分级认证 | 成本对账、预算策略、设备回收、Pack 金丝雀与重放、L1/L2/L3 分别认证 | 生产故障、升级、卸载与预算策略演练通过；HCI 证据与宣称档位一致 |

> 相对 V5.0：原 R6"虚拟化与 HCI 可选线"已删除。HCI 分级认证并入 R5，按 L1/L2/L3 分别验收，不设虚拟化前置。

### 11.3 Change backlog 重排

| 顺序 | Change ID | 依赖 | 说明 |
|---:|---|---|---|
| 1 | `define-v5-architecture-decisions` | 无 | 通过五项 ADR，修订 KERNEL-002，确认运行时类型封闭与虚拟化排除 |
| 2 | `harden-capability-pack-runtime` | 1 | PackRelease/Installation、权限、依赖、资源、迁移、健康与卸载 |
| 3 | `define-unified-compute-contracts` | 1 | ResourcePool/Class、SchedulingIntent、AcceleratorRequest、公共 Profile、配额条款沉淀 |
| 4 | `deliver-aijob-contract-and-read-model` | 2、3 | AIJob、TrainingProvider、事件与投影、所有权交接；不要求 Dataset 必先实现 |
| 5 | `deliver-dataset-and-lineage-contracts` | 3 | Dataset、LineageRecord、外部数据引用；可与 4 并行 |
| 6 | `deliver-single-node-training-loop` | 4；设备 Provider 可用 | 单机/单机多卡、Runtime、ModelArtifact 候选；可复用 5 |
| 7 | `deliver-accelerator-governance` | 3 | 设备能力、结构化资源、健康与 Owner（含 AI-006 五态）；不强依赖完整调度 Pack |
| 8 | `deliver-scheduling-responsibility-chain` | 3 | 准入/放置 Owner、Kueue 首实现、冲突防护与重复 Adopt 检测 |
| 9 | `deliver-high-speed-fabric` | 3；物理网络就绪 | Fabric 安装与能力验证可早于 AIJob，多机业务验收依赖 6、8 |
| 10 | `deliver-checkpoint-and-cache-runtime` | 4、5；目标存储可用 | Checkpoint、CacheProvider、恢复与冷/热缓存基线 |
| 11 | `deliver-multinode-training-loop` | 6、8、9、10 | 多机训练、拓扑、容错、性能证据 |
| 12 | `deliver-model-release-and-serving` | 2、3；模型可外部导入 | 不与训练闭环形成循环；训练转服务时复用 5/6 |
| 13 | `deliver-ai-operations-and-finops` | 6 或 12 至少一条业务路径 | 成本、预算、租约、看板、证据与 SLO |
| 14 | `certify-ai-hci-levels` | 按目标档位选择依赖 | L1/L2/L3 分别认证，不设不必要的全量前置 |

> 该 DAG 消除了 V4.0 中"数据资产依赖作业、作业又以 AI-007 为前置"的循环，也避免 Fabric 与作业互相成为安装前置。原 V5.0 第 14 项 `deliver-virtualization-provider` 已移除。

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
- **换算迁移必须逐条验证**（§7.3 规则表），不得按比例整体缩放，避免历史配额被放大或缩小；
- 旧 AIJob/Job 若已有实现，通过转换 Webhook 或迁移命令保留 UID、审计与资产引用；
- SchedulingIntent 旧版本保留，新增解析结果中的 Owner 与 Provider 能力版本；
- ModelRegistry 既有数据映射为 ModelArtifact，新增 Release 而不是覆盖原事实；
- Read Model 重放前固定事件 schema 与去重键，防止迁移期间重复下发；
- Pack 安装记录补齐 digest、权限、配置版本、目标 UID 与迁移版本。

### 13.4 产品文案与承诺

建议统一使用：

> HNB Cloud 以微内核提供统一治理与开放扩展契约，通算与智算共享身份、策略、资源池、制品、可观测与成本体系；训练、推理、存储、网络与异构加速均通过可认证能力包按需启用。

避免在证据不足时使用：

- "所有异构芯片无差别统一调度"；
- "任意 GPU 都可无损切分和强隔离"；
- "RDMA 必然提升固定倍数"；
- "开启 GPUDirect 即所有数据直达显存"；
- "支持某开源项目即生产可用"。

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

---

## 16. 评审落地建议

下一轮评审不应继续增加组件清单，而应先完成三项决策：

1. **批准 ADR-V5-001~005**，尤其是 Operation 边界与所有权交接、结构化加速器模型、AI 超融合档位定义；
2. **确认范围排除**：虚拟化/KubeVirt 路线维持排除（§3.7），如未来重启须走架构决议变更并给出认证矩阵重建成本；
3. **选择一个第三方示例 Pack 与一个 TrainingProvider 做"不改内核"的垂直验证**，同时用同一参考环境建立 Minimal 控制面、单机训练、多机训练与推理的原生基线，随后再冻结量产 SLO。

完成这三项后，V5.1 才能从"架构完整的文档"转化为"可验证、可组装、可交付的平台工程路线"。

