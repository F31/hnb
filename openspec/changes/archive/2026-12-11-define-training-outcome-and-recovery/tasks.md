# Tasks: define-training-outcome-and-recovery

## 1. 规格产出

- [x] 1.1 `AI-009` 训练产出登记为模型候选（ADDED，`ai-extension`），5 个 Scenario（成功登记不发布、来源缺失拒绝、重复登记幂等、登记失败不改判作业、中间 checkpoint 不入候选）。（AI-009）
- [x] 1.2 `JOB-004` 失败分类与恢复决定（ADDED，`ai-workload`），6 个 Scenario（不可重试不重启、未完成校验不得恢复、整组恢复非迁移单卡、预算耗尽转 Failed、抢占不占预算、恢复后验证不通过中止）。（JOB-004）
- [x] 1.3 `proposal.md`：两处空白（产出无来源、恢复无判据）的退化场景、非目标、退出判据。（—）
- [x] 1.4 `design.md`：D1~D7 取舍 + 风险表 + Open Questions。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`AI-009` ↔ `AI-010`**：确认对象定义只在 `AI-010`，本 change 只定义"自动登记路径与拒绝条件"；两侧互斥边界句均已写入，`AI-010` 正文未改。（AI-009、AI-010）
- [ ] 2.2 **`JOB-004` ↔ `JOB-002`**：确认分工成立——`JOB-002` 是 Provider **声明**（能力与失败分类能力），`JOB-004` 是平台**决定规则**（何时重启、何时失败）。两者不得互相改写。（JOB-004、JOB-002）
- [ ] 2.3 **`JOB-004` ↔ `JOB-003`**：确认 `Recovering` 是运行态取值、由控制器推进，本 change 不新增状态、不改状态机。（JOB-004、JOB-003）
- [ ] 2.4 **`JOB-004` ↔ `JOB-005`**：确认本 change 新增的"恢复起点与原因"只作为记录项，观测口径（goodput、恢复次数）仍归 `JOB-005`，不重复定义。（JOB-004、JOB-005）
- [ ] 2.5 **`JOB-004` ↔ `ACCEL-006`**：确认硬件回收与重配置引起的迁移走 `ACCEL-006` 的唯一 Owner 串行路径；本 change 只在"是否计入故障预算"上表态，不定义回收。（JOB-004、ACCEL-006）
- [ ] 2.6 **`AI-009` ↔ `AI-007`/`AI-011`**：确认登记携带的 `DatasetVersion` 引用固定版本（`AI-007`），血缘的"作业→产物"一跳由 `AI-011` 记录，本 change 不重定义血缘存储。（AI-009、AI-007、AI-011）
- [ ] 2.7 **`CheckpointRecord` 不悬空**：全文检索本 change 内所有"完整且校验通过"引用，确认每处均标注"字段与生命周期归 checkpoint 运行时（C14）"，无第二份定义。（JOB-004）
- [ ] 2.8 **`AI-008` 未涉及**：确认本 change 未出现缓存、分发、回源相关表述，避免与 C14 重叠。（—）

## 3. 反查与既有实现对照

- [ ] 3.1 核实 `pkg/core` 与 `cmd/` 是否存在产出登记、制品登记或 `ModelArtifact` 相关类型，确认 `AI-009` 是补齐而非覆盖。（AI-009）
- [ ] 3.2 核实现有作业控制器或 Provider 骨架中是否已有重试逻辑（固定次数/指数退避），确认 `JOB-004` 的"按代次计量"与之是否冲突；若既有实现是全局计数，须在实现任务中列为迁移项。（JOB-004）
- [ ] 3.3 核实 `app-market` catalog 中 Trainer 条目是否声明失败分类与 checkpoint 归属字段，确认 `JOB-002` 的声明段是否已具备承载位。（JOB-002、JOB-004）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-training-outcome-and-recovery --type change`。
- [x] 4.2 全库 ID 唯一性核查：`AI-009`、`JOB-004` 与主规格零冲突；两处均为既有 capability 追加，无新建 capability。
- [x] 4.3 新错误码零冲突核查：`MODEL_CANDIDATE_SOURCE_MISSING`、`JOB_CHECKPOINT_NOT_RESUMABLE`、`JOB_RECOVERY_BUDGET_EXHAUSTED`、`JOB_RESUME_VERIFICATION_FAILED`；不变性复用既有 `MODEL_REF_NOT_IMMUTABLE`，不新增近义码。（—）
- [ ] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 把 `AI-009` 标为已产出、§3.2 把 `JOB-004` 标为已闭合、§4.1 波次表、§4.4 命名映射新增 C11 行、§6 更新下一步、附录登记 C11。（—）
- [ ] 4.5 更新 C08 附录的"前向引用说明"：`AI-009` 已由本 change 定义，前向引用闭合。（AI-009）
- [ ] 4.6 记录 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [ ] 5.1 确认两个 delta 均为既有 capability 的 `ADDED`，**不含 `## Purpose`**（不得写入 `TBD` 占位，也不得覆盖既有 Purpose）。（—）
- [x] 5.2 确认 `ADDED` 落库位置：`AI-009` 会被追加到 `ai-extension` 末尾（`AI-010` 之后），`JOB-004` 会被追加到 `ai-workload` 末尾（`JOB-005` 之后）。归档后按 ID 升序把 `AI-009` 移到 `AI-010` 之前——**纯位置调整，零文字改动**，并在此记录。（—）
  - **已执行（2026-12-11 归档后）**：`ai-extension` 重排为 `AI-001~005, AI-009, AI-010`；`ai-workload` 重排为 `JOB-001~005`。重排前后按块做文本守恒断言（多重集相等）通过，Scenario 数逐条一致（`AI-009`=5、`AI-010`=5、`JOB-004`=6、`JOB-005`=3）。
- [x] 5.3 归档后确认 `AI-010` 的 Traceability 中 `AI-009` 已可 grep 到定义处，前向引用转为有效引用。（AI-009）
  - **已确认**：`grep "^### Requirement: \[AI-009\]" openspec/specs/` 命中 1 处。
