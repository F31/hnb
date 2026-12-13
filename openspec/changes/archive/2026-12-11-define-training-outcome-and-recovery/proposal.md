# define-training-outcome-and-recovery

- **Change ID**: `define-training-outcome-and-recovery`（规划编号 C11）
- **Tier**: T1（训练产出的登记契约与恢复判据；不新增常驻组件）
- **影响平面**: AI Extension Plane（训练作业出口）
- **受影响 specs**:
  - `ai-extension`（+ADDED `AI-009` 训练产出登记为模型候选）
  - `ai-workload`（+ADDED `JOB-004` 失败分类与恢复决定）
- **依赖 change**:
  - `define-ai-workload-contract`（C09，已归档）——`JOB-003` 已把提交与运行态分离，`JOB-005` 已定观测口径。本 change 补的是"运行态进入终态之后发生什么"，不重复状态模型。
  - `define-dataset-and-lineage-contracts`（C10，已归档）——`AI-007` 的不可变 `DatasetVersion` 与 `AI-011` 的血缘记录，是训练产出可回溯来源的前置。
  - `define-model-serving-contract`（C08，已归档）——`AI-010` 已规定 `ModelArtifact` 登记不自动发布。`AI-009` 只定义**自动登记路径**，不重定义对象。
  - `harden-operation-handoff`（C04，已归档）——`OP-013` 的 fencing 分级与 `OP-014` 的同步强交接，是作业 `Recovering` 状态不回滚的前提。
- **迁移影响**: 纯规格新增。`AI-009` 与 `JOB-004` 在主规格零占用；两者均为既有 capability 的追加，不新建 capability。
- **回滚策略**: 纯规格变更。回滚即删除本 change。

## Why

C09 把作业对象、Provider 声明、提交与运行态分离、观测口径都定死了，但**作业走到终态之后的两件事仍是空白**，而这两件事恰好是训练闭环的首尾两端。

**首端：训练成功了，产出是什么？** 现状是"作业 `Succeeded`"这一条事实。它不说明产物在哪、由哪次运行产生、用了哪一版数据。于是出现两种退化：

1. **手工登记**。用户从日志里翻出输出路径，手工建一个 `ModelArtifact`。此时 `AI-011` 要记录的"作业→产物"血缘直接断在第一跳——祖先关系只能靠人脑记住。
2. **候选池污染**。若把"作业写出的一切"都自动登记，一个跑 20 小时、每 30 分钟存一次 checkpoint 的作业会产出 40 个候选，真正的最终权重埋在中间态里。候选池一旦被中间态淹没，评审就退化成抽签。

**尾端：作业失败了，该不该重跑？** 这一条缺失的后果比首端更贵。没有失败分类时只有两种朴素策略，两种都在烧钱：

- **一律重试**：代码 bug、数据格式错误、权限不足这类错误，重试一万次也不会成功。而每次重试都要重新排队、重新拉起整组进程、重新加载数据。一个 `KeyError` 能烧掉整晚的卡时。
- **一律不重试**：节点抖动、网络闪断这类瞬时故障会把一个跑了 18 小时的作业判死，而它本可以从 17 小时的 checkpoint 恢复。

还有一处更隐蔽的空白：`checkpoint` 存在，但**它能不能用于恢复，平台没有判据**。`writing` 中的 checkpoint 可能只有一半分片；上一次运行代次写的 checkpoint 可能与当前框架版本或分片布局不兼容。直接拿来恢复，结果是加载失败、静默从头开始，或者更糟——加载成功但数据游标错位，模型在重复样本上训练，而所有指标看起来都在正常下降。

本 change 的定位：把**产出的来源可回溯**与**恢复的可判定**两件事写成可验收的句子。不定义 checkpoint 对象本身的字段与生命周期——那是 checkpoint 运行时的职责（C14）。

## What Changes

### 一、`AI-009` 训练产出登记为模型候选（ADDED，`ai-extension`）

- 作业成功且产出集声明完整时，平台 SHALL 可将其登记为 `ModelArtifact` 候选，初始为候选态；
- 登记 SHALL 携带**可回溯来源**：`AIJob` UID、运行代次、产出清单、所用 `DatasetVersion` 与镜像摘要。来源缺失 SHALL 拒绝登记（`MODEL_CANDIDATE_SOURCE_MISSING`），**不得**以"未知来源候选"入库；
- 登记 SHALL 幂等，键为 (AIJob UID, 运行代次, 产出标识)；控制器重启与重试**不得**产生第二个候选；
- 登记 SHALL NOT 自动批准、发布、赋予流量，也 SHALL NOT 自动创建 `ModelEvaluation` 或 `ModelRelease`（与 `AI-010` 一致）；
- **登记失败不改判作业终态**：作业 `Succeeded` 而登记失败时，作业仍为 `Succeeded`，登记失败作为**独立可重试项**报告；
- **中间 checkpoint 不自动成为候选**，只有作业声明的产出集进入登记；
- 产物不可变：同 URI 内容变化 SHALL 拒绝覆盖（复用 `MODEL_REF_NOT_IMMUTABLE`）。

