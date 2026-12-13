# harden-operation-handoff

- **Change ID**: `harden-operation-handoff`（规划编号 C04）
- **Tier**: T0（所有权治理与交接准入语义；不新增组件、不改 `OP-003` 十态集合）
- **影响平面**: 平台内核平面（所有权治理模式、交接准入、同步交接判据）
- **受影响 specs**: `provider-conformance`（ADDED `PROV-012`）、`composition-operation`（ADDED `OP-013`、`OP-014`）
- **依赖 change**:
  - `define-v5-architecture-decisions`（C01）——`KERNEL-002` 放宽为四类路径，使"目标侧 Owner 接管"成为合法路径；
  - `define-minimal-pack-provider-contract`（C02a）——`PROV-011` 已定义 `ownership` 段的**声明**与冲突判定；
  - `define-durable-intent-handoff`（C04a）——`OP-010~012` 已定义**状态维度**、幂等与防复活。
- **迁移影响**: 无代码迁移。本 change 不修改 `OP-001~012`、`PROV-001~011` 的既有文本，只在其上补齐"模式运行边界""fencing 分级判定""同步交接判据"三块空白。
- **回滚策略**: 纯规格变更。回滚即还原 delta。

## Why

C01/C02a/C04a 把"受治理管理执行链"的**形状**立住了：四类路径、所有权声明、三维状态。但三处**判据**仍然缺失，而它们恰好是实施时最容易各写一套的地方。

**1. `PROV-011` 只定义了模式的枚举，没定义模式在运行期的写入边界。** 四种模式（Observe / Govern / Adopt / Manage）在 `PROV-011` 里各自只有一句话。真正落地时会撞上这些没答案的问题：

- Govern 模式下，原生 `kubectl`/GitOps 与 HNB **同时**写一个字段，算不算违规？如果 HNB 只写 `spec` 的 A 字段、GitOps 写 B 字段，这是合法的分工还是双写？
- Govern 的"治理证据覆盖率"是什么？覆盖 60% 的对象时，能不能对外宣称"已完整治理"？
- Manage 模式下有人 `kubectl edit` 了受管字段，平台是覆盖、拒绝还是告警？"紧急 Break-Glass"的时限与到期行为没写。
- 从 Observe 迁到 Manage，能不能一步到位？中间要不要经过 Adopt？

这些问题不写死，每个 Provider 会自己发明一套，最终"唯一 Owner"退化成一个口号。

**2. `PROV-011` 提到"目标侧 fencing 能力等级"，但等级如何判定、各级允许什么动作，没有规格。** `PROV-011` 只在 Adopt 的拒绝路径上引用了 `SingleOwner`，其余两级（`Enforced`、`Revocable`）在规格里**从未被定义**。后果很具体：Provider 会自报 `Enforced`（因为自报不需要证据），平台据此放行自动接管，而目标侧实际上拦不住旧写者——这正是"两个写者同时写"的生产事故形态。

**3. 同步强交接的成功判据没有规格。** `OP-010` 定义了三维状态，`OP-012` 定义了取消防复活，但 V5.3 §4.3 要求"同步强交接用于 Owner 迁移、设备重配置等显式关键动作，Operation 只有收到指定持久确认后成功，超时标记 pending/degraded/unknown 并对账，不推断失败或释放资源"——这条**既不是状态维度问题，也不是幂等问题**，是"什么算成功"的判据问题。没有它，实现者会把"HTTP 200 返回"当成成功，或者在超时后重试时新建第二个对象。

三条都是 C01 放宽后的**封口条件**：`PROV-011` 回答"谁声明拥有"，本 change 回答"拥有之后能写到哪、判据是什么、失败怎么办"。

## What Changes

### 一、`PROV-012` 四种治理模式的写入边界与切换序列（ADDED）

模式按「目标 + 对象范围」声明，**模式不是成熟度等级**（不隐含"Manage 比 Observe 高级"）。逐模式定义边界：

| 模式 | 写入边界 | 必报证据 | 硬禁止 |
|---|---|---|---|
| Observe | 零写入、不接管生命周期 | 事实源标注、采集时效 | 不得以"只读"为由跳过身份与租户边界校验 |
| Govern | 原生工具保留写入，但**同字段不得双写** | 治理证据覆盖率 + 未覆盖对象/字段清单 | 覆盖率不足不得宣称"完整治理" |
| Adopt | 仅迁移已声明的对象与字段，串行且幂等 | 预检结果、撤权确认、在途对账结果 | 失败不得留在半迁移状态 |
| Manage | HNB 意图经 Operation，控制器持原生子资源 | 旁路写入检测记录、Break-Glass 审计 | 外部直接写受管字段不得被静默接受 |

切换序列：`Observe → Govern → Adopt → Manage` 的子序列，**禁止跨级跳转**（如 Observe 直跳 Manage）。每次切换 SHALL 是新 generation 并留迁移事件。同一对象范围被声明为两种模式 SHALL 拒绝。

