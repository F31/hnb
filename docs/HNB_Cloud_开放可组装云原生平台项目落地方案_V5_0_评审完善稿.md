# HNB Cloud 开放可组装云原生平台项目落地方案 V5.0（评审完善稿）

> **方案版本**：V5.0-review
> **文档性质**：基于 V4.0 的架构评审与完善建议，可作为下一轮 ADR、OpenSpec change 和实施排期的共同输入
> **编制日期**：2026-12-11
> **评审输入**：`HNB_Cloud_开放可组装云原生平台项目落地方案_V4_0.md`
> **目标定位**：基于微内核、按需组装、轻量敏捷、性能高效、开放兼容的通算与智算一体化 AI 超融合平台
> **重要边界**：本文是设计与规格修订稿，不代表相关代码已经实现，也不改变 V4.0 已记录的真实进度；`productionAuthorized=false` 与 V1 生产门禁优先级保持不变

---

## 0. 执行摘要

### 0.1 总体判断

V4.0 已经具备较好的工程治理基础，尤其是以下四点应继续保留：

1. 以微内核、CapabilityPack 和 Provider 控制平台复杂度；
2. 以不可变发布、OCI 制品、能力快照、证据分级和阶段门禁约束交付；
3. 明确“作业不是 Operation”“调度决策不是 Operation”；
4. 智算能力可关闭，关闭后 T0/T1 基线仍须通过。

但 V4.0 尚未完整达到“轻量微内核、通智一体、AI 超融合”的目标。主要差距不是缺少更多组件名称，而是以下八个结构性问题：

| 序号 | 结构性问题 | 风险 | V5.0 处理 |
|---|---|---|---|
| 1 | 内核最小职责、扩展运行形态和扩展兼容契约不够具体 | 能力继续向核心堆积，形成“名义微内核” | 定义内核负清单、PackRelease/PackInstallation、独立进程扩展和兼容协商 |
| 2 | “所有写操作必须经持久化 Operation”过度绝对化 | 与声明式 Reconcile 冲突，中心链路成为吞吐与可用性瓶颈 | Operation 限定为平台管理动作；持续协调、调度和数据面退出 Operation |
| 3 | 通算主要等同容器应用，虚拟机、裸金属和 HCI 范围不清 | 通智一体成为“同一门户管理两类资源”，而非真正统一 | 统一治理与资源语义；虚拟化作为 KubernetesTarget 的可选 Provider |
| 4 | 推理仅作为训练闭环末端和调度转换结果 | 无法独立承载模型上线、灰度、弹性和流量治理 | 新增独立 ModelService/ServingProvider/ModelRelease 领域模型 |
| 5 | 队列准入、成组调度、Pod 放置和资源抢占被混为一个 Provider 能力 | Kueue、Volcano 等实现难以等价替换，容易出现多控制器冲突 | 拆分准入责任链与放置责任链，按能力协商，不假装接口完全等价 |
| 6 | `VGPU=1–100` 被设为通用异构资源语义 | 无法表达显存、算力、隔离、拓扑及厂商差异 | 改为带单位的结构化 AcceleratorRequest 与 Provider 能力模型 |
| 7 | 数据缓存、checkpoint、模型登记与模型发布边界不完整 | “接入存储”被误认为数据平台，“训练成功”被误认为可上线 | 建立 Dataset/Cache/Checkpoint/ModelArtifact/ModelRelease 分层 |
| 8 | “轻量、高性能”缺少统一测量口径 | 只能证明功能存在，不能证明平台高效 | 增加控制面预算、投影延迟、扩展启停、调度和 AI 业务基准 |

### 0.2 一句话目标架构

**HNB Cloud 内核只负责身份、策略、目录、发布、执行、事件与投影等稳定公共契约；容器、虚拟机、训练、推理、存储、网络、加速器、边缘和成本治理均通过可独立生命周期的能力包与 Provider 按需接入；管理动作受控，声明式状态持续协调，高吞吐数据面不经过中心内核。**

### 0.3 本版必须通过的架构决议

| ADR | 决议主题 | 建议结论 | 对 V4.0 的影响 |
|---|---|---|---|
| ADR-V5-001 | Operation 的边界 | 撤销“所有写操作均进入 Operation”的绝对表述，改为“所有受治理的平台管理动作进入 Operation” | 修订 KERNEL-002 及相关 Traceability |
| ADR-V5-002 | 扩展运行模型 | 后端扩展以独立进程/控制器为主，禁止将不可移植的进程内动态库热加载作为核心机制 | 新增 `extension-runtime` 规格 |
| ADR-V5-003 | 虚拟机定位 | KubeVirt 等作为 KubernetesTarget 上的 VirtualizationProvider，不新增第四种 RuntimeTarget | 解除 V4.0 对 KubeVirt 路径的永久冻结 |
| ADR-V5-004 | AI 超融合范围 | 分为管理级、资源池级、基础设施级三档，产品宣传与验收必须标明档位 | 防止仅以“容器＋GPU”宣称完整 HCI |
| ADR-V5-005 | 训练与推理对象 | AIJob 与 ModelService 分离，模型登记、发布、部署和下线分离 | 修订 JOB，新增 SERV/MODEL 规格 |
| ADR-V5-006 | 异构资源语义 | 废除通用 `VGPU` 百分比承诺，采用结构化请求和 Provider 能力差异 | 修订 ACCEL-001~004 与配额模型 |

---

## 1. 评审结论：保留、调整、补齐与纠偏

### 1.1 必须保留的既有设计

| 既有设计 | 保留理由 | 后续要求 |
|---|---|---|
| 微内核与 Provider 化 | 与按需组装、开放生态目标一致 | 用内核负清单和独立扩展进程落实，而非只保留概念 |
| 四平面解耦 | 应用市场、制品、运行治理和 AI 增强职责清晰 | Edge Pack 继续不是第五平面；虚拟机也不新增平面 |
| OCI 优先、内容寻址、发布不可变 | 支持离线、审计、回滚和供应链安全 | CapabilityPack 与 AI 模型制品复用同一原则 |
| CapabilitySnapshot | 是开放异构和避免静默降级的关键 | 增加调度、设备、缓存、推理、虚拟化能力协商 |
| Operation 与 Read Model 分工 | 能避免长时作业污染管理状态机 | 进一步排除持续 Reconcile 和高频数据面 |
| AI 可选增强 | 保证基础平台轻量 | AI 包关闭后，通用容器/虚拟机路径仍须可用 |
| T0–T3 分级与证据制度 | 防止 lab 结果被误用于生产承诺 | 增加性能证据、兼容证据和升级回滚证据 |
| V1 生产门禁优先 | 符合当前真实进度 | 智算不得挤占生产硬化资源 |

### 1.2 必须调整的架构条款

#### A. KERNEL-002：从“唯一写入口”改为“受治理的管理执行链”

V4.0 将 `CompositionRelease → ExecutionPlan → Operation` 作为所有写操作的唯一执行链。该约束适合平台安装、升级、配置变更、扩缩容触发等管理动作，但不适合：

- Kubernetes 控制器持续 Reconcile；
- 训练 Provider 对框架原生资源的持续同步；
- HPA/VPA、弹性伸缩与故障恢复；
- kube-scheduler 或其他调度器的绑定决策；
- 推理请求、训练样本、checkpoint 数据流和遥测数据流。

**修订原则**：

1. 用户或自动化系统发起的受治理管理动作，经持久化 Operation 执行；
2. 声明式对象由明确 Owner 的控制器持续协调，Reconcile 不逐次创建 Operation；
3. 作业提交可由 Operation 完成鉴权、校验、固化和首次下发，之后由作业控制器负责；
4. 第三方控制器可拥有其原生资源，但必须在平台注册所有权、权限、冲突策略和状态投影；
5. 数据面流量不得穿透中心微内核。

#### B. RuntimeTarget：保持三类，但解除对虚拟化的错误冻结

建议继续保留：

- `KubernetesTarget`
- `ContainerEngineTarget`
- `EdgeRuntimeTarget`

KubeVirt 不是与 Kubernetes 平行的运行时目标，而是 KubernetesTarget 上可选的 VirtualizationProvider。这样既无需推翻既有分类，也可支持容器与虚拟机共存。若未来引入独立裸金属供给，则通过 BareMetalProvider/NodeProvisioner 接入，不应为了产品名称再创造一套平行事实源。

#### C. SchedulingIntent：从“可配置枚举”升级为“能力需求与责任链”

`gang/queue/preemption/topology/elasticity` 不是每个 SchedulingProvider 都能等价实现的同质字段。V5.0 将其拆为：

- `AdmissionRequirements`：队列、配额、公平共享、准入、租借；
- `GroupRequirements`：minMember、成组启动、整组失败与重启；
- `PlacementRequirements`：节点、NUMA、GPU/NIC、网络域、故障域；
- `DisruptionPolicy`：优先级、可抢占性、驱逐与恢复；
- `ElasticityRequirements`：副本伸缩、作业弹性、scale-to-zero。

