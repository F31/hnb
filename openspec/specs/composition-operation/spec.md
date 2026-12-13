# composition-operation

## Purpose
定义 CompositionRelease、ExecutionPlan、Operation 状态机、DAG 和补偿语义。

## Requirements

### Requirement: [OP-001] 不可变 ExecutionPlan
平台 SHALL 将 ReleaseManifest 或 CompositionRelease 解析为不可变 ExecutionPlan，固定目标、Artifact digest、参数、SecretReference、Provider 版本、策略结果和步骤 DAG。

**Traceability:** CMPOS-03, INT-03

#### Scenario: 计划生成后发布被修改
- **GIVEN** 一个 ExecutionPlan 已经批准
- **WHEN** 市场产生新的 Release
- **THEN** 已批准计划仍引用原版本和 digest
- **AND** 重新部署新版本必须生成新计划

### Requirement: [OP-002] DAG 与输出绑定
CompositionRelease SHALL 支持依赖顺序、并行、条件、参数映射和跨节点输出绑定；Helm MAY 作为节点执行器，但 SHALL NOT 成为平台组合编排的唯一机制。

**Traceability:** CMPOS-01, CMPOS-02, CMPOS-08

#### Scenario: 部署应用数据库缓存组合
- **GIVEN** 一个组合包含 PostgreSQL、Valkey 和业务应用
- **WHEN** 平台执行组合
- **THEN** 数据库和缓存就绪后其连接输出被绑定到应用
- **AND** 可并行步骤并行执行

### Requirement: [OP-003] 持久化状态机
Operation SHALL 至少支持 Pending、PendingApproval、Queued、QueuedOffline、InProgress、Paused、Compensating、Succeeded、Failed、Cancelled；终态 SHALL 不再自动迁移。

**Traceability:** EDGE-18, METH-02

#### Scenario: 离线目标上的部署
- **GIVEN** EdgeRuntimeTarget 当前离线
- **WHEN** 用户提交允许排队的部署
- **THEN** Operation 进入 QueuedOffline
- **AND** 超过 maxOfflineDuration 后按策略失败并告警

### Requirement: [OP-004] 幂等恢复与断点续作
Operation Step SHALL 具备幂等键、重试策略、超时、检查点和恢复规则；控制器重启 SHALL 从持久化状态恢复而非重复创建资源。Worker 调用 Runtime Provider 时 SHALL 传播权威幂等键、已提交 Checkpoint 和当前 fencing token，且仅在严格验证 Provider 成功响应后提交成功结果。

**Traceability:** CMPOS-04, RDI-002, RDI-003

#### Scenario: Worker 在步骤中重启
- **GIVEN** 一个部署已完成前两步
- **WHEN** platform-worker 重启
- **THEN** Operation 从最近检查点继续
- **AND** 已成功步骤不会重复产生资源

#### Scenario: Provider 调用后发生重投
- **GIVEN** Provider 已收到包含幂等键和 fencing token 的执行请求
- **WHEN** Worker 在提交结果前重启并重新执行 Step
- **THEN** Provider 使用幂等键避免重复创建资源
- **AND** Worker 只接受当前 Lease 下可 fenced commit 的结果

### Requirement: [OP-005] 补偿与有状态安全
失败补偿 SHALL 按资源类型和策略执行；有状态组件失败时默认 SHALL NOT 自动删除数据卷、备份或持久化实例。

**Traceability:** CMPOS-05

#### Scenario: 组合部署中数据库后续步骤失败
- **GIVEN** 数据库已经初始化数据
- **WHEN** 业务应用部署失败并触发补偿
- **THEN** 系统保留数据库数据并将其标记为需人工处理
- **AND** 无状态资源可按策略自动回滚

### Requirement: [OP-006] 审计与证据链
每个 Operation SHALL 记录发起人、审批人、来源 Release、ExecutionPlan digest、策略结果、Provider、步骤日志、最终结果和回滚证据。

**Traceability:** INT-03, AI-OPS-03

#### Scenario: 审计一次生产回滚
- **GIVEN** 生产实例发生回滚
- **WHEN** 审计人员查看 Operation
- **THEN** 可以还原从用户请求到目标资源变化的完整链路
- **AND** 敏感字段经过脱敏

### Requirement: [OP-007] Operation 状态权威与异步调度分离
Operation、Step、Checkpoint、Idempotency、Lease 和 Approval 的持久化存储 SHALL 是执行状态的唯一权威；异步消息系统 SHALL 仅传递执行意图和已提交事实。Worker SHALL 在执行前读取权威状态并获取有效 Lease，在持久化结果和待发布事件后确认消息；消息系统不可用 SHALL NOT 丢失已提交 Operation 或导致绕过 Operation 的直接执行。

