# Tasks: harden-capability-pack-runtime

> 本 change 为纯规格变更，无代码、无迁移。§2 的边界核对是核心风险控制——`PACK-009` 紧邻 `PROV-002`，`PACK-008` 紧邻 `PACK-005`，`PACK-007` 紧邻 `PACK-002` 的"资源预算"字段，三对都容易写成"换个说法重述一遍"。

## 1. 现状核对

- [x] 1.1 `PACK-001~006` 语义核对（读已归档主规格）：确认三对象、Release 清单、预检、Disable 三阶段、故障隔离各自边界。
  - 实测：`extension-runtime/spec.md` 现有 5 条；`PACK-002` 的清单含"资源预算"但无口径要求；`PACK-005` 为 Disable/Uninstall，无休眠语义；`PACK-006` 为故障隔离，无宿主准入。
- [x] 1.2 `PROV-002` 语义核对：原文为"T1 及以上外部 Provider SHOULD 独立进程或容器运行；Provider 故障 SHALL 不导致 HNB Core 崩溃或阻塞无关领域 Operation"——管崩溃影响面，不管宿主准入。
- [x] 1.3 编号查册：`extension-runtime` 现有 `PACK-001/002/004/005/006`；全库 `PACK-003/007/008/009` 零命中。
- [x] 1.4 缺口确认：`grep -E 'executionMode|trustClass|idlePolicy|休眠|宿主' openspec/specs/extension-runtime/spec.md` 仅 `PACK-001` 出现 `enableState`，无形态声明字段、无休眠、无宿主约束。

## 2. 边界核对（不重复既有要求）

- [ ] 2.1 `PACK-003` 与 `PACK-001` 边界：确认前者管"有哪些形态、按什么条件选"，后者管"三对象分离与 install/enable 双状态"；确认 `PACK-003` 未重述三对象。（PACK-003、PACK-001）
- [ ] 2.2 `PACK-007` 与 `PACK-002` 边界：`PACK-002` 只要求 Release 清单"存在"资源预算，本要求规定常驻/峰值双口径与声明不全的后果。确认未重复清单项。（PACK-007、PACK-002）
- [ ] 2.3 `PACK-008` 与 `PACK-005` 边界：前者管"空闲可停 + 恢复对账"，后者管"Disable 三阶段 + Uninstall 残留"。确认 delta 中显式写出分工句。（PACK-008、PACK-005）
- [ ] 2.4 `PACK-009` 与 `PROV-002` 边界：前者管宿主共处准入与同宿主越界判定，后者管进程崩溃影响面。确认 delta 中显式写出分工句。（PACK-009、PROV-002）
- [ ] 2.5 `PACK-007` 的 `ownedResources` 与 `PROV-011` 边界：确认本要求只做"一致性校验并复用 `OWNER_CONFLICT`"，不另建所有权模型。（PACK-007、PROV-011）
- [ ] 2.6 `PACK-008` 的事件排队与 `READ-001` 边界：确认事件持久化属实现，规格只要求"不丢失 + 恢复重放"，投影的 stale 语义引用 `READ-001` 不重复定义。（PACK-008、READ-001）

## 3. 规格评审