平台必须为一个工作负载计算唯一的准入责任链和放置责任链，不能允许多个队列控制器重复 Adopt 同一工作负载。

### 1.3 必须补齐的产品能力

1. **扩展工程**：包签名、SBOM、权限声明、资源预算、API 版本、依赖求解、数据迁移、健康检查、回滚、离线和一致性认证。
2. **统一通算**：通用容器、批任务、虚拟机、可选裸金属共享租户、配额、策略、网络、存储、镜像、审计与成本。
3. **AI 开发入口**：按需接入 Notebook/Workbench、训练流水线与实验追踪，不要求内核自研。
4. **独立推理服务**：模型版本、运行时、部署、灰度、弹性、网关、SLO 和成本。
5. **数据运行面**：Dataset 版本、缓存 Runtime、血缘、访问控制、保留与销毁。
6. **加速器运行治理**：设备健康、隔离等级、硬件分区、软件共享、DRA、租约与诊断。
7. **量化性能体系**：控制面开销、调度吞吐、训练 goodput、通信效率和推理 Token 经济性。

### 1.4 只需修正的技术表述

| V4.0 表述 | 问题 | V5.0 修正 |
|---|---|---|
| “TCP 与 RDMA 的吞吐差距是 5–10 倍” | 缺少通用适用条件，结果依赖消息大小、拓扑、协议栈、NCCL 与硬件 | 删除固定倍数；以同环境 NCCL 与业务训练基线验收 |
| “文件类需独立接入模式，不能只靠 CSI” | 文件存储同样可由 CSI 动态供给 | 文件卷可走 CSI；目录配额、对象凭证、阵列数据服务等另需接口 |
| “training 未引用数据集必须拒绝” | 合成数据、算法测试、纯代码训练不一定需要 Dataset | Dataset 默认可选，是否必交由策略和模板决定 |
| “启用 GDS 后数据从存储直接进入显存” | GDS 需要完整软硬件与应用路径支持，且可能逐路径回退 | 以实际 I/O 路径验证为准，展示 enabled/fallback/unsupported 及证据 |
| “预算耗尽不得直接拒绝所有新负载” | 排除了合理的硬预算与合规要求 | 支持告警、排队、拒绝、限流、转可抢占资源等显式策略 |
| “单卡故障后作业重调度到健康卡” | 分布式作业通常需要整组恢复，不能迁移单个训练进程 | 按框架 FailurePolicy 和 checkpoint 执行整组或框架支持的局部恢复 |
| “停用调度能力不影响已运行负载” | 若直接卸载控制器，状态投影和故障恢复可能受影响 | 区分停止接纳、禁用平台 Pack、卸载目标组件三种动作 |

---

## 2. 业界对标：借鉴机制，不复制产品边界

### 2.1 产品级参照

| 参照产品/组合 | 可借鉴机制 | HNB Cloud 的落地方式 | 不应照搬的部分 |
|---|---|---|---|
| KubeSphere 4.x LuBan | 微内核＋扩展、UI/API 扩展、扩展独立迭代与按需安装 | 建立 CapabilityPack 全生命周期和第三方开发规范 | 不把“能装扩展”等同于依赖、权限、迁移和性能治理已经完成 |
| Red Hat OpenShift＋OpenShift AI＋OpenShift Virtualization | 容器、虚拟机与 AI 工作负载共享平台治理；AI 开发、训练、服务闭环 | 统一身份/项目/策略/资源目录，VirtualizationProvider 与 AI Pack 解耦 | 不复制其重型默认组件集合，不以商业产品功能数量为目标 |
| SUSE Rancher＋Harvester/SUSE Virtualization | Kubernetes、KubeVirt 与软件定义存储组成基础设施级 HCI 的路径 | 仅在安装计算、存储、网络与虚拟化 Pack 并通过联合验收后声明 HCI | 无外置/分布式存储与虚拟化实证时，不宣称完整超融合 |
| NVIDIA Run:ai | 开发、训练、推理共享 GPU 治理、配额、队列和利用率视图 | 建立通智统一资源目录、队列和加速器运营视图 | 不绑定单一芯片或调度产品，不把商业闭源语义设为内核接口 |
| Kubeflow Trainer＋Kubeflow 生态＋KServe | 训练、模型管理与模型服务可组合，框架 Runtime 可扩展 | 首选 Trainer V2/TrainJob 适配，保留 JobSet/MPI/KubeRay 等 Provider | 不把所有 Kubeflow 组件设为默认依赖 |

### 2.2 关键技术组合参照

| 领域 | 首选开放接口 | 可选实现 | 架构要求 |
|---|---|---|---|
| 训练 | AIJob/WorkloadIntent | Kubeflow Trainer V2、JobSet、MPI、KubeRay、自定义 Provider | 平台对象不泄漏单一框架 CR；原生对象仍是 Provider 内部事实源 |
| 准入与调度 | SchedulingIntent＋Capability | Kueue、Volcano、其他合规 Provider | 区分准入、成组、放置和抢占；单工作负载唯一责任链 |
| 模型服务 | ModelService/ServingProvider | KServe＋vLLM/Triton/SGLang 等 | 运行时、网关和弹性可替换；平台不直接实现推理引擎 |
| 推理入口 | Gateway API Inference Extension | 兼容 Gateway 实现 | 模型感知路由是可选能力，不绑定某个 Gateway 产品 |
| 加速器 | AcceleratorProvider＋DRA/设备插件适配 | NVIDIA、HAMi、国产芯片 Provider | 明确隔离等级与能力差异，不以资源名映射冒充统一 |
| 数据缓存 | DataRuntime/CacheProvider | Fluid、Alluxio、JuiceFS 或本地缓存实现 | 缓存不是 Dataset 本身，支持命中、容量、一致性和淘汰观测 |
| 血缘 | 内部 LineageRecord＋开放交换 | OpenLineage 适配 | 内部资产事实源与外部血缘交换解耦 |
| 可观测 | OpenTelemetry/Prometheus 兼容接口 | 用户既有或可替换后端 | 指标、日志、追踪、事件关联；高基数遥测不写入内核事务库 |
| 成本 | CostProvider | OpenCost、云账单或企业财务系统适配 | OpenCost 是成本分配来源之一，不等于预算和财务事实源 |
| 镜像分发 | DistributionProvider | Dragonfly、Registry 预热等 | 镜像分发与训练数据缓存分开建模 |

### 2.3 官方参考资料

