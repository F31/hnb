## MODIFIED Requirements

### Requirement: [KERNEL-002] Operation 唯一写入口
> **标题保留说明**：本要求原标题为「Operation 唯一写入口」。C01 将其语义放宽为"受治理管理执行链"后，标题不再完整描述内容，但 OpenSpec 的 MODIFIED 语义要求 delta 头与主规格**逐字一致**（否则归档拒绝）。因此保留原 ID 与原标题，新语义以正文承载；标题修订须走独立的改名流程，不得在 delta 中静默替换。

平台 SHALL 将写入分为四类路径并分别治理：受治理管理动作 SHALL 经持久化 Operation 执行；声明式对象 SHALL 由已注册所有权的控制器持续 Reconcile；声明式提交 SHALL 由短 Operation 可靠接受意图后异步交接给目标侧 Owner；高频数据面流量 SHALL NOT 穿透中心微内核。

受治理管理动作 SHALL 至少包含安装、升级、回滚、扩缩容触发、备份、恢复、切换、删除、GC、OTA、队列与配额变更、模型发布批准和租约回收。

声明式 Reconcile、自动弹性、调度绑定、故障恢复、checkpoint 周期任务与数据面流量 SHALL NOT 被表达为 Operation，也 SHALL NOT 仅因未创建 Operation 而被判定为旁路写入。

任何门户、Copilot、Provider 或 Controller SHALL NOT 在未注册所有权的情况下写入受管字段。所有权的注册、冲突处理与状态投影契约 SHALL 由 Provider Manifest 声明，同一受管字段 SHALL 有且仅有一个写 Owner。原生 kubectl 与 GitOps 工具 MAY 存在，但受管字段的授权、审计与租户边界 SHALL NOT 被绕过。

**Traceability:** KERNEL-023, PROV-001, OP-007, TENANT-005, RT-003, CMPOS-03, CMPOS-04, AI-OPS-02, GW-07, EDGE-18

#### Scenario: 外部组件请求资源变更
- **GIVEN** Gateway Provider 或 Copilot 生成资源变更计划
- **WHEN** 用户或策略批准执行
- **THEN** 平台创建可审计 Operation 并由 Runtime Driver 执行
- **AND** 直接调用集群写 API 的旁路请求被拒绝

#### Scenario: Provider 持续协调训练作业
- **GIVEN** 一个 AIJob 意图已被短 Operation 持久接受并交接给 TrainingProvider
- **WHEN** TrainingProvider 持续协调其拥有的 TrainJob 直至作业结束
- **THEN** 平台不为该协调过程创建任何运行态 Operation
- **AND** 作业的 Queued/Running/Recovering/Succeeded/Failed 状态经 Read Model 投影，交接状态与运行状态分别报告

#### Scenario: 控制器未注册所有权即写入受管字段
- **GIVEN** 某控制器未在其 Provider Manifest 中声明拥有 AIJob 的 `spec.accelerator`
- **WHEN** 该控制器写入该字段
- **THEN** 平台拒绝该写入并按旁路记录审计证据
- **AND** 不得以"该控制器已安装"作为授权依据

#### Scenario: 受治理管理动作仍必须经 Operation
- **GIVEN** 运维人员要求升级一个已纳管的 RuntimeTarget
- **WHEN** 提交升级请求
- **THEN** 平台创建持久化 Operation 并写入审计
- **AND** 直接调用目标写 API 的旁路请求被拒绝

### Requirement: [P1-WRITE-004] Complete Canonical Mutation Coverage
Every Release publication control and every governed management action SHALL
create or control the canonical
`Release/CompositionRelease -> ExecutionPlan -> Operation` chain. No public
route, Marketplace event consumer, Console action, CLI or AI extension SHALL
create, mutate or delete a RuntimeTarget outside that chain, and no Provider
SHALL accept a governed management command outside it.

