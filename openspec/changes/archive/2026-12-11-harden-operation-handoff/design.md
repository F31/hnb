# Design: harden-operation-handoff

## 1. 上下文

C01 把 `KERNEL-002` 从"唯一写入口"放宽为"受治理管理执行链"，允许四类路径：Operation、Provider 自治、Read Model 投影、控制器 reconcile。放宽的代价是必须同时封住三个口子，否则"唯一 Owner"只是措辞：

- **谁声明拥有**：`PROV-011`（C02a 已产出）——`ownership` 段静态声明、冲突返回 `OWNER_CONFLICT`、不可运行时自证。
- **状态怎么表达**：`OP-010~012`（C04a 已产出）——三维状态、API 级幂等、防复活。
- **拥有之后写到哪、什么算接管成功、失败怎么办**：本 change。

前两块是"形状"，本块是"判据"。判据缺失时的典型现场：Provider 在 Manifest 里写 `mode: Manage, fencing: Enforced`，平台据此允许自动接管；但目标侧的旧控制器仍在 reconcile，两边同时写 `spec`。这不是理论风险，而是 Owner 迁移类事故的标准形态。

## 2. 目标与非目标

**目标**

1. 把四种治理模式从"枚举值"变成"可验收的写入边界"——每个模式写什么、不写什么、必须报什么证据、切换走什么序列。
2. 把 fencing 从"Provider 声明"变成"目标侧实测等级 + 按级限权"，且未验证一律 fail-closed。
3. 把同步强交接的成功判据写死——只有目标侧持久确认才算成功，超时转 unknown 而不是失败。

**非目标**

1. 不定义 fencing 的实现机制（目标端 token 校验、准入 Webhook、存储层 CAS 都属实现选型）。
2. 不定义 `ownership` 段字段清单（`PROV-011` 已定）。
3. 不定义三维状态集合（`OP-010` 已定）。
4. 不定义 Agent 离线授权的防回滚水位与可信租约（V5.3 `HNB53-R09`）——它属于目标侧自治与撤权传播，需要独立的 capability 与 change，本 change 只在 `OP-013` 中引用"撤权传播确认"作为 Revocable 的判据。
5. 不引入新组件、不新增常驻进程。

## 3. 架构位置

```text
                    ┌──────────────────────────────────────┐
                    │  平台内核（KERNEL-002 受治理执行链）  │
                    │  Operation / ExecutionPlan / 审计     │
                    └───────────────┬──────────────────────┘
                                    │ 意图 + 幂等（OP-010~012）
                                    ▼
                    ┌──────────────────────────────────────┐
                    │  交接层（本 change 的判据落点）       │
                    │  OP-013 fencing 分级 → 允许哪些动作   │
                    │  OP-014 同步判据 → 何时算 Succeeded   │
                    └───────────────┬──────────────────────┘
                                    │ 派发
                                    ▼
      ┌────────────────────────────────────────────────────────┐
      │  目标侧（按 PROV-012 的模式声明各自边界）                │
      │  Observe 只读 │ Govern 原生写 │ Adopt 迁移 │ Manage 受管 │
      └────────────────────────────────────────────────────────┘
```

关键点：**判据在交接层，不在 Provider 里**。Provider 只能声明它想要什么，等级由平台实测给出，动作由等级决定。这条是 `PROV-011`"不自证"的延伸。

## 4. 模式切换：为什么必须逐级

`Observe → Govern → Adopt → Manage` 不是流程洁癖，每一跳都在补前一级缺的证据：

| 切换 | 补上的东西 | 跳过会怎样 |
|---|---|---|
| Observe → Govern | 目标侧 RBAC/准入/审计已验证，字段分工已声明 | 直接进 Manage 时不知道目标侧能不能拦住旁路写 |
| Govern → Adopt | 撤权传播可确认、在途写可收敛、读回可验证 | 迁移时旧写者仍在写，两个 Owner 并存 |
| Adopt → Manage | 受管字段已收敛到 HNB、旁路检测已生效 | Manage 期间外部改动被静默接受 |

因此 `PROV-012` 禁止跨级跳转，并要求每次切换产生新 `generation`。跨级请求返回 `OWNER_MODE_CONFLICT`——这个错误码与"同一范围声明两种模式"共用，因为两者都是"模式声明不合法"，运维处置一致（重新走序列或撤销声明）。

## 5. fencing 三级：为什么只有三级

业界的隔离手段可以很多（token、lease、epoch、网络隔离、凭证吊销），但**平台能观测到的保障强度**只有三档：

