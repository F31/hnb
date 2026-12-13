# Tasks: define-durable-intent-handoff

> 本 change 为纯规格变更，无代码、无迁移。§2 的三项边界核对是本 change 的核心风险控制——三条新要求都紧邻既有要求，重复定义比遗漏更难发现。

## 1. 现状核对

- [x] 1.1 `OP-003~008` 语义核对：确认十态集合、Step 幂等、状态权威、fencing 的原文边界。
  - 实测：`OP-003` 为 Pending/PendingApproval/Queued/QueuedOffline/InProgress/Paused/Compensating/Succeeded/Failed/Cancelled 十态；`OP-004` 为「Operation Step SHALL 具备幂等键」（Step 级）；`OP-007` 含「陈旧消息尝试执行已结束 Operation」Scenario；`OP-008` 为单调 fencing generation。
- [x] 1.2 编号查册：`OP` 主规格最大 009，`OP-010/011/012` 可用；`OP-013` 属 C04，本 change 不占。
- [x] 1.3 缺口确认：`grep -E '幂等|handoff|交接' openspec/specs/composition-operation/spec.md` 无 API 级幂等与三维状态条款。

## 2. 边界核对（不重复既有要求）

- [ ] 2.1 `OP-010` 与 `OP-003` 边界：确认十态集合**逐字未改**，三维状态是正交事实层而非新状态机；确认「按路径限定 `Succeeded` 语义」被写成硬约束。（OP-010、OP-003）
- [ ] 2.2 `OP-011` 与 `OP-004` 分层：确认前者是 API 请求级（租户+目标+操作+摘要），后者是 Step 执行级（Step+attempt+fencing），二者无重叠；确认 delta 中显式声明「并存且分层」。（OP-011、OP-004）
- [ ] 2.3 `OP-012` 与 `OP-007` 分层：确认 `OP-007` 的陈旧 Step 命令与 `OP-012` 的「意图撤销后副作用」是两类问题，确认 delta 中显式声明并存关系。（OP-012、OP-007）
- [ ] 2.4 `OP-010` 与 `READ-001` 边界：确认三维状态的**定义**在 `OP-010`、投影的**工程约束**在 `READ-001`，二者不重复。（OP-010、READ-001）
- [ ] 2.5 `OP-012` 与 `PROV-011` 边界：确认「目标侧验证意图有效」引用 `PROV-011` 的所有权与 fencing 契约，不另建一套验证机制。（OP-012、PROV-011）

## 3. 规格评审

- [ ] 3.1 `OP-010` 评审：确认三维状态各自的权威来源明确、不可反向改写；确认「stale 不得报 Ready」可判定。（OP-010）
- [ ] 3.2 `OP-011` 评审：确认 `IDEMPOTENCY_KEY_REUSED_WITH_DIFFERENT_DIGEST` 为唯一拒绝码；确认「同事务持久化」的表述不绑定具体实现（outbox 或等价）。（OP-011）
- [ ] 3.3 `OP-012` 评审：确认「取消待确认」是一个可停留的状态而非过渡态；确认配额释放时机被明确为「对账后」而非「取消时」。（OP-012）
- [ ] 3.4 原因码一致性：确认 `OP-011`、`OP-012` 新增的原因码命名风格与既有 `OP_*`/`HA_*` 一致，无大小写或分隔符混用。（OP-011、OP-012）

## 4. 校验与对齐

- [ ] 4.1 运行 `openspec validate --all --strict`，确认 delta 结构合规、无孤儿引用。（OP-010~012）
- [ ] 4.2 下游可用性验证：以 C04（`OP-013`）、C09（`JOB-003`）的草案为样本，确认可直接引用 `OP-010`/`OP-011`，无需重复定义三维状态。（OP-010、OP-011）
- [ ] 4.3 兼容性回归检查：确认既有引用 `OP-003` 的 change（`production-platform-hardening`、`deliver-production-liteha-closure` 等）不因本 change 产生语义冲突——本 change 是纯新增，应无影响，但需在评审记录中留痕。（OP-003、OP-010）

## 5. 归档前置

- [ ] 5.1 评审记录归档：边界核对记录（2.1~2.5）、评审结论、兼容性回归结论存入 `evidence/`。（OP-010~012）
- [ ] 5.2 归档：`openspec archive define-durable-intent-handoff`，`OP-010~012` 合并进 `openspec/specs/composition-operation/spec.md`。（OP-010~012）

## 6. 不适用的验证项

| 项 | 结论 | 理由 |
|---|---|---|
| Schema/API 变更 | N/A | 不新增端点；三维状态字段与幂等摘要属 API 契约扩展，由实现 change 落地 |
| 数据库迁移 | N/A | 不新增表；tombstone 与派发表结构属实现任务 |
| 实现代码 | N/A | 无运行时组件 |
| 单元测试 | N/A | 无被测代码。评审以边界核对与 Scenario 覆盖检查代替 |
| 集成测试 | N/A | 同上 |
| 契约测试 | N/A | 不产生 Provider/Agent 契约 |
| E2E | N/A | 无可执行路径 |
| 部署物料 | N/A | 不改 `deploy/` |
| 回滚验证 | N/A | 回滚即还原 delta；注意实现阶段 tombstone 不可回滚删除（已在 design §9 记录） |
| 性能预算 | N/A | 0 常驻增量 |
| 灾备 | N/A | 不引入持久化数据 |
