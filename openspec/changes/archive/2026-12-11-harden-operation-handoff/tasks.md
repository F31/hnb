# Tasks: harden-operation-handoff

> 本 change 为纯规格变更，无代码、无迁移。§2 的边界核对是核心风险控制——`PROV-012` 紧邻 `PROV-011`，`OP-013` 紧邻 `OP-008`，`OP-014` 紧邻 `OP-010`，三对都容易出现"换个说法重写一遍"的假增量。

## 1. 现状核对

- [x] 1.1 `PROV-001~011` 语义核对：确认 `PROV-011` 已定义 `ownership` 段的**声明**、`OWNER_CONFLICT`、四模式枚举、Adopt 的 fencing 门禁；确认运行期写入边界与切换序列无条款。
  - 实测：`PROV-011` 第 6 段为模式枚举（各一句），第 8 段为冲突处理，第 10 段为 Adopt 门禁与"中心 CAS/`resourceVersion`/SSA/Lease 不算证据"。无覆盖率、无 Break-Glass、无切换序列。
- [x] 1.2 `OP-001~012` 语义核对：确认 `OP-008` 是 Step Lease 级 fencing generation；`OP-010` 是三维状态定义；两者均未覆盖"目标侧跨系统写者"与"同步交接成功判据"。
- [x] 1.3 编号查册：`PROV` 主规格最大 010、C02a 新增 011，`PROV-012` 可用；`OP` 主规格最大 009、C04a 新增 010~012，`OP-013/014` 可用。
- [x] 1.4 缺口确认：`grep -E 'Govern|覆盖率|Break-Glass|Enforced|Revocable|同步交接' openspec/specs/` 在 `provider-conformance`、`composition-operation` 中零命中。

## 2. 边界核对（不重复既有要求）

- [ ] 2.1 `PROV-012` 与 `PROV-011` 边界：确认前者管**运行期**写入边界、证据要求与切换序列，后者管**注册期**声明与冲突判定；确认 delta 中显式写出分工句。（PROV-012、PROV-011）
- [ ] 2.2 `PROV-012` 的 Adopt 段与 `PROV-011` 的 Adopt 段边界：`PROV-011` 只规定"必须有 fencing 否则拒绝"，`PROV-012` 规定"迁移必须串行、幂等、失败回退"，确认二者不互相复述。（PROV-012、PROV-011）
- [ ] 2.3 `OP-013` 与 `OP-008` 分层：确认 `OP-008` 的 fencing generation 作用于 HNB 内部 Worker/Step Lease，`OP-013` 作用于目标侧外部写者；确认 delta 中显式声明分工。（OP-013、OP-008）
- [ ] 2.4 `OP-013` 与 `PROV-011` 的 fencing 段边界：`PROV-011` 只要求 Provider 声明等级并据此做 Adopt 门禁；`OP-013` 定义等级如何**实测得出**、各级允许什么动作、失联与配额释放规则。确认无重复定义。（OP-013、PROV-011）
- [ ] 2.5 `OP-014` 与 `OP-010` 分层：确认 `OP-010` 定义状态集合与可见性，`OP-014` 定义同步路径的完成判据与超时语义；确认 `OP-014` 不改任何状态集合。（OP-014、OP-010）
- [ ] 2.6 `OP-014` 与 `OP-012` 边界：确认 `OP-012` 管"取消后迟到消息不复活"，`OP-014` 管"超时重试不新建第二个对象"，两者都是防重复建对象但触发条件不同，需在评审中确认未合并。（OP-014、OP-012）

## 3. 规格评审

- [ ] 3.1 `PROV-012` 评审：确认四模式的"必报证据"列可验收（覆盖率、未覆盖清单、旁路证据、Break-Glass 审计）；确认"模式不是成熟度等级"这句被保留，避免被读成 L1/L2/L3。（PROV-012）
- [ ] 3.2 `PROV-012` 切换序列评审：确认 `OWNER_MODE_CONFLICT` 同时用于"声明两种模式"与"跨级切换"两处是**有意复用**，并在评审记录中写明理由（运维处置一致）。（PROV-012）
- [ ] 3.3 `OP-013` 评审：确认三级判据互斥且穷尽——不存在"部分对象可 fencing"的第四种情形；确认"未验证按 `SingleOwner`"是 fail-closed 而非默认放行。（OP-013）
- [ ] 3.4 `OP-013` 证据负清单评审：确认 `中心 CAS / resourceVersion / SSA / 仅持 Lease` 四项与 `PROV-011` 第 10 段措辞一致，不出现两种表述。（OP-013、PROV-011）
- [ ] 3.5 `OP-014` 评审：确认"同步属性必须显式标注、不得启发式推断"可判定；确认超时**不设错误码**是刻意设计，并在 delta 或 design 中给出理由。（OP-014）
- [ ] 3.6 原因码一致性：确认新增 `OWNER_MODE_CONFLICT`、`FENCING_LEVEL_UNVERIFIED` 与既有 `OWNER_CONFLICT`、`OWNER_FENCING_UNSUPPORTED` 命名风格一致（大写下划线、`OWNER_`/`FENCING_` 前缀不混用）。（PROV-012、OP-013）