| 档 | 可观测判据 | 不可冒充 |
|---|---|---|
| `Enforced` | 目标端每次副作用都校验 epoch/token，且能演示旧 token 被拒 | 中心 CAS、`resourceVersion`、SSA、仅持 Lease 都不算 |
| `Revocable` | 能撤销旧凭证、能确认传播完成、能读回确认在途写收敛 | 只撤销不确认传播 = 未撤权 |
| `SingleOwner` | 以上都做不到 | 默认档；未验证一律落这里 |

**为什么不做四级或五级**：等级越细，实测成本越高，且中间档（如"部分对象可 fencing"）会退化成逐对象判定，与"按目标 + 对象范围声明"的粒度冲突。三档已能覆盖"能自动迁 / 只能串行迁 / 不能迁"三种决策。

**为什么未验证要 fail-closed**：`PROV-011` 已要求 Adopt 必须有 fencing，但没规定"没有证据怎么办"。默认按声明放行等于把判定权交给被判定方。本 change 规定未验证按 `SingleOwner`，并在注册信息标注 `FENCING_LEVEL_UNVERIFIED`，让运维能区分"确认不支持"与"还没验"。

## 6. 同步与异步：判据差异

`OP-010` 已定义三维状态，但没区分同步与异步路径的**完成条件**：

| 路径 | Operation 成功的条件 | 超时语义 |
|---|---|---|
| 异步（默认，Application/AIJob/ModelService 创建更新） | 意图与派发记录已持久接受 | 保持 `handoffPending`，5 分钟仅告警，不改写已成功的 Operation |
| 同步（Owner 迁移、设备重配置） | 收到目标侧 CAS 确认 `owner` + `ownerEpoch` | 转 `pending`/`degraded`/`unknown` 并对账，不判失败、不释放 |

同步路径的关键约束是**超时重试不得新建对象**：复用 `objectUID` + `generation`。否则一次超时重试会留下两个设备重配置记录，且旧的那个还持有配额。

## 7. 数据模型

不建表，约定字段语义与归属：

| 语义 | 归属 | 定义位置 |
|---|---|---|
| `ownership.mode` / `ownership.fields` / `ownership.conflicts` | Provider Manifest | `PROV-011` |
| `ownership.fencingDeclared` | Provider 声明（**仅供参考，不作判定依据**） | `PROV-011` |
| `target.fencingLevel` / `target.fencingEvidence` / `target.fencingVerifiedAt` | 平台实测结果 | `OP-013` |
| `handoff.sync`（布尔） | Operation 创建时标注 | `OP-014` |
| `handoff.confirmationRef`（目标侧 CAS 确认凭据） | 交接层 | `OP-014` |
| `governance.coverage` / `governance.uncovered[]` | Read Model 投影 | `PROV-012` |

`fencingDeclared` 与 `fencingLevel` **必须分列**：前者是 Provider 的诉求，后者是平台的事实。合并成一列就会重现"自报即生效"的问题。

## 8. API / 事件契约（语义级）

| 动作 | 错误码 | 触发条件 |
|---|---|---|
| 声明重叠模式 | `OWNER_MODE_CONFLICT` | 同一对象范围被声明为两种模式，或跨级切换 |
| 字段重叠声明 | `OWNER_CONFLICT` | 由 `PROV-011` 定义，本 change 不改 |
| 无 fencing 能力接管 | `OWNER_FENCING_UNSUPPORTED` | 等级为 `SingleOwner` 或未验证 |
| 等级未实测 | `FENCING_LEVEL_UNVERIFIED` | 注册信息标注位，非拒绝码 |
| 同步交接未获确认 | 无独立错误码 | Operation 停留 `Dispatched`/`pending`，超时转 `unknown` |
| 同步交接超时 | 无独立错误码 | 进对账队列；**不得**返回失败 |

刻意不给同步超时设错误码：一旦有错误码，客户端就会把它当"失败"重试，而重试的正确行为是"复用同一 objectUID 查询"而不是"重新提交"。

## 9. 失败模式

