# ai-workload Specification

## Purpose

定义平台训练类作业的契约：AIJob 作业对象与任务类型、TrainingProvider 的能力声明与适配边界、提交与运行态的分离、以及作业可观测与有效训练产出（goodput）。

本 capability **不**定义失败分类与 checkpoint 恢复细则（`JOB-004`，由 C11/C14 承载，本 capability 当前不含该条），**不**定义 Dataset 对象与数据血缘（`AI-007`/`AI-011`，属 C10），**不**定义训练产出登记路径（`AI-009`，属 C11），**不**定义调度、队列与拓扑（`SCHED-*`，属 C06/C07），也**不**规定具体训练框架实现（Trainer V2 为优先参考适配，不是规格要求）。

## Requirements

### Requirement: [JOB-001] AIJob 作业对象与任务类型
平台 SHALL 提供 AIJob 作为训练类作业的平台对象，`task` SHALL 支持 `train`、`finetune`、`evaluate`、`batch`、`custom`。AIJob SHALL NOT 复用 Kubernetes `batch/v1 Job` 的语义，SHALL NOT 要求平台对象暴露单一框架的 CR 结构；框架专有字段 SHALL 经版本化 `runtimeConfig` 或 Runtime 模板传递。

Dataset 引用 SHALL 默认为可选，由租户策略或行业模板决定是否强制。租户策略未设置 `datasetRequired=true` 时，提交 `datasetRefs: []` SHALL 被接受，SHALL NOT 返回 `JOB_DATASET_REQUIRED`。

资源声明 SHALL 默认整卡独占；加速器数量 SHALL 标明作用域（每副本或总计）；平台 SHALL NOT 强制用户以算力百分比表达需求。

**Traceability:** JOB-001, COMPUTE-001, AI-RUN-01, AI-RUN-02

#### Scenario: 无数据集算法测试
- **GIVEN** 一个不使用外部数据、仅使用程序合成样本的 AIJob
- **WHEN** 租户策略未设置 `datasetRequired=true`
- **THEN** 平台允许提交并记录 `datasetRefs=[]`
- **AND** 不得返回 `JOB_DATASET_REQUIRED`

#### Scenario: 策略强制数据集时拒绝无数据提交
- **GIVEN** 某行业模板将 `datasetRequired` 设为 `true`
- **WHEN** 用户提交 `datasetRefs: []` 的作业
- **THEN** 平台拒绝并返回 `JOB_DATASET_REQUIRED`
- **AND** 拒绝原因指明是由模板强制而非平台默认为强制

#### Scenario: 批量任务不绕过配额
- **GIVEN** 一个 `task: batch` 的 AIJob
- **WHEN** 提交该作业
- **THEN** 它走与训练相同的租户、配额、审计与成本归属路径
- **AND** 不因 `task` 取值不同而跳过配额校验

#### Scenario: 框架专有字段不进入平台对象顶层
- **GIVEN** 某框架需要一个平台未定义的专有参数
- **WHEN** 用户提交作业
- **THEN** 该参数经版本化 `runtimeConfig` 或 Runtime 模板传递
- **AND** 平台不为该框架新增顶层字段

### Requirement: [JOB-002] TrainingProvider 能力声明与适配边界
TrainingProvider SHALL 在其注册声明中给出：支持的 `task` 与 API 版本、Runtime 与框架版本范围、单机与多机拓扑及角色模板、弹性与暂停能力、状态映射与终态判定规则、失败分类与整组或局部恢复能力、最大重试与退避、checkpoint 由应用自管或框架协助或 Provider 协助、日志与训练指标与 Profiler 来源、目标 CRD 版本与 OwnerReference 及 finalizer 与垃圾回收方式、能力不支持时的原因码。

Trainer V2（TrainJob）SHALL 作为优先参考适配；JobSet、MPI、KubeRay 等框架 SHALL 经 Provider 接入。AIJob SHALL 是平台统一入口，SHALL NOT 要求抹平原生 API 的高级能力。

请求超出 Provider 声明范围时，平台 SHALL 明确拒绝并返回原因码，SHALL NOT 静默降级为单机、忽略多机要求或跳过弹性声明。Provider 声明缺少某一维度时，平台 SHALL NOT 接受依赖该维度的作业，但 SHALL NOT 因此拒绝该 Provider 接受不依赖该维度的作业。

**Traceability:** JOB-002, PROV-011, PACK-007, AI-RUN-02, AI-RUN-03

#### Scenario: 多机请求被单机 Provider 拒绝
- **GIVEN** 一个 TrainingProvider 仅声明单机能力
- **WHEN** 用户提交需要多机拓扑与角色模板的 AIJob
- **THEN** 平台拒绝并返回原因码，指明缺失的是多机拓扑能力
- **AND** 不得降级为单机执行