- [KubeSphere LuBan Architecture](https://www.kubesphere.io/docs/v4.1/01-intro/02-architecture/)
- [KubeSphere Extension Development Guide](https://dev-guide.kubesphere.io/extension-dev-guide/en/)
- [Red Hat OpenShift AI Overview](https://www.redhat.com/en/resources/openshift-ai-overview)
- [OpenShift AI：项目、Workbench、Pipeline 与模型服务](https://docs.redhat.com/en/documentation/red_hat_openshift_ai_self-managed/3.5/html/getting_started_with_red_hat_openshift_ai_self-managed/overview-for-getting-started_get-started)
- [Harvester 文档](https://docs.harvesterhci.io/)
- [Kubeflow Trainer](https://www.kubeflow.org/docs/components/trainer/)
- [KServe](https://kserve.github.io/website/)
- [Kueue](https://kueue.sigs.k8s.io/docs/overview/)
- [Volcano](https://volcano.sh/en/docs/)
- [Kubernetes Dynamic Resource Allocation](https://kubernetes.io/docs/concepts/scheduling-eviction/dynamic-resource-allocation/)
- [KubeVirt](https://kubevirt.io/user-guide/)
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
│ 虚拟化｜加速器｜调度｜AI 训练｜数据缓存｜模型登记｜推理服务           │
├─────────────────────────────────────────────────────────────────────┤
│ Runtime / Provider / Agent                                          │
│ KubernetesTarget｜ContainerEngineTarget｜EdgeRuntimeTarget          │
│ Training/Serving/Scheduling/Storage/Network/Accelerator Providers   │
├─────────────────────────────────────────────────────────────────────┤
│ 数据面：业务流量｜训练样本与 checkpoint｜RDMA/NCCL｜推理 Token        │
│ 指标/日志/追踪批量管道（不穿透中心微内核）                           │
└─────────────────────────────────────────────────────────────────────┘

四平面仍为：应用市场、统一制品存储、运行治理、AI Extension Plane。
上图是职责分层，不新增第五平面；Edge Pack 与 Virtualization Pack 均为可选能力。
```

### 3.2 微内核最小职责

内核只保留所有部署形态共同需要、变化较慢且必须统一的事实与契约：

| 内核服务 | 必须负责 | 不应负责 |
|---|---|---|
| Identity & Tenancy | 身份、租户、项目、服务账号、授权上下文 | 具体训练框架权限和推理引擎内部用户 |
| Policy & Admission | 管理动作授权、策略包、风险等级和审批策略 | 每个 Pod 的持续 Reconcile |
| Catalog & Resource Directory | RuntimeTarget、Pack、Provider、资产和能力的统一索引 | 保存全部高频指标或全部 Kubernetes 对象 |
| Release & Artifact Reference | 不可变版本、摘要、依赖锁、签名和 SBOM 引用 | 训练框架、模型运行时的业务逻辑 |
| Planner & Operation | 管理动作计划、执行、补偿、重试与审计 | 长时训练状态、调度循环、推理请求 |
| Pack Manager | 注册、解析依赖、安装/启停/升级/卸载编排 | 承载所有扩展业务代码 |
| Event & Projection Contract | 事件信封、幂等、顺序、重放、投影健康 | 同步聚合所有集群状态到核心写事务 |
| Audit & Evidence Index | 管理动作审计、证据元数据和完整性校验 | 保存无上限原始日志与大对象 |

### 3.3 内核负清单

以下能力默认不得进入内核二进制或内核必启依赖：

- GPU/NPU 设备插件、MIG、HAMi-core、厂商驱动；
- Kubeflow、JobSet、Ray、MPI、KServe、vLLM、Triton、SGLang；
- Kueue、Volcano 或其他具体调度器；
- KubeVirt、Harvester 或具体虚拟化实现；
- Multus、SR-IOV、RDMA 和具体 CNI；
- 具体 CSI、阵列 REST、对象存储和缓存系统；
- OpenCost、OpenLineage、Notebook、实验追踪；
- 边缘自治组件、AI Copilot 与具体模型；
- 仅某类客户需要的审批、报表和行业合规逻辑。

若某项能力必须进入内核，提案必须证明：所有最小部署都需要它、无法通过稳定 SPI 隔离、关闭后内核仍具备一致语义，并同时给出资源预算和退出方案。

### 3.4 CapabilityPack、PackRelease 与 PackInstallation

三个概念必须分离：

| 对象 | 含义 | 事实特征 |
|---|---|---|
| CapabilityPack | 能力包的逻辑身份与兼容契约 | 稳定名称、Owner、API/SPI 范围 |
| PackRelease | 某一不可变版本制品 | OCI digest、签名、SBOM、依赖、权限、迁移与测试证据 |
| PackInstallation | 某目标上的安装实例与期望状态 | 目标 UID、版本、配置版本、启停意图、实际健康与投影状态 |

**按需加载的实现原则**：

1. 后端业务扩展以独立 Deployment/Service、控制器或 Agent 为主，可独立安装、启停和升级；
2. Provider 可位于管理侧或目标侧，目标侧 Agent 支持断连与重连；
3. UI Extension 可按签名清单动态加载，但必须受版本、权限、CSP 和故障隔离约束；
4. 不把 `.so`/进程内插件热加载作为跨语言、跨版本的公共机制；
5. 启用扩展不得重启整个内核；内核升级不得强制升级全部扩展；
6. 扩展异常不得导致身份、审计、既有应用查询和其他 Pack 失效。

### 3.5 PackRelease 最小清单

```yaml
apiVersion: hnb.io/v1alpha1
kind: PackRelease
metadata:
  name: ai-training
  version: 1.0.0
spec:
  digest: oci://registry.example.com/hnb/ai-training@sha256:...
  kernelCompatibility: ">=5.0 <6.0"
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

该示例表达契约，不要求立即采用相同 CRD 名称。关键是所有 Pack 使用一致的生命周期、权限、资源和证据模型。

### 3.6 生命周期与故障语义

管理动作统一为：

```text
Discover → Verify → Resolve → Install → Enable
                                  ↘ Degrade / Upgrade / Disable → Uninstall
```

- **Install**：制品和控制器就位，不等于向租户开放；
- **Enable**：完成目标能力协商并开放业务入口；
- **Disable**：先停止新请求和新准入，再按 drainPolicy 处理控制面；不默认驱逐运行中负载；
- **Uninstall**：必须检查残留 CR、finalizer、Webhooks、CRD、数据与第三方 Owner，不能简单删除 Deployment；
- **Degrade**：Provider 断连或投影落后时明确展示，不将缓存状态伪装成实时状态；
- **Upgrade/Disable/Uninstall**：均须有预检、影响分析、回滚或不可回滚说明和证据。

---

## 4. 执行、事实源与 Read Model

### 4.1 四类路径分开治理

| 路径 | 典型动作 | 是否使用 Operation | 状态事实源 |
|---|---|---:|---|
| 平台管理动作 | 安装 Pack、升级、修改队列、批准模型发布、回收租约 | 是 | Operation＋对应领域对象 |
| 声明式提交 | 创建 AIJob、ModelService、Application 期望状态 | 提交流程可使用一个短 Operation | 领域对象＋Owner 控制器 |
| 持续协调 | Reconcile、HPA、故障恢复、调度绑定、checkpoint 周期任务 | 否 | 原生对象/Provider＋Read Model |
| 高频数据面 | NCCL、RDMA、推理请求、训练 IO、指标日志批量采集 | 否 | 数据面系统与遥测后端 |

### 4.2 唯一 Owner 与无旁路的正确含义

“无旁路”不应解释为所有请求都经过同一个中心服务，而应解释为：

1. 同一对象或字段只有一个声明式 Owner；
2. 所有 Owner 均注册其权限、API 版本、冲突处理和状态投影；
3. 管理动作不可绕过身份、策略、审计和不可变发布；
4. 外部 GitOps/CAPI/Flux 等可作为 Provider 的声明式实现，但不能与 HNB 同时写同一字段；
5. 紧急运维通道必须显式 Break-Glass、限时授权并事后对账。

### 4.3 AIJob 提交流程

```text
用户/模板提交 AIJob
  → 身份、配额、Dataset 策略、Provider 与 SchedulingIntent 预检
  → 固化 AIJob generation 与不可变引用
  → 短 Operation 完成首次下发
  → TrainingProvider 创建/协调 TrainJob、JobSet、MPIJob 或 Ray 资源
  → SchedulingProvider 执行准入与放置
  → Provider 事件进入异步 Read Model
  → 作业运行、恢复、弹性和指标不再产生 Operation
```

取消、暂停等用户管理动作可创建新的短 Operation；控制器自动重试和恢复不创建 Operation。

### 4.4 Read Model 必须满足的工程约束

- 事件包含目标 UID、对象 UID、generation、事件 ID、Provider 版本和采集时间；
- 消费者幂等，支持至少一次投递、去重、乱序处理和重放；
- 投影采用异步批量写入、背压和限流，不能反向阻塞目标 API Server；
- 投影记录 `lastObservedGeneration`、`observedAt`、`source` 与 `lag`；
- 读接口可返回 stale/unknown，而不是在断连时继续展示“健康”；
- 高频训练 step、日志和 Token 指标进入时序/日志系统，Read Model 只保存索引与摘要；
- Portal 不直接穿透查询所有业务集群，但可提供受控的实时诊断通道，并明确数据来源。

### 4.5 性能隔离

- 内核管理 API 与事件投影使用独立资源配额和队列；
- 大规模事件突发不得挤占登录、鉴权、审计和 Operation 提交；
- Provider 与 Agent 支持本地缓冲、批量上报和指数退避；
- 训练、推理、存储与 RDMA 流量直接走目标数据面；
- AI Copilot 只能生成建议或计划，不获得独立执行旁路。

---

## 5. 通算、智算与 AI 超融合

### 5.1 统一的不是一种工作负载 CR，而是治理与资源语言

容器应用、虚拟机、AIJob 和 ModelService 的生命周期不同，不应强行合并成一个巨型 Workload CRD。平台应统一以下公共语义：

- Tenant / Project / Workspace / Environment；
- Identity / Role / Policy / Approval / Audit；
- ResourcePool / ResourceClass / Quota / Reservation / Lease；
- Image / Artifact / Dataset / ModelArtifact 的不可变引用；
- NetworkProfile / StorageProfile / SecurityProfile；
- SchedulingIntent / PlacementRequirements / DisruptionPolicy；
- Observability / CostAllocation / Evidence / Lifecycle。

各领域对象可独立演进，但引用同一套公共对象和标识。

### 5.2 工作负载与运行目标映射

| 工作负载 | 领域对象 | RuntimeTarget | 可选 Provider | 与 AI 的统一关系 |
|---|---|---|---|---|
| 长运行容器应用 | Application/CompositionRelease | KubernetesTarget、ContainerEngineTarget、EdgeRuntimeTarget | 现有交付 Provider | 共享租户、配额、网络、存储、制品和成本 |
| 通用批处理/HPC | BatchJob 或 AIJob(kind=batch) | KubernetesTarget | Job/JobSet/MPI 等 | 共享队列、调度和资源池 |
| AI 训练/微调/评测 | AIJob | KubernetesTarget | Trainer V2、JobSet、MPI、KubeRay | 增加 Dataset、checkpoint、ModelArtifact 与加速器语义 |
| 在线/离线推理 | ModelService | KubernetesTarget | KServe 与其他 ServingProvider | 共享模型发布、网关、弹性、SLO 和成本 |
| 虚拟机 | VirtualMachineService/VMRelease | KubernetesTarget | KubeVirt 等 VirtualizationProvider | 共享治理、网络、存储和资源池，可挂载加速器 |
| 裸金属节点供给 | NodePool/NodeClaim | 现有 RuntimeTarget 的供给层 | 可选 BareMetalProvider | 为通算或智算提供节点，不单独建立业务门户 |

### 5.3 虚拟化接入约束

1. VirtualizationPack 默认关闭，未安装时不影响容器与 AI 路径；
2. 虚拟机镜像复用制品摘要、签名和漏洞治理，但镜像格式转换由 Provider 负责；
3. VM 的 CPU/内存/存储/网络进入统一配额；GPU 直通、vGPU 等由 AcceleratorProvider 能力协商；
4. VM 热迁移、快照、HA 等仅在实际实现和演练通过后开放；
5. VM 快照不等于应用一致性备份，也不等于 AI checkpoint；
6. KubeVirt 的版本、Kubernetes 版本、CNI/CSI、CPU 模型和设备插件必须形成认证矩阵；
7. 管理集群 Minimal 模式可承载 VM 试验负载，但生产 HA 仍按部署档位验收。

### 5.4 AI 超融合三级定义

| 档位 | 必备能力 | 可使用的宣传口径 | 不得声称 |
|---|---|---|---|
| HCI-L1 管理级融合 | 统一身份、租户、资源目录、配额、策略、可观测和成本；容器＋AI | 通智统一管理平台 | 完整基础设施超融合 |
| HCI-L2 资源池级融合 | L1＋CPU/GPU/NPU/内存/存储容量统一池化、队列、拓扑、弹性与回收 | 通智一体资源池平台 | 默认具备 VM、存储 HA 或全栈 HCI |
| HCI-L3 基础设施级融合 | L2＋计算/存储/网络/虚拟化协同供给，定义故障域、扩容、升级、备份和联合 SLO | AI 超融合基础设施平台 | 未实测的性能、隔离和容错承诺 |

建议产品路线：**先稳定达到 HCI-L2，再按客户场景选择 HCI-L3**。HCI-L3 不应成为 AIJob 和 ModelService 的硬前置，否则会拖慢智算闭环。

### 5.5 统一资源池与资源类别

建议引入以下逻辑对象：

- `ResourcePool`：一组具有共同故障域、网络、存储和调度策略的资源；
- `ComputeClass`：如 general-cpu、high-memory、gpu-training、gpu-inference、vm-general；
- `AcceleratorClass`：设备型号、驱动/runtime 代际、互联与隔离能力；
- `StorageProfile`：性能、协议、持久性、快照、配额和数据服务；
- `NetworkProfile`：管理/存储/计算互联/业务出口、带宽和隔离；
- `Reservation/Lease`：预留、期限、续期、抢占与回收。

资源池是治理视图，不替代 Kubernetes Node、Device、PVC 等底层事实。容量必须标明物理、可分配、已分配、实际使用和超售口径。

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

任何阶段都可独立进入：已有模型的用户可跳过训练，已有数据的用户可跳过平台数据登记；跨阶段引用必须保留不可变版本和审计。

### 6.2 AIJob 与 WorkloadIntent

建议将 V4.0 的通用 `Job` 更名为 `AIJob`，避免与 Kubernetes `batch/v1 Job` 混淆。AIJob 表达用户意图，不复制所有框架字段：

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
      memory: 60Gi
      isolation: hardware-preferred
  schedulingIntentRef: distributed-training-v1
  checkpoint:
    policyRef: checkpoint-standard
  timeout: 168h
  priorityClass: research-normal
```

框架特有参数通过经过版本化的 `runtimeConfig` 或 Runtime 模板传递，平台只验证大小、结构和敏感信息，不假装理解所有框架语义。

### 6.3 TrainingProvider 契约

TrainingProvider 至少声明：

- 支持的 task、API 版本、Runtime 与框架版本；
- 单机/多机、角色模板、弹性与暂停能力；
- 状态映射和终态判定；
- 失败分类、整组/局部恢复、最大重试与退避；
- checkpoint 是应用自管、框架协助还是 Provider 协助；
- 日志、训练指标、Profiler 和事件来源；
- 目标 CRD 版本、OwnerReference、finalizer 与垃圾回收；
- 能力不支持时的明确原因码。

优先实现 Trainer V2/TrainJob 适配，以降低框架适配面；对 Trainer 未覆盖或客户已有体系，再启用 JobSet、MPI、KubeRay 等 Provider。AIJob 是平台统一入口，不要求抹平原生 API 的高级能力。

### 6.4 Dataset 与数据访问

Dataset 至少包含：

- 逻辑名称、不可变版本、来源 URI、格式、大小、对象数和校验和；
- Owner、租户/项目、访问控制、数据分级和保留策略；
- 存储后端、区域/故障域、加密和凭证引用；
- Schema/样本统计等可选元数据；
- 数据质量、敏感级别与合规标签；
- 缓存与血缘引用。

约束：

1. 作业引用 Dataset 时固定版本和校验和；
2. Dataset 可引用块、文件或对象存储，不等于一个 PVC；
3. 无数据集作业默认允许；行业模板可设置 `datasetRequired=true`；
4. 外部受管数据集可只登记元数据，不强制复制数据；
5. 删除 Dataset 版本前检查运行中作业、模型血缘和保留策略；
6. 数据凭证使用 SecretReference/工作负载身份，不进入 AIJob 明文和血缘事件。

### 6.5 CacheRuntime 与分发

将 V4.0 的“数据集预热至节点本地”扩展为独立 CacheProvider：

| 模式 | 适用场景 | 必须暴露的状态 |
|---|---|---|
| 节点本地缓存 | 小数据集、高重复读取、可承受多副本 | 节点、容量、版本、命中率、淘汰、完整性 |
| 分布式数据缓存 | 多节点共享、大规模训练、弹性缓存 | Runtime 健康、缓存比例、吞吐、后端压力、数据一致性 |
| 并行文件系统/加速层 | 高吞吐共享训练数据 | 挂载路径、配额、I/O 吞吐与元数据时延 |
| 镜像 P2P/预热 | 大量节点同时拉起训练或推理镜像 | 镜像 digest、节点覆盖、分发时长、回源流量 |

预热管理动作可走 Operation；缓存 Runtime 的逐块加载、淘汰和指标上报不进入 Operation。缓存未命中必须可回退源站，且不能改变 Dataset 版本语义。

### 6.6 Checkpoint 与容错

CheckpointRecord 至少包含：

- AIJob UID、运行代次、训练 step/epoch、框架与模型版本；
- 对象 URI、大小、分片清单、校验和、完成时间与保留策略；
- 优化器、学习率调度器、数据游标、随机状态等是否包含；
- 原子发布状态：writing → validating → complete → expired/deleted；
- 恢复兼容性、最近验证结果和恢复演练证据。

恢复原则：

1. 存储快照只保护卷状态，不自动等价于训练一致性 checkpoint；
2. 只有 `complete` 且校验通过的 checkpoint 可用于自动恢复；
3. 单卡/单 Pod 故障后，按框架 FailurePolicy 选择整组重启或框架支持的局部恢复；
4. 平台不得把分布式训练描述为“把单个进程迁到另一张卡”；
5. 区分不可重试错误（代码、数据、权限）和可重试错误（节点、网络、设备）；
6. 恢复后验证 global step、数据位置、模型指标和重复样本风险；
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
- CPU、内存、加速器、网络和模型缓存需求；
- 副本、最小可用、弹性与 scale-to-zero 策略；
- 滚动/金丝雀/蓝绿、流量权重和回滚；
- 认证、限流、配额、审计与内容安全策略引用；
- TTFT、TPOT、端到端时延、吞吐和错误率 SLO。

ServingProvider 负责把上述意图翻译为 KServe 或等价原生资源。推理引擎的原生参数通过版本化 RuntimeProfile 暴露，不能塞入内核。

### 6.9 推理网关与弹性

- Gateway API 继续作为规范；模型感知路由通过 Gateway API Inference Extension 或 Provider 等价能力接入；
- 支持按模型、LoRA/适配器、租户、优先级、SLO 和成本进行路由，具体能力须协商；
- 在线推理可依据 QPS、排队时延、TTFT/TPOT、KV Cache 压力和 GPU 利用率组合扩缩；
- HPA 不得只按 CPU 判断大模型服务容量；
- 多机推理必须同时验证模型加载、网络拓扑、故障恢复和滚动升级；
- 对长请求，缩容和滚动升级需要连接 drain，不能只以 Pod Terminated 判断完成。

### 6.10 AI 可观测与经济性

作业视角至少覆盖：排队时长、启动时长、step 时间、samples/s、tokens/s、loss、通信/数据/计算占比、GPU 利用率、显存、checkpoint 耗时、故障与恢复、有效训练 goodput。

推理视角至少覆盖：请求量、并发、输入/输出 Token、TTFT、TPOT、端到端 P50/P95/P99、队列时延、吞吐、错误率、KV Cache 命中/占用、模型加载时间、副本数和单位百万 Token 成本。

资源视角继续保留 ACCEL-005 三口径，并增加：碎片化、可调度但未可放置容量、隔离模式、通信域和成本归属。

---

## 7. 调度、加速器、Fabric 与存储修订

### 7.1 调度责任链

```text
AIJob / ModelService / Application / VM
  → SchedulingIntent 解析与能力协商
  → Admission Owner（0..1：队列、配额、公平共享、成组准入）
  → Placement Owner（每类 Pod 明确 schedulerName 与拓扑插件）
  → Device/Network/Storage Provider 完成资源绑定
  → Read Model 记录原因码、耗时与实际结果
```

Kueue 类实现主要承担 Workload 准入、队列、配额和公平共享，Pod 放置仍由 kube-scheduler 等完成；Volcano 类实现可提供更完整的成组、队列、抢占和拓扑调度栈。两者可以对应不同 Pack，但不能在平台接口中假装所有字段完全等价。

### 7.2 冲突防护

- 每个工作负载记录 `admissionOwner`、`placementOwner` 和解析后的责任链版本；
- Webhook/Controller 仅处理带有本 Provider 标识的对象；
- 同一 Pod 只能由一个调度器绑定；
- 同一 workload 不得被 Kueue、Volcano 等多个准入门重复 Adopt；
- DRA 与传统 extended-resource 分配路径不得对同一设备同时生效；
- 调度能力停用时先停止新准入，不得直接删除 CRD/Webhook 导致既有对象失效；
- 抢占失败或设备不支持抢占时，回退为排队/显式释放，并展示真实原因。

### 7.3 AcceleratorRequest 结构化资源模型

建议逻辑模型：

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
2. `compute` 允许 percent 或厂商单位，但必须由 Provider 声明是否可比较、可超售和可强制执行；
3. `count` 表示逻辑设备数量，是否对应整卡由 sharing mode 决定；
4. `class` 是能力标签，不把型号字符串硬编码进调度逻辑；
5. MIG、动态硬件分区、HAMi-core、时间片、MPS 等必须标注不同隔离等级；
6. 公共配额可按 AcceleratorClass＋物理卡当量＋显存等维度计量，但不得用一个 VGPU 数字跨厂商求和；
7. 现有 `GPU/VGPU/VRAM` 字段保留为兼容视图，通过迁移层转换，不再作为新 Provider 的唯一契约。

### 7.4 设备 Owner 与健康

- 每张物理设备记录唯一 AllocationOwner 和 ReconfigurationOwner；
- MIG 重配置、驱动升级、设备重置等硬件变更需 drain 相关分配并串行执行；
- 设备发现、容量广告、分配、健康诊断和指标采集可由不同组件协作，但 Owner 必须清晰；
- 故障状态至少区分 suspected、quarantined、draining、offline、recovered；
- 设备下线不应以节点整体 cordon 作为唯一手段；
- 指标缺失时显示 unknown，不得按 0 利用率自动回收；
- 闲置回收须结合租约、作业状态、checkpoint 和业务宽限期。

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

1. 管理、存储和计算互联可按场景隔离，但不能要求所有客户强制三物理网络；
2. 网络声明应包含 NetworkProfile、带宽/时延要求、MTU、RDMA 和隔离策略；
3. “能力已上报”“Pod 已附加接口”“NCCL 实际使用 RDMA”是三个不同证据；
4. 拓扑不满足时排队或拒绝，不静默降级；
5. 同环境比较 TCP/RDMA、同域/跨域和不同消息大小，记录硬件、驱动、固件、NCCL、容器与网络参数；
6. 不保留固定“5–10 倍”性能承诺。

### 7.6 GPUDirect 能力声明

GPUDirect RDMA 与 GPUDirect Storage 分开建模。每个目标/路径状态为：

- `unsupported`：软硬件或版本不支持；
- `configured`：组件和配置完成，但尚未证明业务路径生效；
- `verified`：指定 NIC/存储/文件系统/驱动/CUDA/NCCL/应用组合验证通过；
- `fallback`：特定挂载、文件或 I/O 路径回退常规路径；
- `unknown`：证据过期或目标断连。

GDS 验证必须覆盖实际挂载路径和 I/O 模式。作业诊断显示实际路径，不能只根据“节点安装了 GDS 组件”推断数据一定直达显存。

### 7.7 存储与数据服务边界

| 层次 | 接口 | 平台责任 |
|---|---|---|
| 卷生命周期 | CSI | StorageClass、PVC、扩容、快照等标准能力协商 |
| 文件/块协议 | CSI 或受管挂载 | 不硬编码阵列型号，验证挂载、权限、性能和故障 |
| 对象数据 | S3/Swift/应用 SDK | Bucket/前缀、凭证、版本和访问策略，不强行映射为 PVC |
| 目录/文件系统配额 | 阵列 API、NFS quota、文件系统接口 | 区分强制配额与仅记账，记录实际生效证据 |
| QoS/复制/双活/EC | Provider 私有但版本化能力 | 只在真实后端支持并通过验收后开放 |
| Dataset/Cache/Checkpoint | AI 数据领域对象 | 与底层卷解耦，保留版本、血缘、完整性与恢复语义 |

文件存储可以通过 CSI 接入；V4.0 应修正的是“CSI 不等于目录配额和全部数据服务”，而不是“文件不能只靠 CSI”。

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

所有遥测都带租户、项目、目标、工作负载、Provider 和版本关联键，同时控制标签基数。日志与指标大对象不得写入内核事务库。

### 8.2 扩展安全与最小权限

- Pack 安装前校验签名、SBOM、许可证、漏洞基线和来源；
- 权限分为管理侧和目标侧，安装时展示新增 API、RBAC、Webhook 和主机权限；
- 高风险权限（宿主机、设备、特权容器、ClusterAdmin、密钥读取）需显式审批；
- UI Extension 与后端扩展使用同一 Pack 身份和授权上下文；
- 第三方扩展不得注册隐式高权限 ClusterRole 或绕过策略的 Webhook；
- 扩展升级必须声明 CRD 迁移、数据迁移、回滚与备份要求；
- 断网环境使用签名离线包，依赖闭包和摘要一致。

### 8.3 FinOps 责任边界

CostProvider 提供分配和成本数据，平台提供预算、策略和审计，财务系统提供价格/账单的权威来源时应对账。每条成本数据注明来源、时间窗、价格版本、覆盖率、估算方式和置信度。

预算耗尽的允许策略：

- `alert`：仅告警；
- `queue`：新工作负载排队；
- `deny`：拒绝新工作负载；
- `throttle`：限制新增并发或速率；
- `preemptible-only`：仅允许可抢占资源；
- `approval`：转人工追加预算；
- `resize`：仅对明确授权的非生产对象降配。

默认保护生产，未经明确授权不得修改生产负载规格，不得因预算策略破坏已有 SLO。

### 8.4 开放生态的四个等级

| 等级 | 含义 | 验收要求 |
|---|---|---|
| Compatible | 可通过标准 API 使用 | 基础功能与错误语义验证 |
| Integrated | 有 Provider、UI、审计和状态投影 | 生命周期与租户隔离通过 |
| Certified | 指定版本组合完成一致性认证 | 功能、性能、安全、升级、离线和回滚证据齐全 |
| Production-authorized | 在具体生产环境通过门禁 | 环境证据有效，不能以其他环境的 Certified 替代 |

“支持某产品”必须写明等级、版本和目标环境，避免 catalog 条目被误读为生产认证。

---

## 9. OpenSpec 修订建议（保留稳定 ID）

> 本节是 delta 规格基线。实施时应拆入对应 change，并补充完整 GIVEN/WHEN/THEN、错误码、API 版本和证据链接。已存在 ID 不换号；语义变化通过 Requirement 修订和 ADR 记录，避免静默改写历史。

### 9.1 内核与扩展运行时

| ID | 修订后 SHALL 语义 | 类型 |
|---|---|---|
| KERNEL-002 | 所有受治理的平台管理动作 SHALL 经持久化 Operation；声明式 Reconcile、调度决策、自动弹性、故障恢复与数据面流量 SHALL NOT 进入 Operation | 修订 |
| KERNEL-009 | 内核 SHALL 仅包含最小公共服务；新增内核依赖 SHALL 提交负清单例外说明、资源预算和退出方案 | 新增 |
| PACK-001 | 平台 SHALL 分离 CapabilityPack、不可变 PackRelease 与目标侧 PackInstallation | 新增 |
| PACK-002 | PackRelease SHALL 声明 API/SPI 版本、内核兼容范围、依赖、权限、资源预算、迁移、健康、回滚、签名、SBOM 和离线制品 | 新增 |
| PACK-003 | 后端扩展 SHALL 以独立进程/控制器/Agent 运行；启用或停用扩展 SHALL NOT 要求整体重启内核 | 新增 |
| PACK-004 | 平台 SHALL 在安装和升级前执行依赖求解、兼容性与权限风险预检，失败时不得产生半启用状态 | 新增 |
| PACK-005 | Disable SHALL 区分停止接纳、停止控制器与卸载；默认 SHALL NOT 驱逐既有业务或删除业务数据 | 新增 |
| PACK-006 | 扩展故障 SHALL 被隔离并反映在健康与投影状态，不得导致身份、审计及其他无关 Pack 失效 | 新增 |
| PROV-OWN-001 | 每个声明式对象和共享字段 SHALL 有唯一 Owner；Provider SHALL 注册所有权、冲突处理、权限和投影契约 | 新增 |
| READ-001 | Read Model SHALL 支持幂等、背压、重放、来源与延迟标识；目标断连时 SHALL 返回 stale/unknown 而非伪造实时健康 | 新增 |

### 9.2 通算与超融合

| ID | 修订后 SHALL 语义 | 类型 |
|---|---|---|
| COMPUTE-001 | 容器、批任务、AIJob、ModelService 与虚拟机 SHALL 复用统一租户、身份、策略、配额、资源目录、网络/存储 Profile、审计与成本归属 | 新增 |
| COMPUTE-002 | 平台 SHALL 保留三类 RuntimeTarget；虚拟化 SHALL 作为 KubernetesTarget 上可选 VirtualizationProvider 接入，不新增第四种 RuntimeTarget | 新增/ADR |
| COMPUTE-003 | VirtualizationPack 未安装或被禁用时，容器与 AI 路径 SHALL 保持可用；VM 特有HA、迁移、快照和设备能力 SHALL 经能力协商开放 | 新增 |
| HCI-001 | 平台 SHALL 按 HCI-L1/L2/L3 标注融合等级；对外能力和验收证据 SHALL 与等级一致 | 新增 |
| HCI-002 | HCI-L3 SHALL 联合验证计算、存储、网络、虚拟化的扩容、故障、升级、备份恢复和性能；仅容器＋GPU SHALL NOT 判定为 L3 | 新增 |

### 9.3 AIJob：修订 JOB-001~005

| ID | 修订后 SHALL 语义 | 关键变化 |
|---|---|---|
| JOB-001 | 平台 SHALL 提供 AIJob，支持 train/finetune/evaluate/batch/custom；Dataset 引用 SHALL 默认可选，由策略或模板决定是否强制 | 避免与 K8s Job 混淆；删除全局数据集强制 |
| JOB-002 | TrainingProvider SHALL 声明支持的 Runtime、分布式拓扑、弹性和恢复能力；Trainer V2 SHALL 作为优先参考适配，其他框架经 Provider 接入 | 不再要求所有 Provider 表面等价 |
| JOB-003 | AIJob 提交/取消等管理动作 SHALL 使用短 Operation；Queued/Running/Recovering/Succeeded/Failed 及自动重试 SHALL 由控制器和 Read Model 负责 | 保留 V4.0 正确边界 |
| JOB-004 | 平台 SHALL 区分可重试与不可重试失败，并按框架 FailurePolicy 执行整组或受支持的局部恢复；只有完整且校验通过的 checkpoint 可用于自动恢复 | 修正单卡“迁移”表述 |
| JOB-005 | 平台 SHALL 提供排队、启动、step、吞吐、loss、通信/IO、checkpoint、恢复与 goodput 观测；高频遥测 SHALL 进入适配后端而非内核事务库 | 增加有效训练产出口径 |

**关键 Scenario：无数据集算法测试**

- GIVEN 一个不使用外部数据、仅使用程序合成样本的 AIJob；
- WHEN 租户策略未设置 `datasetRequired=true`；
- THEN 平台允许提交并记录 `datasetRefs=[]`；
- AND 不得返回 `JOB_DATASET_REQUIRED`。

**关键 Scenario：checkpoint 未完成不得恢复**

- GIVEN 最新 CheckpointRecord 处于 writing 或 validating；
- WHEN 作业发生可重试故障；
- THEN 平台选择最近一个 complete 且校验通过的版本；
- AND 若没有有效版本，则按策略从头重启或失败并说明原因。

### 9.4 数据与模型：修订 AI-007~009，新增发布约束

| ID | 修订后 SHALL 语义 | 关键变化 |
|---|---|---|
| AI-007 | Dataset SHALL 支持不可变版本、校验和、访问控制、数据分级、保留策略和血缘；可引用外部受管数据而不强制复制 | 补齐治理与外部数据 |
| AI-008 | 数据缓存 SHALL 由独立 CacheProvider/DataRuntime 承担；平台 SHALL 暴露版本、容量、命中、淘汰、回源和一致性状态 | 不再限定节点本地预热 |
| AI-009 | 训练产出 SHALL 可登记为 ModelArtifact 候选；登记 SHALL NOT 自动批准、发布或获得流量 | 保留并强化 |
| AI-010 | ModelArtifact、ModelEvaluation、ModelRelease、ModelService SHALL 分离；生产发布 SHALL 经显式策略/审批并保留签名、评估和撤回记录 | 新增 |
| AI-011 | 血缘 SHALL 记录 Dataset、AIJob、镜像/代码、Runtime、ModelArtifact 与 ModelRelease；SHALL 可选通过 OpenLineage 等开放协议交换 | 新增 |

### 9.5 推理：新增 `model-serving`

| ID | SHALL 语义 |
|---|---|
| SERV-001 | 平台 SHALL 提供独立 ModelService，允许从已发布模型直接创建服务，不以存在平台训练作业为前置 |
| SERV-002 | ServingProvider SHALL 声明支持的模型格式、Runtime、单/多机、弹性、升级和流量能力；不支持时明确拒绝 |
| SERV-003 | ModelService SHALL 支持不可变 ModelRelease、运行时版本、资源、最小可用、灰度、回滚和下线策略 |
| SERV-004 | 推理入口 SHALL 复用 Gateway 治理，可选支持模型感知路由；路由、认证、限流和审计 SHALL 有统一策略归属 |
| SERV-005 | 弹性 SHALL 支持请求、并发、队列、TTFT/TPOT、KV Cache 与加速器指标中的适用组合，不得仅依赖 CPU 或 GPU 利用率 |
| SERV-006 | 平台 SHALL 提供 TTFT、TPOT、吞吐、队列、错误、模型加载、Token 与成本观测，并验证长请求 drain 和故障恢复 |

**关键 Scenario：已有外部模型直接服务**

- GIVEN 一个已登记、评估并发布的外部 ModelRelease；
- WHEN 用户创建 ModelService；
- THEN 平台无需创建 AIJob 即可部署；
- AND 服务仍绑定模型摘要、发布记录和运行时版本。

### 9.6 调度：修订 SCHED-001~009

| ID | 修订重点 |
|---|---|
| SCHED-001 | Provider 按 admission/group/placement/preemption/topology/elasticity 分项声明能力，不承诺所有实现等价 |
| SCHED-002 | 保留安装、升级和受治理配置变更走 Operation；调度与持续 Reconcile 不走 Operation |
| SCHED-003 | 队列额度与租户配额使用同一资源语义；异构加速器不得仅以 VGPU 数字跨型号求和 |
| SCHED-004 | SchedulingIntent 解析为不可变结果，并记录准入 Owner、放置 Owner、Provider 版本与能力交集 |
| SCHED-005 | 训练转推理改为 ModelRelease＋ModelService 流程；资源复用与服务发布解耦，不将 checkpoint 直接等同可服务模型 |
| SCHED-006 | 转换护栏增加生产 SLO、长请求 drain、模型加载与回滚验证 |
| SCHED-007 | 增加准入等待、放置等待、设备绑定、碎片化与责任链诊断，避免统一归为 Pending |
| SCHED-008 | 增加准入门重复 Adopt 防护，不只检查 `schedulerName` |
| SCHED-009 | 停用分停止接纳、禁用 Pack、卸载组件三阶段；运行中负载不因平台 Pack 禁用被直接驱逐 |

### 9.7 加速器：修订 ACCEL-001~006

| ID | 修订重点 |
|---|---|
| ACCEL-001 | 使用带单位的结构化 AcceleratorRequest；Provider 声明设备、资源名、共享、隔离、拓扑和可执行性 |
| ACCEL-002 | 租用模式扩展为独占、硬件分区、软件共享、时间片/MPS/MIG/厂商模式与多卡组，能力按实际组合协商 |
| ACCEL-003 | 停用切分不影响整卡；同一设备的 DRA 与 extended-resource 路径不得双写 |
| ACCEL-004 | 不支持的能力明确拒绝；隔离等级、超售、QoS 和多卡切分限制对用户可见 |
| ACCEL-005 | 三口径之外增加物理/逻辑/超售/碎片化和 unknown 状态，指标缺失不得按零处理 |
| ACCEL-006 | 回收结合租约、作业状态、checkpoint 和宽限期；硬件重配置具有唯一 Owner 并串行执行 |

### 9.8 其他既有 Requirement 修订

| ID | 修订内容 |
|---|---|
| FABRIC-001 | 支持逻辑或物理平面分离，按场景配置，不强制所有环境三物理网络 |
| FABRIC-002 | 能力快照增加 GPU/NIC/NUMA、MTU、驱动/固件与验证时间；配置与实测状态分离 |
| FABRIC-003 | 拓扑、接口附加、RDMA 实际使用和 NCCL/业务性能形成闭环证据 |
| FABRIC-004 | GDS/GPUDirect RDMA 分路径标记 unsupported/configured/verified/fallback/unknown，不作无条件直通承诺 |
| STO-007 | 修正为块/文件均可通过 CSI；对象、目录配额与阵列数据服务采用相应扩展接口 |
| STO-008 | 强制配额必须有后端生效证据；不可用时仅记账并明确展示 |
| COST-002 | OpenCost 仅为一种 CostProvider；成本注明来源、价格版本、覆盖率与置信度 |
| COST-003 | 预算策略允许 alert/queue/deny/throttle/preemptible-only/approval/resize；生产变更需显式授权 |
| PSCALE-004 | 不仅按 Kubernetes 版本判断；同时验证特性门控、API、节点、容器运行时与实际不重启证据 |
| TENANT-009 | 默认拒绝策略须包含平台必要的系统例外和可审计放行，避免阻断必需系统流量 |
| TENANT-010 | Pod Certificates 等能力按目标版本和子特性成熟度协商，不因单一版本号统一开放 |
| PUPG-007 | 金丝雀健康增加 API、投影、Provider、Pack 兼容和业务探测，不局限于 Pod Running |
| SEC-006 | 证据增加 Pack digest、Provider 版本、性能基线与迁移/回滚结果，保留 lab/functional/production 分级 |

---

## 10. 轻量与高性能验收体系

### 10.1 测量原则

1. 所有数值必须绑定硬件、Kubernetes/内核/Provider 版本、部署档位、 Pack 清单、数据集和并发模型；
2. 区分“HNB 核心”“HNB 扩展”“Kubernetes 底座”“外部数据库/Registry/可观测后端”的资源开销；
3. 同时记录空载、稳定负载和突发负载，不用单次最优值；
4. 性能结果与原生路径做同环境对照，平台侧不能通过减少功能获得不公平优势；
5. 下表数值是**建议的首轮工程预算**，应在参考硬件上基线测试后由 ADR 固化，不是当前已实现指标。

### 10.2 控制面建议 SLO

| 指标 | Minimal（仅 T0/T1 必需包） | 通用要求 |
|---|---:|---|
| HNB 核心空载 RSS（不含 K8s、外部 DB、Registry、遥测后端） | ≤ 2 GiB | 连续 30 分钟，分别列出进程明细 |
| HNB 核心空载 CPU 平均值 | ≤ 0.5 vCPU | 连续 30 分钟，排除首次启动与迁移 |
| 已认证只读管理 API P95 | ≤ 300 ms | 在声明的参考并发与数据规模下 |
| 管理动作受理 P95（不含实际执行） | ≤ 500 ms | 包含鉴权、校验与持久化，不包含外部 Provider 执行 |
| 核心重启至 Ready | ≤ 120 s | 已提交 Operation 不丢失，可恢复执行或明确补偿 |
| 普通扩展启用 P95（镜像已缓存、无数据迁移） | ≤ 180 s | 不重启内核，既有管理 API 可用 |
| 扩展停止接纳 P95 | ≤ 60 s | 不默认驱逐业务，后续 drain 时间单列 |
| Read Model 常规投影延迟 P95 | ≤ 5 s | 指定事件速率；显示 lag，突发时背压不阻塞核心 |
| 无 AI/虚拟化 Pack 时的基础应用路径 | 全部通过 | 不加载相关 CRD、Webhook、Provider 与 UI |

建议另建 Standard/HA 档位预算，不能用 Minimal 的结果代替生产高可用认证。

### 10.3 扩展故障与规模测试

至少验证：

- 单 Provider 断连、重复事件、乱序事件和长时间重放；
- 单 Pack CrashLoop 不影响登录、审计、其他 Pack 与既有业务查询；
- 目标集群断连 30 分钟后状态显示 stale，恢复后不重复创建资源；
- 大规模 Pod/作业事件突发时，核心 API 与 Operation 提交仍满足 SLO；
- 卸载含 CRD/Webhook/finalizer 的 Pack 不造成目标 API 卡死；
- 升级失败可在声明范围内回滚，无法回滚的迁移在批准前显式提示。

规模测试至少分为 S/M/L 三档，档位的节点、Pod、CR、事件/s、并发作业和 Read Model 数据量应在测试计划中固定；不得以未注明规模的“支持万级”作为验收结论。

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
- 先冻结契约和资源语义，再实现 Provider，避免多个团队围绕错误模型并行开发；
- 单机 AIJob 不依赖高速 Fabric，多机业务验收才依赖 Fabric；
- Dataset 不是 AIJob 全局前置，因此数据资产与作业可并行；
- ModelService 可从外部已发布模型起步，不依赖训练链路全部完成；
- 虚拟化/HCI-L3 与 AI 主干解耦，避免再次形成大一统发布。

### 11.2 推荐阶段

| 阶段 | 范围 | 主要交付 | 退出门槛 |
|---|---|---|---|
| R0：生产基线 | 既有 V1 门禁 | HA、备份恢复、air-gap、Gateway/Storage、非实现者复装、证据 | 原 V1 生产门禁通过，智算不抢占资源 |
| R1：架构纠偏与契约 | ADR-V5-001~006、KERNEL/PACK/READ、统一资源模型 | 内核负清单、Pack 清单、扩展生命周期、Operation 边界、AIJob/ModelService API 草案 | 两个示例 Pack 不改内核完成安装/启停/升级；关闭后 T0/T1 全绿 |
| R2：单机通智闭环 | AIJob、Trainer/JobSet Provider、基础设备、可选 Dataset、模型候选 | 单机和单机多卡训练、状态投影、失败分类、ModelArtifact | 7 天长时作业不占用运行态 Operation；无数据集场景可跑；至少两种 Runtime 可插拔 |
| R3：多机高性能 | SchedulingIntent、Fabric、拓扑、checkpoint、CacheProvider | 多机训练、唯一调度责任链、RDMA/NCCL 验证、恢复演练 | 同环境基线达标；整组恢复和 checkpoint 校验通过；无静默降级 |
| R4：模型发布与推理 | ModelEvaluation/Release、ModelService、ServingProvider、Gateway | 外部模型直接部署、训练模型发布、灰度、弹性、SLO 与成本 | 登记/发布/部署隔离；滚动与回滚、长请求 drain、推理指标齐全 |
| R5：生产运营 | 三口径看板、FinOps、租约、审计证据、故障与升级 | 成本对账、预算策略、设备回收、Pack 金丝雀与重放 | 生产故障、升级、卸载和预算策略演练通过 |
| R6：虚拟化与 HCI 可选线 | VirtualizationProvider、统一存储/网络、裸金属可选 | 容器＋VM＋AI 统一治理，逐级 HCI 认证 | 按 L1/L2/L3 分别验收，不以目录条目替代联合证据 |

R2 与 R4 的“外部模型直接推理”可并行；R6 可在 R1 后独立推进虚拟化契约，但不得影响 R0 和 AI 主干。

### 11.3 Change backlog 重排

| 顺序 | Change ID | 依赖 | 说明 |
|---:|---|---|---|
| 1 | `define-v5-architecture-decisions` | 无 | 通过六项 ADR，修订 KERNEL-002 与 KubeVirt 冻结条款 |
| 2 | `harden-capability-pack-runtime` | 1 | PackRelease/Installation、权限、依赖、资源、迁移、健康和卸载 |
| 3 | `define-unified-compute-contracts` | 1 | ResourcePool/Class、SchedulingIntent、AcceleratorRequest、公共 Profile |
| 4 | `deliver-aijob-contract-and-read-model` | 2、3 | AIJob、TrainingProvider、事件和投影；不要求 Dataset 必先实现 |
| 5 | `deliver-dataset-and-lineage-contracts` | 3 | Dataset、LineageRecord、外部数据引用；可与 4 并行 |
| 6 | `deliver-single-node-training-loop` | 4；设备 Provider 可用 | 单机/单机多卡、Runtime、ModelArtifact 候选；可复用 5 |
| 7 | `deliver-accelerator-governance` | 3 | 设备能力、结构化资源、健康与 Owner；不强依赖完整调度 Pack |
| 8 | `deliver-scheduling-responsibility-chain` | 3 | 准入/放置 Owner、Kueue 或 Volcano 首个实现、冲突防护 |
| 9 | `deliver-high-speed-fabric` | 3；物理网络就绪 | Fabric 安装与能力验证可早于 AIJob，多机业务验收依赖 6、8 |
| 10 | `deliver-checkpoint-and-cache-runtime` | 4、5；目标存储可用 | Checkpoint、CacheProvider、恢复和冷/热缓存基线 |
| 11 | `deliver-multinode-training-loop` | 6、8、9、10 | 多机训练、拓扑、容错、性能证据 |
| 12 | `deliver-model-release-and-serving` | 2、3；模型可外部导入 | 不与训练闭环形成循环；训练转服务时复用 5/6 |
| 13 | `deliver-ai-operations-and-finops` | 6 或 12 至少一条业务路径 | 成本、预算、租约、看板、证据与 SLO |
| 14 | `deliver-virtualization-provider` | 2、3 | 可选通算线，KubeVirt 首个参考实现 |
| 15 | `certify-ai-hci-levels` | 按目标档位选择依赖 | L1/L2/L3 分别认证，不设不必要的全量前置 |

该 DAG 消除了 V4.0 中“数据资产依赖作业、作业又以 AI-007 为前置”的循环，也避免 Fabric 与作业互相成为安装前置。

---

## 12. 验收矩阵

| 维度 | 必须通过的场景 | 证据等级建议 |
|---|---|---|
| 微内核 | 仅安装最小包完成身份、目标管理、基础应用交付；AI/VM/调度包关闭后 T0/T1 全绿 | functional，生产另证 |
| 按需扩展 | 第三方示例 Pack 不改内核完成签名验证、安装、启用、升级、禁用和卸载 | functional |
| 故障隔离 | 扩展崩溃、Provider 断连和事件风暴不影响核心鉴权、审计及其他 Pack | production 前必测 |
| Operation 边界 | 7 天训练、自动恢复、HPA 和调度不产生运行态 Operation；管理动作完整审计 | functional/production |
| Read Model | 重复/乱序/重放幂等，断连显示 stale，延迟可观测，Portal 不伪造实时状态 | production 前必测 |
| 通智统一 | 容器、AIJob、ModelService、VM 使用同一租户/策略/配额/网络存储 Profile 和成本归属 | 按启用能力验收 |
| 单机训练 | 有/无 Dataset、两种 Runtime、失败分类、模型候选登记、原生性能对照 | functional |
| 多机训练 | gang/准入唯一 Owner、RDMA 实际生效、拓扑不满足拒绝、同环境 NCCL/业务基线 | production 候选 |
| 容错续训 | checkpoint 原子发布、完整性校验、整组恢复、不可重试错误不重启、恢复后指标验证 | production 前必测 |
| 数据与缓存 | Dataset 版本固定、权限与保留、冷/热缓存、回源、一致性与淘汰 | functional/production |
| 模型治理 | 登记/评估/发布/部署/撤回分离，未发布模型不可获得生产流量 | production 前必测 |
| 推理服务 | 外部模型直接部署、灰度回滚、弹性、长请求 drain、TTFT/TPOT/Token 成本 | production 候选 |
| 加速器 | 至少 NVIDIA＋一类其他设备按认证矩阵验证；隔离等级可见；不支持组合明确拒绝 | 按型号分别认证 |
| 存储 | CSI 卷、对象、目录配额/仅记账、checkpoint 与缓存路径分别验证 | 按后端分别认证 |
| FinOps | 成本来源与价格版本可追溯；硬预算/排队/可抢占等策略按配置执行；生产不被擅自降配 | production 前必测 |
| 轻量与性能 | §10 控制面预算、扩展启停、投影延迟、原生对照和 AI 业务指标达到批准门槛 | 绑定参考环境 |
| HCI | L1/L2/L3 按定义分别验收；未启用虚拟化或存储联合能力时不得越级宣传 | 按环境授权 |

所有功能验收同时提供：Pack/Provider/目标版本、digest、配置、测试数据、原始结果、失败记录和复现步骤。功能存在不等于性能达标，lab 证据不等于生产授权。

---

## 13. V4.0 到 V5.0 的迁移清单

### 13.1 文档与规格

1. 以 ADR-V5-001 修订 KERNEL-002，不再要求持续 Reconcile 进入 Operation；
2. 以 ADR-V5-003 解除 KubeVirt 路径冻结，但仍保持三类 RuntimeTarget；
3. 新增 `extension-runtime`、`model-serving`、统一计算与 HCI 分级规格；
4. 按 §9 修订 JOB/FABRIC/AI/SCHED/ACCEL/STO/COST 等既有 ID；
5. 将 V4.0 的固定性能倍数、文件存储和数据集强制表述标记为 superseded；
6. 用 §11 DAG 替换原 change backlog 依赖；
7. 保持现有代码进度与 productionAuthorized 状态，不因文档升级而改写完成度。

### 13.2 API 与数据兼容

- 现有 `GPU/VGPU/VRAM` 配额字段设置弃用周期，先增加结构化模型和双读适配，再停止新写入；
- 旧 AIJob/Job 若已有实现，通过转换 Webhook 或迁移命令保留 UID、审计和资产引用；
- SchedulingIntent 旧版本保留，新增解析结果中的 Owner 与 Provider 能力版本；
- ModelRegistry 既有数据映射为 ModelArtifact，新增 Release 而不是覆盖原事实；
- Read Model 重放前固定事件 schema 和去重键，防止迁移期间重复下发；
- Pack 安装记录补齐 digest、权限、配置版本、目标 UID 和迁移版本。

### 13.3 产品文案与承诺

建议统一使用：

> HNB Cloud 以微内核提供统一治理和开放扩展契约，通算与智算共享身份、策略、资源池、制品、可观测和成本体系；训练、推理、虚拟化、存储、网络与异构加速均通过可认证能力包按需启用。

避免在证据不足时使用：

- “所有异构芯片无差别统一调度”；
- “任意 GPU 都可无损切分和强隔离”；
- “RDMA 必然提升固定倍数”；
- “开启 GPUDirect 即所有数据直达显存”；
- “安装 KubeVirt 即获得完整 HCI”；
- “支持某开源项目即生产可用”。

---

## 14. 最终架构原则（建议冻结）

1. **内核稳定，能力外置**：只有公共契约和最小治理进入内核，业务与厂商差异进入 Pack/Provider。
2. **按需不是只装得上**：扩展必须具备版本、依赖、权限、资源、迁移、健康、回滚和退出完整生命周期。
3. **管理动作受控，持续状态自治**：Operation 管一次性管理动作，控制器管 Reconcile，Read Model 管可观测事实。
4. **数据面不穿透中心**：训练、推理、RDMA、存储和高频遥测不得经过中心微内核。
5. **统一治理，不伪造等价**：通算与智算统一公共语义，但不把容器、VM、训练与推理强塞入同一生命周期。
6. **能力协商，不做静默降级**：异构设备、调度、存储、网络和推理均按实际能力与证据开放。
7. **AI 是完整产品闭环**：开发、数据、训练、评估、模型发布、推理、运营与回收相互解耦又可组合。
8. **先 L2 后 L3**：先实现通智资源池级融合，再按客户需求完成计算/存储/网络/虚拟化联合超融合。
9. **轻量与性能均可测量**：资源预算、时延、投影、扩展启停、调度、训练和推理都有基线与对照。
10. **开放但有认证边界**：第三方可接入，生产承诺必须绑定版本、环境和证据等级。

---

## 15. 评审落地建议

下一轮评审不应继续增加组件清单，而应先完成三项决策：

1. 批准 ADR-V5-001~006，尤其是 Operation 边界、虚拟化定位和结构化加速器模型；
2. 选择一个第三方示例 Pack 和一个 TrainingProvider 做“不改内核”的垂直验证；
3. 用同一个参考环境建立 Minimal 控制面、单机训练、多机训练和推理原生基线，随后再冻结量产 SLO。

完成这三项后，V5.0 才能从“架构完整的文档”转化为“可验证、可组装、可交付的平台工程路线”。
