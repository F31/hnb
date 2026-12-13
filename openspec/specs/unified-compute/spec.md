# unified-compute Specification

## Purpose

定义通算与智算工作负载共享的公共治理面与资源语言：容器、批任务、AIJob 与 ModelService 复用同一套租户、身份、策略、配额、资源目录、网络/存储 Profile、审计与成本归属。本 capability 刻意只统一"语言与治理"，不统一"工作负载 CRD"——各工作负载类型仍由对应领域 capability 定义。此外它承载资源规格视图（InstanceType）与实例模板：把节点容量与设备能力投影为可检索的只读规格，并规定模板声明与供给的边界。它不定义配额的计算与校验规则（`identity-tenancy` 的 `TENANT-011`）、不定义设备切分与共享（`accelerator-governance`）、不定义实例运行期状态机（实例状态归各工作负载类型）、也不定义路由到运行目标的执行机制（`runtime-target`、`runtime-driver-execution`）。

## Requirements

### Requirement: [COMPUTE-001] 通算与智算的公共治理与资源语言
平台 SHALL 让容器应用、批处理任务、AIJob 与 ModelService 复用同一套公共语义，且该复用 SHALL NOT 通过合并为单一工作负载 CRD 实现。公共语义 SHALL 至少包含：租户/项目/工作空间/环境层级、身份与策略、配额与预留/租约、不可变制品引用（镜像、制品、数据集、模型）、网络与存储 Profile、调度意图、观测与成本归属、审计与证据。

各工作负载对象 SHALL 独立演进其生命周期与状态机，SHALL 仅通过引用同一套公共对象与标识实现统一。平台 SHALL NOT 为某一类工作负载另建平行的配额、成本归属或身份体系。

容量 SHALL 区分物理容量、可分配容量、已分配容量与实际使用四个口径，四者 SHALL NOT 混用或互相替代报告。资源池 SHALL 是治理与容量视图，SHALL NOT 替代 Kubernetes Node、Device、PVC 等底层事实源，也 SHALL NOT 维护可写的底层容量副账。

**Traceability:** TENANT-005, KERNEL-002, STO-001, AI-002

#### Scenario: AIJob 不另建配额体系
- **GIVEN** 一个租户已通过工作空间配置 CPU 与 GPU 配额
- **WHEN** 提交一个 AIJob
- **THEN** 其资源请求按同一套配额校验
- **AND** 平台不得要求该租户为 AIJob 单独配置第二套配额

#### Scenario: 不同工作负载可有不同对象
- **GIVEN** 一个长运行容器应用与一个 AIJob 共享同一租户与配额
- **WHEN** 查看两者的对象定义
- **THEN** 两者是各自独立的对象类型，具有不同生命周期与状态机
- **AND** 平台不得强制两者使用同一 CRD

#### Scenario: 容量四口径不得混用
- **GIVEN** 一个 GPU 资源池有 8 张物理卡，已按切分模式分配 80 个逻辑槽位，实际使用 12 个
- **WHEN** 展示容量
- **THEN** 物理、可分配、已分配与实际使用分别报告
- **AND** 不得以单一「分配率」替代四口径

#### Scenario: 资源池不维护可写容量副账
- **GIVEN** 一个资源池视图展示某节点的可分配容量
- **WHEN** 节点实际容量发生变化
- **THEN** 视图从底层事实源刷新
- **AND** 平台不得以自身缓存作为可写容量权威

### Requirement: [COMPUTE-004] 资源规格视图与实例模板

平台 SHALL 提供 InstanceType 作为资源规格视图，并允许基于规格与蓝图派生实例模板，供用户按分类自服务申请环境。

InstanceType SHALL 是只读投影，CPU、内存、整卡数、VRAM（MiB）与 VGPU（百分比）SHALL 沿用 `TENANT-011` 的单位与作用域口径，SHALL NOT 定义第二套资源单位、折算系数或可写容量副账。规格视图 SHALL 按 `COMPUTE-001` 的物理/可分配/已分配/实际使用四口径分别报告，SHALL NOT 以单一分配率替代。

实例模板 SHALL 声明分类、默认值及其来源、所需能力、网络与存储 Profile、到期与回收策略；分类 SHALL 为可扩展声明，SHALL NOT 成为调度、计量或配额分支的硬编码枚举。模板 SHALL NOT 内嵌 Provider 私有参数、Chart 值或 CRD 字段，仅通过受支持选项暴露，与 `BLUE-001` 的隐藏底层一致。

模板产出 SHALL 经既有解析与执行链落成既有工作负载对象（Application、AIJob 或 ModelService），SHALL NOT 直接写目标，SHALL NOT 引入 ComputeInstance 等新的顶层领域对象。只有证明既有对象无法表达必要的实例生命周期、访问或计量语义时，才可提出新领域 ADR。

模板 SHALL 版本化且不可变；已创建实例 SHALL 固定其引用的模板版本，模板新版本 SHALL NOT 静默改变已创建实例。

**Traceability:** COMPUTE-001, TENANT-011, TENANT-010, BLUE-001, BLUE-002, OP-001, KERNEL-002, RT-001, HNB53-D07, HNB53-R08, A53-07

#### Scenario: 规格视图沿用既有资源单位
- **GIVEN** 一个包含 4 张 48GiB 整卡的资源池
- **WHEN** 展示该池可用的 InstanceType 规格
- **THEN** 整卡规格以卡数表达，共享规格以 VRAM 的 MiB 与 VGPU 的 1–100 百分比表达
- **AND** 平台不得为规格视图引入「显存点数」等第二套单位或厂商折算系数

#### Scenario: 规格视图不是容量权威
- **GIVEN** 规格视图展示某资源池的可分配容量
- **WHEN** 底层节点被移出或整卡被重新分配
- **THEN** 视图从底层事实源刷新
- **AND** 平台不得把规格视图缓存当作可写容量权威，也不得据此超卖

#### Scenario: 模板不暴露 Provider 私有参数
- **GIVEN** 一个 AI 推理黄金路径模板，其底层由某 ServingProvider 的 Chart 交付
- **WHEN** 用户在自服务流程中填写参数
- **THEN** 只出现规格、副本、并发与资源等受支持选项
- **AND** 模板不暴露 Chart 值、CRD 字段或 Provider 私有参数

#### Scenario: 模板经既有执行链落地
- **GIVEN** 一个已发布的实例模板
- **WHEN** 用户基于模板提交创建请求
- **THEN** 平台生成固定模板版本与制品 digest 的 ExecutionPlan，经 Operation 执行
- **AND** 模板或其发布方不得直接写入目标集群

#### Scenario: 不引入新的顶层领域对象
- **GIVEN** 用户请求一个 GPU 开发实例
- **WHEN** 平台解析该请求
- **THEN** 产出的是既有工作负载对象，并由既有执行链交付
- **AND** 平台不得新增 ComputeInstance 一类的顶层领域对象，除非已有 ADR 证明既有对象无法表达其生命周期、访问与计量

#### Scenario: 模板新版本不改动存量实例
- **GIVEN** 一个模板已发布 v2，且已有实例引用 v1
- **WHEN** 用户用 v2 新建实例
- **THEN** 存量实例仍引用 v1 并可继续运行
- **AND** 平台不得静默把存量实例迁移到 v2，迁移须作为显式变更经审批执行
