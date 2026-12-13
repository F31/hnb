# Tasks: define-model-serving-contract

## 1. 规格产出

- [x] 1.1 `ai-extension` delta：MODIFIED `AI-002`（标题与既有 Scenario 逐字保留，正文补三条约束与边界句）。（AI-002）
- [x] 1.2 `ai-extension` delta：ADDED `AI-010`（四对象分离、单向引用链、撤回不静默停服），5 个 Scenario。（AI-010）
- [x] 1.3 新建 `model-serving` capability delta，含 `## Purpose`（明确不含模型制作与发布审批）。（SERV-001）
- [x] 1.4 `SERV-001`~`SERV-006`：6 条 Requirement、12 个 Scenario、Traceability 全部指向 V5.3 §9.5 与既有上游 ID。（SERV-001~006）
- [x] 1.5 `proposal.md`：局限、三处硬缺陷、非目标与退出判据。（—）
- [x] 1.6 `design.md`：D1~D6 六个取舍 + 风险表 + Open Questions。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`AI-002` ↔ `AI-010` 互斥性**：核对 `AI-002` 正文不含评审/审批/签名/撤回，`AI-010` 不含八对象清单重列。任一侧越界即视为边界失效。（AI-002、AI-010）
- [ ] 2.2 **`SERV-001` ↔ `AI-010`**：确认"不以训练作业为前置"不等于"不需要 Release"——前者解除训练依赖，后者仍要求发布记录，二者不冲突。（SERV-001、AI-010）
- [ ] 2.3 **`SERV-003` ↔ `OP-010`**：确认 ModelService 变更走新代次时，三维状态（意图/交接/运行）沿用 `OP-010`，本 change 不另立状态模型。（SERV-003、OP-010）
- [ ] 2.4 **`SERV-004` ↔ `AI-003`**：确认限流/认证/审计语义只有 `AI-003` 一处定义，`SERV-004` 仅规定归属。（SERV-004、AI-003）
- [ ] 2.5 **`SERV-005`/`SERV-006` ↔ `READ-001`**：确认高频指标入时序、Read Model 只存摘要的口径未被本条放宽。（SERV-005、SERV-006、READ-001）
- [ ] 2.6 **`SERV-002` ↔ `PROV-011`**：确认 ServingProvider 的能力声明与 `PROV-011` 的 `ownership` 声明是两件事（前者声明"能做什么"，后者声明"能写哪些字段"），不得合并。（SERV-002、PROV-011）
- [ ] 2.7 **`SERV-001` ↔ `COMPUTE-001`**：确认 ModelService 复用统一租户/配额/审计，未另造资源归属。（SERV-001、COMPUTE-001）

## 3. 反查与既有实现对照

- [ ] 3.1 核实仓库中 `ModelArtifact`、`ModelService` 的实际字段与状态，确认是否存在"以 `ModelArtifact` 状态表达可服务"的既有实现（若存在，须在实现阶段映射为独立 Release，不得保留双轨）。（AI-010）
- [ ] 3.2 核实 `app-market` catalog 是否已有 serving 相关组件条目（如 KServe），确认 Provider 声明能力能否落到既有 catalog 结构，不新增目录层。（SERV-002）
- [ ] 3.3 核实 `pkg/core` 是否有与 `ModelRelease` 语义相近的既有类型，避免实现期新造概念。（AI-010）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-model-serving-contract --type change`，确认结构合规、无孤儿引用。
- [x] 4.2 全库 ID 唯一性核查：`AI-002`、`AI-010`、`SERV-001~006` 与主规格零冲突；新建 `model-serving` 目录不存在同 ID。
- [ ] 4.3 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 确认 `AI-002`/`AI-010` 行、§3.2 新增 `model-serving` 行、§4.1 波次表把 C08 标为已产出、§6 更新下一步、附录登记 C08。（—）
- [ ] 4.4 记录 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置

- [ ] 5.1 确认 `model-serving` delta 的 `## Purpose` 非占位（归档会写入 `TBD - created by archiving change ...`，必须避免）。（—）
- [ ] 5.2 确认 `AI-002` 的 MODIFIED 未丢原 Scenario「发布外部模型引用」，且原 Traceability（`AI-RUN-01~03`、`AI-GOV-01`）合并保留。（AI-002）
