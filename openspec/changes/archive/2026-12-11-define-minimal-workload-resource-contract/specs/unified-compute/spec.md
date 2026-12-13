## Purpose
定义通算与智算工作负载共享的公共治理面与资源语言：容器、批任务、AIJob 与 ModelService 复用同一套租户、身份、策略、配额、资源目录、网络/存储 Profile、审计与成本归属。本 capability 刻意只统一"语言与治理"，不统一"工作负载 CRD"——各工作负载类型仍由对应领域 capability 定义。它不定义配额的计算与校验规则（`identity-tenancy` 的 `TENANT-011`）、不定义设备切分与共享（`accelerator-governance`）、也不定义路由到运行目标的执行机制（`runtime-target`、`runtime-driver-execution`）。

## ADDED Requirements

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
