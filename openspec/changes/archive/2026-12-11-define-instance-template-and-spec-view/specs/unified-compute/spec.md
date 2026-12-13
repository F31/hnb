## ADDED Requirements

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