**Traceability:** CMPOS-03, CMPOS-04, INT-05, OP-003, OP-004

#### Scenario: 消息系统在 Operation 提交后不可用
- **GIVEN** API 已在同一事务中提交 Operation 和待发布事件
- **WHEN** 异步消息系统暂时不可用
- **THEN** Operation 保持 Queued 且待发布事件可重试
- **AND** 消息系统恢复后 Operation 自动继续而无需重新提交

#### Scenario: Worker 在外部调用后确认前重启
- **GIVEN** Worker 已调用 Provider 且消息尚未确认
- **WHEN** Worker 重启并重新收到同一 Step 命令
- **THEN** Worker 从权威状态、Lease 和 Checkpoint 判断恢复动作
- **AND** 已成功的外部资源不会被重复创建

#### Scenario: 陈旧消息尝试执行已结束 Operation
- **GIVEN** Operation 已处于 Succeeded、Failed 或 Cancelled 终态
- **WHEN** Worker 收到该 Operation 的陈旧 Step 命令
- **THEN** Worker 不执行任何目标写操作并安全确认消息
- **AND** 陈旧投递进入可观测计数和审计上下文

### Requirement: [OP-008] 单调外部执行 fencing
平台 SHALL 为每次成功的 Step Lease 获取分配全局唯一且单调递增的 fencing generation，并 SHALL 在 Lease 释放后保留该 Step 已授予的最大 generation。Worker 的续租、重试和结果提交 MUST 同时匹配当前 attempt identity、generation、owner 和有效 Lease。

**Traceability:** OP-004, OP-007, RDI-005

#### Scenario: Provider 成功后 Worker 崩溃
- **GIVEN** Worker A 以 generation 41 创建了外部资源但尚未提交 Step 结果
- **WHEN** Lease 过期且 Worker B 获得更高 generation
- **THEN** Worker B 安全接管同一资源并提交一次成功结果
- **AND** Worker A 的延迟外部写入和数据库提交均被拒绝

#### Scenario: Lease 释放后重新获取
- **GIVEN** 一个 Step 的 Lease 已释放或删除
- **WHEN** 该 Step 再次获取 Lease
- **THEN** 新 generation 大于此前已授予的 generation
- **AND** generation 不因事务回滚、冲突或进程重启而复用

### Requirement: [OP-009] ExecutionPlan 节点组亲和性
ExecutionPlan SHALL 支持 `node_group_affinity` 字段，指定目标节点组列表。Worker 在路由 Step 时 SHALL 将该字段传递给 Provider，Provider SHALL 将其映射为目标运行环境（Kubernetes 节点标签或 KubeEdge 节点组）的亲和性约束。

**Traceability:** EDGE-04, ENG-001, ERP-005

#### Scenario: 指定节点组的 ExecutionPlan
- **GIVEN** 边缘环境包含 node-group-a 和 node-group-b
- **WHEN** 用户创建 ExecutionPlan 指定 `node_group_affinity: ["node-group-a"]`
- **THEN** 所有 Step 均路由到该节点组
- **AND** 非该节点组的目标不会执行这些 Step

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

### Requirement: [OP-013] 目标侧 fencing 能力分级与接管准入

平台 SHALL 将目标侧 fencing 能力分为三级，并按等级限定允许的交接动作：

| 等级 | 目标侧保障 | 允许的交接动作 |
|---|---|---|
| `Enforced` | 每次实际副作用在目标端或存储端校验有效 epoch/token，旧 token 已失效且无法绕过 | 按认证范围自动迁移 |
| `Revocable` | 可撤销旧写权限，且能确认撤权传播与在途写收敛，读回后才激活新 Owner | 仅受控串行迁移 |
| `SingleOwner` | 无可靠的目标侧 fencing 或撤权能力 | 仅 Observe/Govern，或固定单 Owner 的受限 Manage；禁止自动接管与并发迁移 |

等级 SHALL 由目标侧实测验证得出，SHALL NOT 采信 Provider 自报。未经实测验证的目标 SHALL 按 `SingleOwner` 处理（fail-closed），并在目标注册信息中标注 `FENCING_LEVEL_UNVERIFIED`。

下列任一证据 SHALL NOT 被视为足以证明旧写者已无法写入：中心侧 CAS、Kubernetes `resourceVersion`、Server-Side Apply、仅持有 Lease。

迁移过程中失去目标联络时，平台 SHALL NOT 激活第二个写者，SHALL 保持 `Unknown` 并转入人工确认。配额与资源额度 SHALL 仅在权威来源确认无残留后释放。