## 4. 校验与对齐

- [x] 4.1 运行 `openspec validate --all --strict`，确认 delta 结构合规、无孤儿引用。（PROV-012、OP-013、OP-014）
  - 实测（`@fission-ai/openspec@2.3.0`）：本 change `validate harden-operation-handoff --type change` → **valid**；`--all --strict` 全库 32 passed / 10 failed，**0 个 ERROR**，10 项失败全部是「Requirement 正文 >500 字符」的 WARNING 被 strict 升级（全库共 31 条该类警告：本批 5 个 change 11 条、既有 change 1 条、主规格 19 条）。归档门禁未转绿，原因与处置见规划 §5.4。
- [ ] 4.2 下游可用性验证：以 C06（`AI-006` 设备 Owner）、C07（`SCHED-*` 冲突防护）、C21（`PUPG-007` 平台金丝雀）的草案为样本，确认可直接引用 `OP-013`/`OP-014`，无需再定义"什么算接管成功"。（OP-013、OP-014）
- [ ] 4.3 上游一致性检查：确认 `PROV-011` 中"目标侧 fencing 能力等级"的引用在 `OP-013` 有对应定义，不留下悬空引用。（PROV-011、OP-013）
- [ ] 4.4 兼容性回归检查：确认既有引用 `PROV-011`、`OP-008`、`OP-010` 的 change 不因本 change 产生语义冲突——本 change 为纯新增，应无影响，但需在评审记录中留痕。（PROV-011、OP-008、OP-010）

## 5. 规划回写

- [x] 5.1 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md` §3.1：C04 行补 `OP-014`；§3.2 无需变更（本 change 不新增 capability）。（OP-014）
  - 已回写：§3.1 第 45 行新增 `OP-014` 行并注明"本规划初版遗漏"；§6 补第 4 条说明 C04 属 W2 第一块；附录新增 C04 段。
- [x] 5.2 回写 §5.3 缺口表：新增一行 `HNB53-R09`（Agent 离线授权防回滚水位与可信租约）——本 change 明确不含，需独立 change 承载。（—）
  - 已回写：§5.3 第 156 行新增 `HNB53-R09` 行，建议 C25 `harden-offline-authorization`；并新增 §5.4 记录归档门禁实测读数与待决策方案。

## 6. 归档前置

- [ ] 6.1 评审记录归档：边界核对记录（2.1~2.6）、评审结论、兼容性回归结论存入 `evidence/`。（PROV-012、OP-013、OP-014）
- [ ] 6.2 归档：`openspec archive harden-operation-handoff`，`PROV-012` 合并进 `openspec/specs/provider-conformance/spec.md`，`OP-013`/`OP-014` 合并进 `openspec/specs/composition-operation/spec.md`。（PROV-012、OP-013、OP-014）

## 7. 不适用的验证项

| 项 | 结论 | 理由 |
|---|---|---|
| Schema/API 变更 | N/A | 不新增端点；`target.fencingLevel` 等字段属实现 change 的 API 契约扩展 |
| 数据库迁移 | N/A | 不新增表；fencing 实测记录与覆盖率投影属实现任务 |
| 实现代码 | N/A | 无运行时组件 |
| 单元测试 | N/A | 无被测代码。评审以边界核对与 Scenario 覆盖检查代替 |
| 集成测试 | N/A | 同上 |
| 契约测试 | N/A | 不产生新的 Provider 契约；`PROV-012` 是对 `PROV-011` 契约的语义收紧，Conformance 用例由 C06a/C12 承担 |
| E2E | N/A | 无可执行路径。fencing 三级的目标侧验证矩阵在 C12 认证 change 中执行 |
| 部署物料 | N/A | 不改 `deploy/` |
| 回滚验证 | 相关（仅语义） | 回滚会放宽 fencing 准入，须同时关闭自动接管开关；已在 design §11 记录 |
| 性能预算 | N/A | 0 常驻增量 |
| 灾备 | N/A | 不引入持久化数据 |