#### Scenario: 声明缺 checkpoint 维度时拒绝依赖自动恢复的作业
- **GIVEN** 某 Provider 未声明 checkpoint 归属
- **WHEN** 用户提交声明了自动恢复策略的作业
- **THEN** 平台拒绝并说明缺失维度
- **AND** 该 Provider 仍可接受不依赖自动恢复的作业

#### Scenario: 原生高级能力经 runtimeConfig 传递
- **GIVEN** 某框架提供平台对象未建模的高级调度参数
- **WHEN** 用户通过 `runtimeConfig` 传入该参数
- **THEN** Provider 将其透传给原生 CR
- **AND** 平台不因未建模而拒绝或丢弃该参数

### Requirement: [JOB-003] 提交与运行态分离
AIJob 的提交、取消与删除 SHALL 使用短 Operation，并 SHALL 按 `OP-010` 可靠接受意图、独立报告交接状态与运行状态，按 `OP-011` 保证请求级幂等。

Operation 成功 SHALL 仅表示意图与待派发记录已持久接受，SHALL NOT 表示容量已预留、目标已接管或作业已就绪。Provider 暂时不可用时 SHALL 保持 `handoffPending` 并按阈值告警，SHALL NOT 改写已成功受理的 Operation，SHALL NOT 据超时释放配额。

`Queued`、`Running`、`Recovering`、`Succeeded`、`Failed` 及自动重试 SHALL 由 Provider 控制器与 Read Model 负责，SHALL NOT 由中心 Operation 状态机推进。运行态 SHALL 按 `READ-001` 携带 `observedGeneration`、`observedAt` 与 `lag`；落后或来源断连时 SHALL 返回 `unknown` 或 `stale`，SHALL NOT 继续显示 `Running`。

同步强交接 SHALL 仅用于显式声明的关键动作（如设备重配置），默认路径 SHALL 为异步。

**Traceability:** JOB-003, OP-010, OP-011, OP-012, READ-001

#### Scenario: Provider 不可用时提交仍被受理
- **GIVEN** 目标集群的 TrainingProvider 处于不可用状态
- **WHEN** 用户提交 AIJob
- **THEN** Operation 受理成功且 `handoffStatus` 为 `pending`
- **AND** 达到告警阈值后产生 `HANDOFF_TIMEOUT` 告警，Operation 不改判为失败，配额不释放

#### Scenario: 断连时运行态返回 unknown
- **GIVEN** 某 AIJob 此前显示 `Running`，其目标集群已断连超过时效阈值
- **WHEN** 查询该作业状态
- **THEN** 返回 `unknown` 或 `stale` 并标注最后观测时间与 lag
- **AND** 不得继续显示 `Running`

#### Scenario: 取消成功不代表进程已退出
- **GIVEN** 一个 `Running` 的 AIJob 被取消
- **WHEN** 取消 Operation 成功
- **THEN** 运行态由控制器收敛至终止态，平台以运行态而非 Operation 状态报告作业是否停止
- **AND** 不得以"取消 Operation 成功"宣称训练进程已退出

#### Scenario: 重复提交不产生第二个作业
- **GIVEN** 用户以同一幂等键重复提交同一 AIJob
- **WHEN** 两次请求均到达
- **THEN** 平台返回同一 Operation 与同一目标对象
- **AND** 目标侧只有一份作业记录

### Requirement: [JOB-004] 失败分类与恢复决定

平台 SHALL 将作业失败分为可重试与不可重试两类。分类 SHALL 由 TrainingProvider 按其声明给出，SHALL NOT 由用户指定，SHALL NOT 由平台按错误文本猜测；分类无法确定时 SHALL 按不可重试处理。

不可重试类失败（代码、数据、权限、配置）SHALL 直接进入 `Failed`，SHALL NOT 自动重启，SHALL NOT 消耗重试预算。

可重试类失败（节点、网络、设备、抢占）SHALL 按 `JOB-002` 声明的 FailurePolicy 执行整组重启或框架支持的局部恢复。平台 SHALL NOT 将分布式作业的恢复表述为"把单个进程迁到另一张卡"。

只有原子发布完成且校验通过的 checkpoint SHALL 可用于自动恢复；处于 `writing` 或 `validating` 的 checkpoint SHALL NOT 被使用。无有效 checkpoint 时 SHALL 按策略从头重启或失败并说明原因；从头重启 SHALL 显式标注未续训，SHALL NOT 以"已恢复"表述。checkpoint 存在但恢复条件不满足（运行代次、框架版本、分片布局不兼容）时 SHALL 拒绝使用并返回 `JOB_CHECKPOINT_NOT_RESUMABLE`。

