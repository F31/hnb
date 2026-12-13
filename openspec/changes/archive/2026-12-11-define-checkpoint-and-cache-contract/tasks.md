# Tasks: define-checkpoint-and-cache-contract

## 1. 规格产出

- [x] 1.1 新建 `checkpoint-recovery` capability delta，含 `## Purpose`（明确不含失败分类、Dataset 治理、缓存、加速器回收与权重缓存）。（—）
- [x] 1.2 `CKPT-001` CheckpointRecord 与原子发布，5 个 Scenario（清单缺失判失败、整体校验和不替代分片核对、快照不得登记、包含性未声明不得恢复、校验失败产生新记录）。（CKPT-001）
- [x] 1.3 `CKPT-002` 恢复兼容性、保留与过期，4 个 Scenario（并行度变化不可恢复、不得删最后一个可恢复版本、过期不移除血缘、无演练证据≠通过）。（CKPT-002）
- [x] 1.4 `AI-008` 缓存与分发 Runtime（ADDED，`data-asset-governance`），4 个 Scenario（陈旧命中按未命中、跨版本不混合、源站不可用降级、预热走 Operation 而逐块加载不走）。（AI-008）
- [x] 1.5 `proposal.md` + `design.md`：D1~D7 取舍、风险表、Open Questions。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`CKPT-001` ↔ `JOB-004`**：确认 `JOB-004` 的三处"complete 且校验通过"现均可在本条找到定义，且本 change **未修改** `JOB-004` 正文（引用闭合而非改写）。（CKPT-001、JOB-004）
- [ ] 2.2 **`CKPT-002` ↔ `JOB-004` 错误码复用**：确认不兼容判定复用既有 `JOB_CHECKPOINT_NOT_RESUMABLE`，**未新造** `CKPT_*_NOT_RESUMABLE` 近义码。（CKPT-002、JOB-004）
- [ ] 2.3 **`CKPT-002` 代次判定**：确认"运行代次"是**记录维度**、不是阻断维度——代次不同不得单独构成不兼容，否则故障恢复（必然跨代次）会被自身判据锁死。（CKPT-002、JOB-004）
- [ ] 2.4 **`CKPT-001` ↔ `STO-001`**：确认"存储快照不得登记为 checkpoint"与卷快照能力不冲突——快照仍可存在，只是不得冒充训练一致性 checkpoint。（CKPT-001、STO-001）
- [ ] 2.5 **`CKPT-002` ↔ `AI-011`**：确认墓碑语义一致——`expired` 保留元数据、`deleted` 才移除内容，血缘正查/反查均不受清理影响。（CKPT-002、AI-011）
- [ ] 2.6 **`AI-008` ↔ `AI-007`**：确认对象边界——`AI-007` 定义 `Dataset`/`DatasetVersion`，`AI-008` 只定义 Runtime 与其一致性；缓存条目绑定的校验和来源是 `DatasetVersion`，不得在本条重定义。（AI-008、AI-007）
- [ ] 2.7 **`AI-008` ↔ `KERNEL-002`/`P1-WRITE-004`**：确认"预热走 Operation、逐块加载与淘汰不走"落在四类执行路径框架内，未新增第五条路径。（AI-008、KERNEL-002）
- [ ] 2.8 **`CKPT-002` ↔ `ACCEL-006`**：确认加速器回收时的 checkpoint 保留由 `ACCEL-006` 的宽限期约束，本 change 只声明"最后一个可恢复版本不得自动删除"，不定义回收时序。（CKPT-002、ACCEL-006）

## 3. 反查与既有实现对照

- [ ] 3.1 核实 `pkg/core` 与 `cmd/` 是否存在 checkpoint 相关类型或字段（含 `Snapshot`、`Checkpoint`、`Resume` 命名），确认新建 capability 不覆盖既有概念。（CKPT-001）
- [ ] 3.2 核实存储侧是否已有快照能力（`STO-*`、CSI `VolumeSnapshot`），确认"快照不得登记为 checkpoint"有可实施的判定点，而非仅一句要求。（CKPT-001、STO-001）
- [ ] 3.3 核实 `app-market` catalog 是否已有缓存类条目（Fluid/JuiceFS/Alluxio），确认 `AI-008` 的四类模式与既有 catalog 不冲突。（AI-008）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-checkpoint-and-cache-contract --type change`。
- [x] 4.2 全库 ID 唯一性核查：`AI-008`、`CKPT-001/002` 主规格与其余 change 零命中。
- [x] 4.3 新错误码零冲突核查：`CKPT_PARTS_INCOMPLETE`、`CKPT_INCLUSION_UNDECLARED`、`CKPT_SNAPSHOT_NOT_CHECKPOINT`、`CKPT_LAST_RESUMABLE_DELETE_DENIED`、`CACHE_CONTENT_MISMATCH`、`CACHE_SOURCE_UNAVAILABLE`；不兼容复用 `JOB_CHECKPOINT_NOT_RESUMABLE`。（—）
- [ ] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 把 `AI-008` 标为已产出、§3.2 新增 `checkpoint-recovery` 行、**新增 §5.6 规划补白**（checkpoint 原本无 capability 归属）、§4.1 波次、§4.4 命名映射新增 C14 行、§6、附录登记 C14。（—）
- [ ] 4.5 记录 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [x] 5.1 确认 `checkpoint-recovery` delta 的 `## Purpose` 非占位；`data-asset-governance` delta **不含** `## Purpose`（既有 capability，不得覆盖既有 Purpose）。（—）
  - **已确认（归档后）**：`openspec/specs/checkpoint-recovery/spec.md` 的 Purpose 为实写且带"不定义什么"的边界句；`data-asset-governance` 的 Purpose 保持 C10 立的那份未被覆盖；全库 `TBD - created by archiving change` 占位 **0 处**。
- [x] 5.2 归档后确认 `AI-008` 落在 `data-asset-governance` 末尾（`AI-011` 之后），按 ID 升序移回 `AI-007`/`AI-011` 之间的正确位置——**纯位置调整、零文字改动**。（—）
  - **已执行**：归档后顺序为 `AI-007, AI-011, AI-008`，重排为 `AI-007, AI-008, AI-011`。按块做文本守恒断言（排序后字符串多重集相等）通过；Scenario 数逐条一致（`AI-007`=5、`AI-008`=4、`AI-011`=4）。