| 失败模式 | 表现 | 处置 |
|---|---|---|
| Provider 自报 `Enforced` 即放行 | 两个写者并存，数据被交替覆盖 | 等级必须实测；未验证按 `SingleOwner` |
| 用中心 CAS 冒充目标侧 fencing | 目标侧旧控制器仍在写 | 明文列为"不算证据" |
| Govern 下同字段双写被当成"分工" | 字段值抖动，无法定责 | 字段级声明 + 未声明重叠即旁路 |
| 覆盖率 60% 宣称"已治理" | 客户按"已治理"验收，出事无法解释 | 必须报覆盖率与未覆盖清单 |
| Adopt 失败留半迁移 | 一半对象归 HNB、一半归外部 | 失败回退原 Owner 状态 |
| 同步超时判失败并释放配额 | 目标侧其实已接管，配额被二次分配 | 转 unknown，配额等权威确认 |
| 同步超时重试新建对象 | 两个设备重配置记录，旧记录占配额 | 复用 `objectUID` + `generation` |
| 跨级切换 Observe→Manage | 未验证 RBAC/撤权就拿到写权 | 禁止跨级，返回 `OWNER_MODE_CONFLICT` |

## 10. 替代方案与取舍

| 方案 | 评价 |
|---|---|
| **A. 把三条并入 `PROV-011`** | 不成立。`PROV-011` 是 Provider 注册期契约，`OP-013/014` 是交接期判据，混在一起会让 Provider 契约膨胀到不可评审 |
| **B. 只写 `PROV-012`，fencing 与同步判据留给实现** | 不成立。判据一旦留给实现，每个 Provider 会各写一套，正是本 change 要消除的分叉 |
| **C. fencing 做五级，覆盖"部分对象可 fencing"** | 不成立。与"按目标 + 对象范围声明"的粒度冲突，实测成本翻倍，决策收益不变 |
| **D. 同步超时返回明确失败码** | 不成立。客户端会把失败码当"可重试"，导致重复建对象；正确行为是复用 objectUID 查询 |
| **E. 本方案：三条正交增量 + 逐级切换 + 三级 fencing** | 采纳。各自可独立评审，不碰 `OP-001~012`、`PROV-001~011` |

## 11. 专项评估

| 维度 | 结论 |
|---|---|
| 租户隔离 | 强相关。`ownership.fields` 含租户边界；Govern 的旁路检测须按租户归属记录；Adopt 不得跨租户迁移 |
| Secret | 相关。Revocable 的"撤权"对象通常是目标侧凭证，撤销动作须走 Secret 引用而非明文；具体由实现选型 |
| 供应链 | 相关。`PROV-012` 的 Govern 模式涉及第三方 GitOps 工具，其镜像与版本须在 `PROV-005` 兼容矩阵内 |
| 权限 | 强相关。模式切换、Break-Glass、强制 Adopt 都是受治理动作，须经 Operation 并校验发起人权限 |
| 审计 | 强相关。旁路写入、覆盖率、fencing 实测证据、同步确认、超时转 unknown 都必须留证；`OP-006` 审计字段需扩展（实现任务承担） |
| 性能预算 | 0 常驻增量。旁路检测与覆盖率计算在既有 Read Model 投影中完成，不新增写路径事务 |
| 容量 | 不适用。本 change 不改变资源占用模型 |
| 升级 | 相关。既有 Provider 未声明 fencing 等级的，升级后按 `SingleOwner` 处理——行为收紧，需在升级说明中显式提示 |
| 回滚 | 相关。回滚后 fencing 判定回到"按声明"，可能放宽准入；回滚须同时关闭自动接管开关，不能只回滚规格 |
| 灾备 | 不适用。判据是语义约束，无独立数据面 |
| 可观测 | 强相关。fencing 等级、覆盖率、未覆盖清单、同步 `unknown` 数量必须可查可筛 |

## 12. ID 查册结论（本 change 的执行输入）

| 结论 | 证据 |
|---|---|
| `PROV-012` 可用 | `provider-conformance` 主规格现有 `PROV-001~010`，C02a 新增 `PROV-011`；全库 `PROV-012` 零命中 |
| `OP-013`、`OP-014` 可用 | `composition-operation` 主规格现有 `OP-001~009`，C04a 新增 `OP-010~012`；全库 `OP-013/014` 零命中 |
| `PROV-012` 与 `PROV-011` 分层依据 | `PROV-011` 原文限定为"在 Manifest 的 `ownership` 段中静态声明"与"注册被拒绝"，属注册期；运行期写入边界与切换序列无任何条款 |
| `OP-013` 与 `OP-008` 分层依据 | `OP-008` 原文限定为"Step Lease 获取分配 fencing generation"，管 HNB 内部 Worker；不覆盖目标侧外部写者 |
| `OP-014` 与 `OP-010` 分层依据 | `OP-010` 原文定义三维状态集合与可见性；未定义同步路径的成功条件与超时语义 |
| 规划编号对应 | `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md` §3.1 已为 C04 预留 `PROV-012`、`OP-013`；`OP-014` 为本 change 新增（原规划未覆盖同步判据），需同步回写规划 §3.1 |