A Provider MAY continuously reconcile the native resources it owns inside a
RuntimeTarget after a committed intent has been handed off, provided that its
ownership, permission, conflict policy and status projection are registered
through its Provider Manifest. Such reconciliation SHALL NOT be re-expressed as
an Operation, SHALL NOT write platform-owned intent fields, and SHALL NOT be
treated as a bypass solely because no Operation was created for it. A Provider
that has not registered ownership SHALL be treated as a bypass writer.

**Traceability:** KERNEL-002, PROV-001, AI-004, P0-BASE-003, P0-BASE-006

#### Scenario: Marketplace install is requested
- **GIVEN** an entitled subject requests installation of a published Release
- **WHEN** app-market accepts the lifecycle request
- **THEN** the request is correlated to one canonical Operation and no separate install command writes the target

#### Scenario: Provider reconciles a handed-off resource
- **GIVEN** a committed intent has been handed off to a registered Provider that owns `TrainJob` inside the target
- **WHEN** the Provider reconciles that resource without creating an Operation
- **THEN** the reconciliation is not reported as a bypass write
- **AND** the Provider does not write platform-owned intent fields such as `spec.replicas` or `spec.accelerator`

#### Scenario: Provider accepts an unregistered management command
- **GIVEN** a Provider has no registered ownership for the target object kind
- **WHEN** it accepts a management command that mutates that object kind
- **THEN** the platform rejects the resulting state as an unauthorized bypass
- **AND** the incident is recorded with the provider identity and target UID

## ADDED Requirements

### Requirement: [KERNEL-023] 内核最小职责与负清单
HNB Core SHALL 仅承担四类不可替代的公共职责：Identity & Policy（身份与租户上下文、授权判定、策略执行契约）、Capability Contract（能力与目标的最小注册、发现、版本协商、生命周期与制品引用契约）、Execution & State（最小 Operation 状态机、幂等、事务、Owner fencing、可靠任务交接）、Event & Audit（可靠投递与重放契约、最小审计与证据引用）。领域 Catalog、投影、制品服务与各领域执行计划 SHALL 按 Profile 启用，SHALL NOT 作为内核必启依赖。

以下能力 SHALL NOT 编译进入内核二进制或成为内核必启依赖：GPU/NPU 设备插件、MIG、HAMi-core 与厂商驱动；Kubeflow、JobSet、Ray、MPI、KServe、vLLM、Triton、SGLang；Kueue、Volcano 或其他具体调度器；Multus、SR-IOV、RDMA 与具体 CNI；具体 CSI、阵列 REST、对象存储与缓存系统；OpenCost、OpenLineage、Notebook 与实验追踪；边缘自治组件、AI Copilot 与具体模型；仅特定客户需要的审批、报表与行业合规逻辑。

新增内核依赖 SHALL 在提案中同时给出四项证明：所有最小部署都需要它、无法通过稳定 SPI 隔离、其加入不改变未启用扩展时的核心语义、以及资源预算与退出方案。审计与授权 SHALL NOT 因任一扩展未安装而失效。

**Traceability:** KERNEL-001, KERNEL-005, PROV-002, SEC-001

#### Scenario: 最小安装不包含领域实现
- **GIVEN** 仅安装 T0 与必需 T1 能力包
- **WHEN** 内核启动
- **THEN** 内核进程内不存在设备插件、具体调度器、推理引擎与具体 CSI 的实现
- **AND** 身份、审计与 Operation 提交仍可用

#### Scenario: 扩展全部卸载后审计仍生效
- **GIVEN** 全部 AI、观测与智能运维扩展被卸载
- **WHEN** 执行一次受治理管理动作
- **THEN** 审计记录仍完整写入
- **AND** 授权判定不依赖任何已卸载扩展

#### Scenario: 提案要求把设备插件并入内核
- **GIVEN** 一个提案要求将某厂商 device plugin 编入内核
- **WHEN** 评审该提案
- **THEN** 提案必须提供四项证明，缺任一项即被拒绝
- **AND** 拒绝理由与缺少的证明项写入评审记录