重试与退避预算 SHALL 按作业运行代次计量，耗尽后 SHALL 转 `Failed` 并返回 `JOB_RECOVERY_BUDGET_EXHAUSTED`。被抢占或主动暂停引起的重新调度 SHALL NOT 计入故障重试预算，且恢复原因 SHALL 标注为抢占或暂停而非故障。

恢复后平台 SHALL 验证 global step、数据游标与关键指标；验证不通过 SHALL 中止该次恢复并返回 `JOB_RESUME_VERIFICATION_FAILED`，SHALL NOT 以"进程已启动"判定恢复成功。Provider 不提供验证所需信息时 SHALL 报告为无法验证，SHALL NOT 视为通过。

`CheckpointRecord` 的字段、写入、校验算法与保留生命周期归 checkpoint 运行时，本 Requirement 只声明哪一类 checkpoint 有权进入自动恢复路径。

**Traceability:** JOB-004, JOB-002, JOB-003, JOB-005, ACCEL-006

#### Scenario: 不可重试错误不得重启

- **GIVEN** Provider 报告作业失败原因为训练代码抛出未捕获异常
- **WHEN** 控制器处理该失败
- **THEN** 作业直接进入 `Failed` 并标注不可重试原因
- **AND** 不重启、不消耗重试预算

#### Scenario: 未完成校验的 checkpoint 不得用于恢复

- **GIVEN** 最新 `CheckpointRecord` 处于 `writing` 或 `validating` 状态
- **WHEN** 作业发生可重试故障
- **THEN** 平台选择最近一个 `complete` 且校验通过的版本恢复
- **AND** 若没有有效版本，则按策略从头重启并显式标注未续训，或失败并说明原因

#### Scenario: 整组恢复而非迁移单卡

- **GIVEN** 一个四卡分布式作业其中一张卡发生硬件故障
- **WHEN** 平台执行恢复
- **THEN** 按 FailurePolicy 整组重启，或执行框架声明支持的局部恢复
- **AND** 平台不将该过程表述为"把训练进程迁到另一张卡"

#### Scenario: 预算按代次耗尽即失败

- **GIVEN** 作业声明的重试预算为三次，且当前运行代次已用完
- **WHEN** 再次发生可重试故障
- **THEN** 作业转 `Failed` 并返回 `JOB_RECOVERY_BUDGET_EXHAUSTED`
- **AND** 不继续无限重启

#### Scenario: 抢占不消耗故障预算

- **GIVEN** 作业因节点回收被抢占并重新排队
- **WHEN** 作业重新调度成功并恢复
- **THEN** 本次恢复不计入故障重试预算
- **AND** 恢复原因标注为抢占而非故障

#### Scenario: 恢复后验证不通过则中止

- **GIVEN** checkpoint 已加载，但恢复后 global step 低于该 checkpoint 记录值
- **WHEN** 平台执行恢复后验证
- **THEN** 中止该次恢复并返回 `JOB_RESUME_VERIFICATION_FAILED`
- **AND** 不以"进程已启动"判定恢复成功

### Requirement: [JOB-005] 作业可观测与有效训练产出
平台 SHALL 提供排队时长、启动时长、单步耗时、吞吐、loss、通信与 IO、checkpoint 时长、恢复次数与 goodput 观测。

goodput SHALL 以有效训练产出（如有效 step 数与每 step 样本数之积）相对墙钟时间计算，SHALL NOT 以加速器利用率替代。利用率与 goodput 出现背离时，平台 SHALL 报告 bottleneck 候选而非仅报告利用率。

高频训练指标与日志 SHALL 进入时序或日志系统，Read Model SHALL 只保存索引与摘要（与 `READ-001` 一致）。

**Traceability:** JOB-005, OBS-001, OBS-002, READ-001

#### Scenario: 利用率高但 goodput 低
- **GIVEN** 某作业加速器利用率达 95%，但 step 耗时因数据读取抖动显著上升
- **WHEN** 用户查看作业观测
- **THEN** 平台显示 goodput 下降并给出 IO 作为瓶颈候选
- **AND** 不得仅以利用率高判断训练有效

#### Scenario: 恢复次数可查
- **GIVEN** 一个作业因节点故障恢复过两次
- **WHEN** 查看该作业的观测视图
- **THEN** 显示恢复次数与每次恢复的时间点
- **AND** 恢复期间的 goodput 下降可见，不被平均值掩盖

#### Scenario: 高频指标不入投影
- **GIVEN** 一个每秒产生大量 step 指标的作业
- **WHEN** 这些指标被采集
- **THEN** 明细进入时序系统，Read Model 只保存聚合摘要与索引
- **AND** 不因指标写入而增加内核事务库负载