### 二、`JOB-004` 失败分类与恢复决定（ADDED，`ai-workload`）

- 失败分类 SHALL 由 TrainingProvider 按其声明给出，**不得由用户指定、不得按错误文本猜测**；
- 不可重试类（代码、数据、权限、配置）SHALL 直接 `Failed`，**不自动重启、不消耗重试预算**；
- 可重试类（节点、网络、设备、抢占）按 `JOB-002` 声明的 FailurePolicy 执行**整组重启或框架支持的局部恢复**；平台 SHALL NOT 将其表述为"把单个进程迁到另一张卡"；
- 只有**原子发布完成且校验通过**的 checkpoint 可用于自动恢复；`writing`/`validating` 状态一律不得使用；无有效版本时按策略从头重启或失败并说明原因，**从头重启须显式标注未续训**；
- checkpoint 存在但恢复条件不满足（运行代次、框架版本、分片布局不兼容）SHALL 拒绝使用（`JOB_CHECKPOINT_NOT_RESUMABLE`）；
- 重试与退避预算 SHALL **按运行代次计量**，耗尽转 `Failed`（`JOB_RECOVERY_BUDGET_EXHAUSTED`）；**被抢占或主动暂停引起的重新调度不计入故障预算**；
- 恢复后 SHALL 验证 global step、数据游标与关键指标，验证不通过 SHALL 中止该次恢复（`JOB_RESUME_VERIFICATION_FAILED`），**不得以"进程已启动"判定恢复成功**。

## Capabilities

### New Capabilities

无。

### Modified Capabilities

- `ai-extension`：+ADDED `AI-009`。该 capability 已有 `AI-001~005`、`AI-010`；`AI-009` 落在模型域，与 `AI-010` 的分工是"登记路径"与"发布治理"。
- `ai-workload`：+ADDED `JOB-004`。补齐 C09 显式标注的缺口。

## Impact

- **用户价值**：作业成功后不必手工登记，血缘的"作业→产物"这一跳自动成立；失败时不再靠猜"该不该重跑"，且一个 `KeyError` 不会烧掉整晚卡时。
- **非目标**：
  1. 不定义 `CheckpointRecord` 的字段、写入、校验算法与保留策略（属 C14 `deliver-checkpoint-and-cache-runtime`）；
  2. 不定义缓存与分发（`AI-008`，属 C14）；
  3. 不定义评测、审批、发布（`AI-010` 已有）；
  4. 不定义多机拓扑、组调度与高速互联（`JOB-006`/`FABRIC-*`，属 C13/C15）；
  5. 不定义抢占策略本身（`SCHED-*`/`ACCEL-006`），只声明抢占恢复不计入故障预算；
  6. 不改代码、镜像与 `deploy/`。
- **兼容性**：纯新增。`AI-009` 不修改 `AI-010` 正文；`JOB-004` 不修改 `JOB-001~003`、`JOB-005` 正文。两者均可被 C15（多机）直接复用——`JOB-004` 的整组恢复语义本来就是为多机写的。
- **风险**：
  1. `AI-009` 的"只登记声明产出集"依赖作业侧显式声明产出。若默认值取"作业输出的全部路径"，本条会退化为建议。故默认 SHALL 取保守方向：未声明时只登记终态产出，**不扫描工作目录**。
  2. `JOB-004` 的失败分类由 Provider 给出。若 Provider 把所有失败都报成"可重试"，平台会无限重跑。故预算按代次硬计量，且**不可重试判定优先于可重试判定**（分类不明时按不可重试处理，fail-closed）。
  3. 恢复后验证需要框架暴露 global step 与游标。若 Provider 不提供，只能退化为"无法验证"，此时 SHALL 报告而不是假定通过。
- **资源预算**：0 常驻增量。`AI-009` 的登记是低频动作；`JOB-004` 的预算与验证不引入新组件。
- **可观测要求**：候选登记的来源链、登记失败项、失败分类结果与依据、重试预算消耗、每次恢复的起点（代次 + checkpoint 标识 + step）、恢复后验证结论必须可查（与 `JOB-005` 的"恢复次数可查"衔接）。
- **退出判据**：
  1. `openspec validate --all` 通过，`AI-009`/`JOB-004` 无孤儿引用；
  2. `AI-009` 与 `AI-010` 无对象定义重复——前者只定义**自动登记路径与其拒绝条件**，后者定义对象与发布治理；
  3. `JOB-004` 与 `JOB-002` 无能力重复——后者是**声明**，前者是**决定规则**；
  4. `CheckpointRecord` 的引用不悬空：凡引用其状态处均标注"字段与生命周期归 C14"。