- [ ] 3.1 `PACK-003` 评审：确认六形态互斥且穷尽；确认"形态不得按资源余量推断"可判定（即声明缺失时的处置明确）。（PACK-003）
- [ ] 3.2 `PACK-007` 评审：确认"声明不完整"的处置是"可运行、不可决策 + 投影标注"而非拒绝安装，理由在 design §4 有据。（PACK-007）
- [ ] 3.3 `PACK-007` 缺省值评审：确认 `trustClass` 缺省 `high`、`requiredForLiveWorkloads` 缺省 `true` 是 fail-closed 方向，且两者缺省值不出现在 delta 正文与 design 中自相矛盾。（PACK-007）
- [ ] 3.4 `PACK-008` 评审：确认四项阻塞条件全部可枚举、可查询，无"综合判断"表述；确认 `PACK_SLEEP_BLOCKED` 必须附阻塞清单而非仅返回布尔。（PACK-008）
- [ ] 3.5 `PACK-009` 评审：确认"共享地址空间不是安全隔离"被写成约束而非说明；确认 `.so` 与 WASM/WASI 的表述一致——前者禁止，后者"不声明为受支持"。（PACK-009）
- [ ] 3.6 原因码一致性：确认新增 `PACK_BUDGET_INCOMPLETE`、`PACK_SLEEP_BLOCKED` 与既有 `PACK_KERNEL_INCOMPATIBLE`、`PACK_DEPENDENCY_UNSATISFIED` 命名风格一致。（PACK-007、PACK-008）

## 4. 校验与对齐

- [ ] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate harden-capability-pack-runtime --type change` 与 `validate --all`，确认结构合规、无孤儿引用。（PACK-003、PACK-007、PACK-008、PACK-009）
- [ ] 4.2 下游可用性验证：以 C05（`PACK-010~012` Composer）的草案为样本，确认可直接引用 `PACK-007` 的双口径预算做常驻成本排序，无需另立预算模型。（PACK-007）
- [ ] 4.3 上游一致性检查：确认 `KERNEL-023` 负清单的"新增内核依赖须提交例外说明"与本 change 的"静态可信模块须编译期审查"可对接，不留悬空引用。（PACK-003）
- [ ] 4.4 兼容性回归检查：确认既有引用 `PACK-001/002/004/005/006` 的 change（已归档 C02a）不因本 change 产生语义冲突——本 change 为纯新增，应无影响，但需在评审记录中留痕。（PACK-001~006）

## 5. 规划回写

- [x] 5.1 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§4.1 波次表把 C02 标为已产出、§6 更新下一步、附录登记 C02。（—）
  - 已回写：§4.1 W2 行改为「C04 ✅ 已归档、C02 ✅ 已产出待评审」；§6 下一步第 1 条标注已产出；附录新增 C02 段。

## 6. 归档前置

- [ ] 6.1 人工确认三项硬检查：`MODIFIED` 标题逐字一致（本 change 无 MODIFIED，N/A）、未丢原 Scenario（N/A）、新建 capability 的 `## Purpose`（本 change 不新建 capability，N/A）。（—）
- [ ] 6.2 归档：`npx -y @fission-ai/openspec@2.3.0 archive harden-capability-pack-runtime -y`，四条合并进 `openspec/specs/extension-runtime/spec.md`。（PACK-003、PACK-007、PACK-008、PACK-009）

## 7. 不适用的验证项

| 项 | 结论 | 理由 |
|---|---|---|
| Schema/API 变更 | N/A | 不新增端点；`sleepBlockers[]`、`hostId` 等字段属实现 change 的 API 契约扩展 |
| 数据库迁移 | N/A | 不新增表；休眠事件队列的持久化属实现任务 |
| 实现代码 | N/A | 无运行时组件 |
| 单元测试 | N/A | 无被测代码。评审以边界核对与 Scenario 覆盖检查代替 |
| 集成测试 | N/A | 同上 |
| 契约测试 | N/A | 不产生新的 Provider 契约；`PACK-009` 是对既有扩展声明字段的语义收紧，Conformance 用例由 C06a/C12 承担 |
| E2E | N/A | 无可执行路径。宿主合并与休眠恢复的演练在实现 change 中执行 |
| 部署物料 | N/A | 不改 `deploy/`、不动镜像 |
| 回滚验证 | 相关（仅语义） | 回滚会放宽宿主共处与休眠资格，须同时关闭自动休眠开关；已在 design §11 记录 |
| 性能预算 | N/A | 0 常驻增量；本 change 方向是减少常驻 |
| 灾备 | N/A | 不引入持久化数据（事件队列由实现承担） |