本要求与 `OP-008` 的分工：`OP-008` 约束 HNB 内部 Step Lease 的 fencing generation 单调性；本要求约束目标侧跨系统所有权写者的接管准入。

**Traceability:** PROV-011, OP-008, HNB53-R04, HNB521-03

#### Scenario: 未验证等级按 SingleOwner 处理

- **GIVEN** 一个新接入的目标仅声明 `fencing: Enforced`，但未提供任何实测证据
- **WHEN** 请求对该目标上的存量对象执行自动接管
- **THEN** 平台按 `SingleOwner` 处理并拒绝自动接管，返回 `OWNER_FENCING_UNSUPPORTED`
- **AND** 在目标注册信息中标注 `FENCING_LEVEL_UNVERIFIED`

#### Scenario: Revocable 等级只允许串行迁移

- **GIVEN** 一个目标的 fencing 等级经实测为 `Revocable`
- **WHEN** 同时对两个命名空间发起 Owner 迁移
- **THEN** 平台将其串行化，第二个迁移在前一个撤权确认与读回完成前不得开始
- **AND** 不得并发激活两个新 Owner

#### Scenario: 仅持有 Lease 不足以作为接管证据

- **GIVEN** 旧写者仅在中心侧持有未过期的 Lease
- **WHEN** 请求以该 Lease 为据执行目标侧接管
- **THEN** 平台拒绝将该 Lease 作为 fencing 证据
- **AND** 要求提供目标侧 epoch 校验或撤权传播确认

#### Scenario: 迁移失联不激活第二写者

- **GIVEN** 一个 `Enforced` 目标的迁移已派发，随后网络分区
- **WHEN** 平台无法确认旧 epoch 是否仍可写入
- **THEN** 新 Owner 不被激活，状态保持 `Unknown` 并转人工
- **AND** 不释放原 Owner 的配额与额度

#### Scenario: 无残留确认后才释放配额

- **GIVEN** 一个对象已从目标侧删除，但权威来源尚未确认残留清理
- **WHEN** 平台处理配额释放
- **THEN** 配额保持占用直至权威来源确认无残留
- **AND** 不得因删除请求返回成功即释放配额

### Requirement: [OP-014] 同步强交接的成功条件与超时语义

平台 SHALL 支持同步强交接，用于 Owner 迁移、设备重配置等显式关键动作。同步属性 SHALL 在 Operation 创建时显式标注，SHALL NOT 由平台按启发式推断。

同步强交接的 Operation SHALL 仅在收到目标侧指定的持久确认（目标侧以 CAS 确认 `owner` 与 `ownerEpoch`）后才置为 `Succeeded`。未收到该确认前，Operation SHALL NOT 报告为 `Succeeded`。

超时 SHALL 将状态标记为 `pending`、`degraded` 或 `unknown` 并进入对账，SHALL NOT 推断为失败，SHALL NOT 释放资源或配额。重试 SHALL 复用同一 `objectUID` 与 `generation`，SHALL NOT 因超时重试而新建第二个对象。重复的目标侧确认 SHALL 幂等，SHALL NOT 产生第二次副作用。

本要求与 `OP-010` 的分工：`OP-010` 定义三维状态的含义与可见性；本要求定义同步路径下"何时算完成"。

**Traceability:** OP-010, OP-012, HNB521-03, HNB53-R04

#### Scenario: 未收到目标持久确认不得报告成功

- **GIVEN** 一次 Owner 迁移的同步 Operation 已派发，目标侧返回传输层成功但未返回 CAS 确认
- **WHEN** 查询该 Operation
- **THEN** 状态不为 `Succeeded`，保持 `Dispatched` 或 `pending`
- **AND** 不得以传输层成功作为完成依据

#### Scenario: 超时转未知而不判定失败

- **GIVEN** 一次设备重配置的同步交接在约定时限内未收到确认
- **WHEN** 超时发生
- **THEN** 状态标记为 `unknown` 并进入对账队列
- **AND** 不释放设备配额，不宣称失败

#### Scenario: 超时重试不新建第二个对象

- **GIVEN** 一次同步交接超时后触发重试
- **WHEN** 重试请求发出
- **THEN** 复用原 `objectUID` 与 `generation`
- **AND** 目标侧不产生第二个对象

#### Scenario: 重复确认幂等

- **GIVEN** 目标侧对同一次交接发送了两次相同的 CAS 确认
- **WHEN** 平台处理第二次确认
- **THEN** 结果与第一次一致，不产生额外副作用
- **AND** 审计记录中第二次确认标注为重复
