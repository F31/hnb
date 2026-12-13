# Tasks: define-dataset-and-lineage-contracts

## 1. 规格产出

- [x] 1.1 新建 `data-asset-governance` capability delta，含 `## Purpose`（明确不含缓存、checkpoint、卷、模型发布）。（—）
- [x] 1.2 `AI-007` Dataset 不可变版本、版本固定与删除保护，5 个 Scenario（不可变、未固定版本被拒、删除在用版本、外部只登记、凭证不入明文）。（AI-007）
- [x] 1.3 `AI-011` 血缘记录与开放交换，4 个 Scenario（模型反查数据集、交换失败不丢记录、反查消费方、上游删除仍可溯）。（AI-011）
- [x] 1.4 `proposal.md`：三处缺失判定、非目标、退出判据、能力归属偏差声明。（—）
- [x] 1.5 `design.md`：D1~D6 取舍 + 风险表 + Open Questions。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`AI-007` ↔ `JOB-001`**：确认不冲突——`JOB-001` 管"是否必须引用数据集"（默认否），`AI-007` 管"引用时必须固定版本"，两者正交。（AI-007、JOB-001）
- [ ] 2.2 **`AI-007` ↔ `STO-001~006`**：确认 Dataset 与卷/StorageClass 是"可引用"而非"等同"，`workload-storage-control-plane` 未被本 change 改写。（AI-007、STO-001）
- [ ] 2.3 **`AI-011` ↔ `AI-010`**：确认血缘对象集合与四对象一致，未新增模型对象，也未把 `ModelEvaluation` 悄悄纳入。（AI-011、AI-010）
- [ ] 2.4 **`AI-011` ↔ `READ-001`**：确认血缘是事务量而非高频遥测，未违反"高频不入投影"。（AI-011、READ-001）
- [ ] 2.5 **`AI-007` ↔ `COMPUTE-001`**：确认 Dataset 的租户/项目归属复用统一模型，未另造归属体系。（AI-007、COMPUTE-001）
- [ ] 2.6 **能力归属偏差已登记**：规划 §3.1 两行已改、§5 已记偏差、§4.4 已加命名映射；确认三处一致。（—）

## 3. 反查与既有实现对照

- [ ] 3.1 全库核实 `dataset` 相关类型与字段是否真为 0 命中（含 `Dataset`、`datasetRefs`、`DataAsset`、`Artifact` 命名），避免"以为空白其实有壳"。（AI-007）
- [ ] 3.2 核实 `pkg/core` 的 Artifact/Image 类型与 `AI-011` 要求的"镜像与代码版本"是否可对上；若需补充字段，记录为实现任务而非改规格。（AI-011）
- [ ] 3.3 核实是否存在任何血缘/审计链路可复用（如 `OP-006` 审计证据链），确认 `LineageRecord` 不与审计事件重复建账。（AI-011）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-dataset-and-lineage-contracts --type change`。
- [x] 4.2 全库 ID 唯一性核查：`AI-007`/`AI-011` 零命中；`data-asset-governance` 目录不存在；`DATASET_VERSION_IN_USE`、`DATASET_VERSION_REQUIRED` 未与既有错误码冲突。
- [ ] 4.3 回写规划：§3.1 两行 capability 列改为 `data-asset-governance`、§3.2 新增 `data-asset-governance` 行（含 `AI-008` 归属 C14）、§4.1 波次、§4.4 命名映射 C10 行、§5 偏差记录新增一条、§6 下一步、附录登记 C10。（—）
- [ ] 4.4 记录 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置

- [ ] 5.1 确认 `data-asset-governance` delta 的 `## Purpose` 非占位（归档会写入 `TBD - created by archiving change ...`）。（—）
- [ ] 5.2 确认 `ai-extension` 主规格未被本 change 触碰（本 change 无 MODIFIED delta），归档只新建 capability 目录。（—）
