## ADDED Requirements

### Requirement: [OP-010] 意图、交接与运行三维状态分离
声明式提交路径下，平台 SHALL 独立报告三个正交状态维度，且 SHALL NOT 用任一维度覆盖另一维度：

- `IntentStatus`：Accepted、Rejected、Cancelled，由 HNB 意图存储裁定；
- `HandoffStatus`：Pending、Dispatched、Accepted、Confirmed、Rejected、Degraded、Unknown，由持久派发记录与目标侧接管确认裁定；
- `ResourceStatus`：Pending、Queued、Reconciling、Ready、Degraded、Failed、Terminated，由原生控制器与 Provider 裁定，Read Model 仅投影。

本要求 SHALL NOT 改变 `OP-003` 的十态集合。受治理管理动作的 `Succeeded` 仍表示执行完成；声明式提交路径的 `Succeeded` SHALL 仅表示意图已持久接受，SHALL NOT 表示容量已预留、已接管或 Ready。`ResourceStatus` SHALL NOT 反向改写 `IntentStatus`。

`observedGeneration` 落后于当前 `generation` 时，平台 SHALL 报告为未收敛或 stale，SHALL NOT 报告为 Ready。三个维度 SHALL 在 API 与门户分别可见。

**Traceability:** OP-003, OP-007, KERNEL-002, READ-001

#### Scenario: 短 Operation 成功后作业尚未就绪
- **GIVEN** 一个 AIJob 提交，短 Operation 已返回 Succeeded
- **WHEN** 查询该作业状态
- **THEN** IntentStatus 为 Accepted，HandoffStatus 为 Pending 或 Dispatched，ResourceStatus 为 Queued 或 Pending
- **AND** 不得将 Operation 的 Succeeded 呈现为「作业已就绪」

#### Scenario: 管理动作的 Succeeded 语义不变
- **GIVEN** 一个 RuntimeTarget 升级的受治理管理动作
- **WHEN** 该 Operation 返回 Succeeded
- **THEN** 该 Succeeded 仍表示升级执行完成
- **AND** 不得被改写为「仅意图已接受」

#### Scenario: 目标侧失败不回写意图状态
- **GIVEN** 一个作业的 IntentStatus 为 Accepted 且 Operation 为 Succeeded
- **WHEN** 目标侧控制器报告 ResourceStatus 为 Failed
- **THEN** IntentStatus 保持 Accepted，Operation 保持 Succeeded
- **AND** 失败事实仅在 ResourceStatus 与事件中体现

#### Scenario: 未收敛不报告为就绪
- **GIVEN** 投影记录的 `lastObservedGeneration` 为 3，对象当前 `generation` 为 5
- **WHEN** 查询状态
- **THEN** 返回未收敛或 stale 标识
- **AND** 不得返回 Ready

### Requirement: [OP-011] 请求级幂等键作用域与摘要绑定
平台 SHALL 为声明式提交提供请求级幂等：幂等键 SHALL 按「租户 + 目标 + 操作」作用域唯一，且 SHALL 绑定请求摘要。同一幂等键携带不同请求摘要时，平台 SHALL 拒绝并返回 `IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_DIGEST`，SHALL NOT 返回首次请求的结果。

意图记录与待派发记录 SHALL 在同一事务中持久化（outbox 或等价机制），SHALL NOT 存在「意图已受理但派发记录丢失」的窗口。

本要求与 `OP-004` 的 Step 级幂等 SHALL 并存且分层：本要求约束 API 请求去重，`OP-004` 约束 Worker 重试与断点续作。

**Traceability:** OP-004, OP-007, TENANT-005

#### Scenario: 同键同摘要的重试被去重
- **GIVEN** 客户端以幂等键 K 与摘要 D 提交一次 AIJob
- **WHEN** 因网络超时以同键 K 与同摘要 D 重试
- **THEN** 平台返回同一意图标识，不创建第二个作业
- **AND** 不产生重复的派发记录

#### Scenario: 同键不同摘要被拒绝
- **GIVEN** 幂等键 K 已绑定摘要 D1
- **WHEN** 客户端以同键 K 与不同摘要 D2 提交
- **THEN** 平台拒绝并返回 `IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_DIGEST`
- **AND** 不得静默返回 D1 的结果

#### Scenario: 跨租户同键不命中
- **GIVEN** 租户 A 使用幂等键 K 提交
- **WHEN** 租户 B 使用相同字符串 K 提交
- **THEN** 视为不同幂等作用域，各自独立处理
- **AND** 不返回租户 A 的意图

#### Scenario: 意图与派发记录同事务
- **GIVEN** 一次声明式提交在持久化过程中进程崩溃
- **WHEN** 服务恢复
- **THEN** 要么意图与派发记录同时存在，要么两者都不存在
- **AND** 不存在只有意图而无派发记录的持久化结果

### Requirement: [OP-012] 取消与删除的迟到消息防复活
取消或删除 SHALL 原子记录新 generation 或 tombstone。派发前与目标副作用前，平台与目标侧 SHALL 验证意图仍然有效；迟到消息 SHALL NOT 复活已取消或已删除的对象。

若旧请求已在途或目标离线无法验证撤销，平台 SHALL 保持「取消待确认」状态，SHALL NOT 宣称已取消或已释放配额，SHALL 在对账确认后完成释放。新旧对象 UID SHALL NOT 混用，旧对象状态 SHALL NOT 覆盖新对象状态。

本要求与 `OP-007` 的陈旧 Step 消息处理 SHALL 并存：`OP-007` 覆盖已终态 Operation 的 Step 命令，本要求覆盖意图撤销后目标侧已发生的副作用。

**Traceability:** OP-005, OP-007, KERNEL-002

#### Scenario: 取消后迟到派发不得创建对象
- **GIVEN** 用户取消了一个 AIJob，意图已记录 tombstone
- **WHEN** 一条在取消前发出的派发消息到达目标
- **THEN** 目标侧校验意图无效并拒绝创建
- **AND** 不产生该作业的原生对象

#### Scenario: 目标离线时保持取消待确认
- **GIVEN** 用户取消一个作业，但目标集群离线
- **WHEN** 平台无法验证目标侧是否已创建对象
- **THEN** 状态为「取消待确认」，不宣称已取消
- **AND** 配额不释放，待重连对账后处理

#### Scenario: 旧状态不得覆盖新对象
- **GIVEN** 一个对象被删除后以同名重建，获得新的 UID
- **WHEN** 旧对象的迟到状态事件到达
- **THEN** 投影按 UID 区分，旧事件不写入新对象
- **AND** 新对象状态不被旧状态覆盖

#### Scenario: 已取消对象不被重新激活
- **GIVEN** 一个作业已取消且目标侧确认无残留
- **WHEN** 重试请求携带原幂等键到达
- **THEN** 平台返回取消结果，不重新创建
- **AND** 如需重新提交，须使用新的幂等键