### 二、`OP-013` 目标侧 fencing 能力分级与接管准入（ADDED）

| 等级 | 目标侧保障 | 允许的交接动作 |
|---|---|---|
| `Enforced` | 每次实际副作用在目标端/存储端校验有效 epoch/token，旧 token 失效 | 按认证范围自动迁移 |
| `Revocable` | 撤销旧写权限，确认撤权传播与在途写收敛，读回后激活新 Owner | 仅受控串行迁移 |
| `SingleOwner` | 无可靠目标侧 fencing/撤权 | 仅 Observe/Govern 或固定单 Owner 受限 Manage；禁止自动接管与并发迁移 |

三条封口：
- 等级 SHALL 由**目标侧实测验证**得出，SHALL NOT 由 Provider 自报；未验证一律按 `SingleOwner` 处理（fail-closed）；
- 中心 CAS、`resourceVersion`、Server-Side Apply、仅持有 Lease SHALL NOT 被视为 fencing 证据；
- 迁移失去联络 SHALL NOT 激活第二个写者；配额 SHALL 仅在权威来源确认无残留后释放。

与 `OP-008` 的分工：`OP-008` 管 HNB **内部** Step Lease 的 generation 单调性；`OP-013` 管**目标侧跨系统**的所有权写者。

### 三、`OP-014` 同步强交接的成功条件与超时语义（ADDED）

- 同步强交接用于 Owner 迁移、设备重配置等**显式关键动作**，SHALL 在 Operation 创建时显式标注为同步；
- Operation SHALL **仅在收到目标侧指定持久确认**（CAS 确认 owner + epoch）后置为 `Succeeded`；
- 超时 SHALL 标记 `pending`/`degraded`/`unknown` 并进入对账，SHALL NOT 推断失败、SHALL NOT 释放资源；
- 重试 SHALL 复用同一 `objectUID` 与 `generation`，SHALL NOT 新建第二个对象；
- 重复确认 SHALL 幂等。

与 `OP-010` 的分工：`OP-010` 定义三维状态**是什么**；`OP-014` 定义同步路径下**何时算完成**。

## Capabilities

### New Capabilities

无新增 capability。

### Modified Capabilities

- `provider-conformance`：新增 `PROV-012`。`PROV-001~011` 文本不改——`PROV-011` 仍是所有权**声明**与冲突判定的唯一出处，`PROV-012` 只补运行期边界与切换序列。
- `composition-operation`：新增 `OP-013`、`OP-014`。`OP-001~012` 文本不改——`OP-008` 的 Step 级 fencing 与 `OP-010` 的三维状态保持原语义。

## Impact

- **用户价值**：不会出现"平台说管了、原生工具还在改"的双写；不会出现"Provider 自报能 fencing、结果两个写者"的事故；同步交接超时后不会重复建对象，也不会谎称失败并释放配额。
- **非目标**：
  1. 不定义 `ownership` 段的字段清单（`PROV-011`，C02a 已完成）；
  2. 不定义三维状态集合与幂等键（`OP-010~012`，C04a 已完成）；
  3. 不定义 fencing 的**实现机制**（目标端 token 校验、Webhook、存储层 CAS 均属实现选型）；
  4. 不定义 Agent 离线授权的防回滚水位与可信租约（V5.3 `HNB53-R09`，见规划 §5.3 缺口，需独立 change）；
  5. 不引入新组件、不新增常驻进程。
- **兼容性**：纯新增。既有 Provider 若只声明 `mode: Manage` 而不声明 fencing 等级，按 `SingleOwner` 处理——这是**收紧**，不是破坏：`PROV-011` 已要求 Adopt 必须有 fencing 能力，本 change 只是把"没有证据就算没有能力"写死。
- **安全风险**：若允许 Provider 自报 `Enforced`，等于把"唯一 Owner"的判定权交给被判定方。本 change 以三条封口：实测验证、未验证 fail-closed、中心侧证据不算数。
- **资源预算**：0 常驻增量。证据采集复用既有 Read Model 与审计链。
- **可观测要求**：治理证据覆盖率与未覆盖清单必须可查；fencing 等级必须随目标注册信息暴露；同步交接的 `unknown` 必须可被运维筛选并转人工。
- **退出判据**：
  1. `openspec validate --all --strict` 通过，`PROV-012`、`OP-013`、`OP-014` 无孤儿引用；
  2. `PROV-012` 与 `PROV-011` 无重复定义——评审需确认前者管"运行期边界与切换"，后者管"声明与冲突"；
  3. `OP-013` 与 `OP-008` 分层清晰——前者管目标侧跨系统写者，后者管内部 Step Lease generation；
  4. `OP-014` 与 `OP-010` 不冲突——前者是同步路径的成功判据，后者是三维状态定义；
  5. 后续 C06/C07/C21 可直接引用这三条，无需再定义"什么算接管成功"。
