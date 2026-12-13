## ADDED Requirements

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
