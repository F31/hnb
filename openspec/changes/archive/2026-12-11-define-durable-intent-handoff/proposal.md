# define-durable-intent-handoff

- **Change ID**: `define-durable-intent-handoff`（规划编号 C04a）
- **Tier**: T0（执行状态语义；不新增组件、不改 `OP-003` 十态集合）
- **影响平面**: 平台内核平面（Operation 状态语义与幂等权威）
- **受影响 specs**: `composition-operation`（ADDED `OP-010`、`OP-011`、`OP-012`）
- **依赖 change**: `define-v5-architecture-decisions`（C01）。C01 把 `KERNEL-002` 放宽为四类路径后，声明式提交路径的"短 Operation 受理意图 → 异步交接 → 目标 Owner 接管"成为合法路径，但**该路径的三层状态与幂等语义没有任何规格**。本 change 补这三条。
- **迁移影响**: 无代码迁移。`OP-003` 十态集合不变；本 change 在其上增加两个**正交**状态维度（交接、资源），不修改既有状态迁移规则。
- **回滚策略**: 纯规格变更。回滚即还原 delta。

## Why

C01 定义了四类路径，其中"声明式提交"这条最复杂：一个 `AIJob` 提交会经历三个不同的事实层，而现有 `OP-003` 只有一个状态机。

具体风险（都是会在实施时撞上的）：

**1. `Operation.Succeeded` 有两种含义，但没有任何规格区分。** 受治理管理动作（安装、升级）的 `Succeeded` 表示"做完了"；声明式提交的 `Succeeded` 只表示"意图已持久接受"。若两者共用同一措辞，运维人员看到 `Succeeded` 会以为训练作业已经跑起来了。V5.3 §4.3 明确要求"API 和门户分别显示三维状态"，但 `OP-003` 的十态无法表达。

**2. 幂等键的作用域与摘要绑定未定义。** `OP-004` 定义了 Step 级幂等键（用于重试与恢复），但**API 请求级**的幂等没有规格。后果：客户端重试同一个 `idempotencyKey` 但改了请求体，平台会返回第一次的结果，用户以为新请求生效了。这是一个会静默吞掉配置变更的缺陷。

**3. 取消后的迟到消息可能复活对象。** `OP-007` 有一条 Scenario 处理"陈旧消息尝试执行已结束 Operation"（Step 级），但它针对的是**已终态 Operation 的 Step 命令**。取消/删除场景更复杂：派发消息可能在取消之后到达目标，Provider 可能创建出一个已被取消的对象。这不是"陈旧 Step 命令"，而是"意图已撤销但副作用已发生"。

这三条都是 C01 放宽的**必要配套**：不定义它们，"短 Operation + 异步交接"就会变成一个语义模糊的黑洞。

## What Changes

### 一、`OP-010` 意图、交接、运行三维状态分离（ADDED）

在既有 `OP-003` 十态之上，增加两个正交维度，**不替换十态**：

| 维度 | 状态集合 | 权威来源 |
|---|---|---|
| IntentStatus | Accepted / Rejected / Cancelled | HNB 意图存储（即 `OP-003` 的 Operation 状态） |
| HandoffStatus | Pending / Dispatched / Accepted / Confirmed / Rejected / Degraded / Unknown | 持久派发记录与目标侧接管确认 |
| ResourceStatus | Pending / Queued / Reconciling / Ready / Degraded / Failed / Terminated | 原生控制器与 Provider；Read Model 仅投影 |

三条硬约束：
- `Operation.Succeeded` 在声明式提交路径下 SHALL 只表示意图已持久接受，SHALL NOT 表示容量已预留、已接管或 Ready；
- 三个维度 SHALL 独立报告，SHALL NOT 用任一维度覆盖另一维度；
- `observedGeneration < generation` SHALL 报告为未收敛/stale，SHALL NOT 报告为 Ready。

### 二、`OP-011` 幂等键作用域与请求摘要绑定（ADDED）

- 幂等键 SHALL 按「租户 + 目标 + 操作」作用域唯一；
- 幂等键 SHALL 绑定请求摘要（digest）；同键不同摘要 SHALL 拒绝并返回 `IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_DIGEST`；
- 意图与待派发记录 SHALL 同事务持久化（outbox 或等价机制）。

### 三、`OP-012` 取消/删除的迟到消息防复活（ADDED）

- 取消/删除 SHALL 原子记录新 generation 或 tombstone；
- 派发前与目标副作用前 SHALL 验证有效意图；迟到消息 SHALL NOT 复活已取消对象；
- 若旧请求已在途或目标离线无法验证撤销，SHALL 保持"取消待确认"，SHALL NOT 宣称已取消或已释放；
- 新旧对象 UID SHALL NOT 混用，旧状态 SHALL NOT 覆盖新状态。

## Capabilities

### New Capabilities

无新增 capability。

### Modified Capabilities

- `composition-operation`：新增 `OP-010~012`。`OP-001~009` 文本**不改**——`OP-003` 的十态、`OP-004` 的 Step 幂等、`OP-007` 的状态权威、`OP-008` 的 fencing 全部保持原语义，本 change 只在其上增加正交维度与 API 级幂等。

## Impact

- **用户价值**：`Succeeded` 不再骗人——用户能看到"意图已接受 / 正在派发 / 尚未就绪"三段进度。配置变更不会被幂等键静默吞掉。取消操作不会留下"已取消但对象还在"的幽灵。
- **非目标**：
  1. 不改 `OP-003` 的十态集合（新增的是正交维度，不是新状态）；
  2. 不定义 fencing 三档判定算法（`OP-013`，属 C04）；
  3. 不定义 Provider 所有权注册（`PROV-011`，C02a 已完成）；
  4. 不实现 outbox、派发记录表或 tombstone（实现任务）；
  5. 不定义投影的工程约束（`READ-001`，C02a 已完成）。
- **兼容性**：纯新增。既有 Operation 行为不变——受治理管理动作仍按十态走，`Succeeded` 仍表示"执行完成"。新增语义**只作用于声明式提交路径**，且必须由路径标识区分。这一点必须在实现时严格限定，否则会把管理动作的 `Succeeded` 也改成"仅受理"。
- **安全风险**：`OP-012` 若允许"迟到消息复活"，会导致已取消的资源被重新创建，可能造成配额泄漏与安全边界失效。本 change 以三条封口：取消原子记录 tombstone、副作用前验证意图、无法验证时保持待确认而非宣称完成。
- **资源预算**：0 常驻增量。
- **可观测要求**：三维状态必须分别可查（API 与门户），`observedGeneration`/`generation` 与 stale 标识必须暴露。具体指标由 `READ-001` 的投影契约承载。
- **退出判据**：
  1. `openspec validate --all --strict` 通过，`OP-010~012` 无孤儿引用；
  2. `OP-010` 与 `OP-003` 不冲突——评审需确认十态集合未被改动，且三维状态只在声明式提交路径生效；
  3. `OP-011` 与 `OP-004` 分层清晰——前者是 API 请求级幂等，后者是 Step 执行级幂等，评审需确认无重复定义；
  4. `OP-012` 与 `OP-007` 的陈旧消息 Scenario 不重复——前者管"意图撤销后的副作用"，后者管"终态 Operation 的陈旧 Step 命令"；
  5. 后续 C04（`OP-013`）与 C09（`JOB-003`）可直接引用这三条。
