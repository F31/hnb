# Tasks: define-ai-workload-contract

## 1. 规格产出

- [x] 1.1 新建 `ai-workload` capability delta，含 `## Purpose`（明确不含 `JOB-004`、Dataset、登记路径与调度）。（—）
- [x] 1.2 `JOB-001` AIJob 与任务类型，4 个 Scenario（无数据集、模板强制、批量不绕配额、专有字段经 runtimeConfig）。（JOB-001）
- [x] 1.3 `JOB-002` TrainingProvider 声明与适配边界，3 个 Scenario（多机拒绝、缺维度拒绝、原生能力透传）。（JOB-002）
- [x] 1.4 `JOB-003` 提交与运行态分离，4 个 Scenario（Provider 不可用仍受理、断连 unknown、取消≠退出、幂等不重复）。（JOB-003）
- [x] 1.5 `JOB-005` 作业可观测与 goodput，3 个 Scenario（利用率/goodput 背离、恢复次数、高频不入投影）。（JOB-005）
- [x] 1.6 `proposal.md`：空白读数、三处结构缺口、非目标、退出判据。（—）
- [x] 1.7 `design.md`：D1~D6 取舍 + 风险表 + Open Questions。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`JOB-003` ↔ `OP-010`**：确认本 change 未新增状态取值，`Queued`~`Failed` 全部属运行态，Operation 状态不推进作业阶段。（JOB-003、OP-010）
- [ ] 2.2 **`JOB-003` ↔ `OP-012`**：确认取消后的迟到消息不会复活已终止作业，本 change 不重复定义防复活判据。（JOB-003、OP-012）
- [ ] 2.3 **`JOB-002` ↔ `PACK-007`**：确认严格度差异成立——`PACK-007` 允许"装了但受限"，`JOB-002` 拒绝"依赖缺失维度的作业"。两处口径不得互相覆盖。（JOB-002、PACK-007）
- [ ] 2.4 **`JOB-002` ↔ `PROV-011`**：确认 Provider 的"能力声明"（能做什么）与 `ownership`（能写哪些字段）是两个独立声明段，不得合并。（JOB-002、PROV-011）
- [ ] 2.5 **`JOB-001` ↔ `COMPUTE-001`**：确认 AIJob 复用统一租户/配额/审计/成本归属，未另造资源路径。（JOB-001、COMPUTE-001）
- [ ] 2.6 **`JOB-005` ↔ `READ-001`**：确认高频指标入时序、Read Model 只存摘要的口径未被本条放宽。（JOB-005、READ-001）
- [ ] 2.7 **`JOB-004` 缺席无悬空**：全文检索本 capability 内是否出现依赖失败分类或 checkpoint 恢复判据的表述；若有，须改为显式标注归属 C11/C14。（—）

## 3. 反查与既有实现对照

- [ ] 3.1 核实 `pkg/core` 与 `cmd/` 是否存在任何作业相关类型（含 `BatchJob`、`Workload`、`Job` 命名），确认新建 `ai-workload` 不覆盖既有概念。（JOB-001）
- [ ] 3.2 核实 Provider 注册机制（`PROV-001` Manifest）是否可承载 `JOB-002` 的十二项声明；若是扩展既有段而非新建注册表，须在实现任务中显式记录该选择。（JOB-002）
- [ ] 3.3 核实 `app-market` catalog 是否有 Trainer / JobSet / MPI Operator / KubeRay 条目，确认"优先参考适配 Trainer V2"是否与既有 catalog 一致。（JOB-002）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-ai-workload-contract --type change`。
- [x] 4.2 全库 ID 唯一性核查：`JOB-001/002/003/005` 与主规格零冲突；`ai-workload` 目录不存在。
- [ ] 4.3 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.2 新增 `ai-workload` 行（标注 `JOB-004` 归 C11/C14）、§4.1 波次表把 C09 标为已产出、§6 更新下一步、附录登记 C09。（—）
- [ ] 4.4 记录 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置

- [ ] 5.1 确认 `ai-workload` delta 的 `## Purpose` 非占位（归档会写入 `TBD - created by archiving change ...`）。（—）
- [ ] 5.2 确认 `JOB-*` 编号连续性与缺口已登记：`JOB-004` 空缺属**规划内缺口**，须在 `ai-workload` Purpose 与规划 §3.2 双处标注，避免被误读为漏写。（—）
