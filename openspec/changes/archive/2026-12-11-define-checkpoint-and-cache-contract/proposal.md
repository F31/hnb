# define-checkpoint-and-cache-contract

- **Change ID**: `define-checkpoint-and-cache-contract`（规划编号 C14 的规格部分）
- **Tier**: T1（checkpoint 对象与缓存 Runtime 的契约；不新增常驻组件）
- **影响平面**: AI Extension Plane（训练恢复与数据分发）；储域契约
- **受影响 specs**:
  - `checkpoint-recovery`（**新建 capability**，ADDED `CKPT-001`、`CKPT-002`）
  - `data-asset-governance`（+ADDED `AI-008` 缓存与分发 Runtime）
- **依赖 change**:
  - `define-training-outcome-and-recovery`（C11，已归档）——`JOB-004` 已定"只有 complete 且校验通过的 checkpoint 可用于自动恢复"这条**判据**，并明确"`CheckpointRecord` 的字段、写入、校验算法与保留生命周期归 checkpoint 运行时"。本 change 就是把那块留白补上。
  - `define-dataset-and-lineage-contracts`（C10，已归档）——`AI-007` 的不可变 `DatasetVersion` 是缓存条目绑定与校验和比对的前提；`AI-011` 的墓碑语义被 `CKPT-002` 直接沿用。
  - `harden-operation-handoff`（C04，已归档）——`OP-010/013/014` 决定"预热"这类管理动作如何交接；本 change 只声明哪些动作不属于 Operation。
- **迁移影响**: 纯规格新增。`checkpoint-recovery` 为全新 capability；`AI-008` 为既有 capability 追加；`CKPT-001/002`、`AI-008` 在主规格零占用。
- **回滚策略**: 纯规格变更。回滚即删除本 change 与新建的 `checkpoint-recovery` capability。

## Why

C11 归档时留了一句边界："`CheckpointRecord` 的字段、写入、校验算法与保留生命周期归 checkpoint 运行时，本 Requirement 只声明哪一类 checkpoint 有权进入自动恢复路径。"

这个切分是对的——判据属作业域，对象属数据域。但它留下一个**结构性缺口**：全库至今没有任何一处定义 `CheckpointRecord` 是什么。于是 `JOB-004` 里那句"complete 且校验通过"**没有可验收的落点**：

**1. 谁判定 `complete`？** 如果由写 checkpoint 的训练进程自己宣布，那么"分片写完 7/8 片但进程报告成功"会被当作完整。而校验和若只覆盖已写入的分片，缺片也能通过——这是最坏的一种：文件齐了、校验对了、内容少一块。

**2. 存储快照会不会被当成 checkpoint？** V5.3 §6.6 第一条原则明确"存储快照只保护卷状态，不自动等价于训练一致性 checkpoint"，但没有人把它写进规格。实际运维中最省事的做法恰恰是"回滚卷快照然后接着跑"——而快照里没有进程内的优化器动量、随机数状态和数据游标位置，恢复出来的模型**看起来在训练**，实际已经偏离。

**3. 保留策略会不会把恢复能力删掉？** 按数量保留（"只留最近 3 个"）看起来合理，但如果这三个都是同一个失败代次的，作业就再无可用起点。按时间保留同理。

**4. 缓存缺一个"陈旧"判据。** V5.3 §6.5 要求缓存暴露"一致性"状态，但没写**命中率之外的那个失败模式**：缓存命中率高、内容却是旧版本。这比未命中更糟——未命中会回源拿到正确数据，陈旧命中会静默用错数据训练，且所有指标都正常。

本 change 定的是**这两块对象的事实源**：checkpoint 记录怎么算完整、怎么算可恢复、什么时候可以删；缓存怎么算命中、什么时候必须当作未命中。

## What Changes

### 一、`CKPT-001` CheckpointRecord 与原子发布（ADDED，新建 `checkpoint-recovery`）

- 字段：`AIJob` UID、运行代次、step/epoch、框架与模型版本；对象 URI、大小、**分片清单**、校验和、完成时间、保留策略；**包含性声明**（优化器、学习率调度器、数据游标、随机状态是否包含）；发布状态；恢复兼容性摘要与最近验证结果。
- 状态 `writing → validating → complete → expired/deleted` 单向推进；**校验失败不得回退 `writing` 复用同一记录**，须产生新记录（否则"这个标识的校验结论"无法回答）。
- **分片清单在写入前声明、写入后逐一核对**；缺片、多片、清单未声明均判 `validating` 失败（`CKPT_PARTS_INCOMPLETE`）。单一整体校验和不足以证明分片齐全。
- **包含性未声明时按"不含"处理，且不得用于自动恢复**（`CKPT_INCLUSION_UNDECLARED`）——缺优化器状态的 checkpoint 能加载，但会毁掉训练轨迹。
- **存储快照 SHALL NOT 被登记为 checkpoint**（`CKPT_SNAPSHOT_NOT_CHECKPOINT`）；快照可单独登记为快照类引用，不得进入 `complete` 可用集。

### 二、`CKPT-002` 恢复兼容性、保留与过期（ADDED，新建 `checkpoint-recovery`）

- 兼容性判定维度：运行代次、框架版本、模型结构摘要、**分片布局与并行度**（DP/TP/PP 切分变化后分片不可直接重排）。
- **兼容性不得由用户声明**，由 checkpoint 运行时与 Provider 判定；不兼容复用既有 `JOB_CHECKPOINT_NOT_RESUMABLE`，**不新造近义码**。
- 保留 SHALL 保证「最近一个可恢复版本」不被自动清理删除（`CKPT_LAST_RESUMABLE_DELETE_DENIED`），除非作业已终态且超出保留期。
- `expired` SHALL 只标记并保留元数据；`deleted` 才移除内容。**过期与删除 SHALL NOT 使 `AI-011` 的血缘失效**（墓碑语义一致）；删除一个 checkpoint SHALL NOT 影响更早的 `complete` 版本与已有血缘。
- 恢复演练 SHALL 产生可查证据，并与该版本的兼容性判定关联；演练缺失 SHALL 表现为"无演练证据"而非"通过"。

### 三、`AI-008` 缓存与分发 Runtime（ADDED，`data-asset-governance`）

- 独立 `CacheProvider`/`DataRuntime`，须暴露版本、容量、命中、淘汰、回源与**一致性状态**；支持节点本地、分布式缓存、并行文件系统/加速层、镜像 P2P 四类模式，各自暴露对应状态。
- 缓存条目 SHALL 绑定 `DatasetVersion` 与校验和；**校验和不匹配 SHALL 视为未命中并回源**（`CACHE_CONTENT_MISMATCH`），SHALL NOT 返回内容——陈旧命中比未命中更危险。
- **缓存不是事实源**：未命中 SHALL 可回退源站；缓存 SHALL NOT 改变 `DatasetVersion` 语义，SHALL NOT 把不同版本的块混入同一次命中。
- 源站不可用时缓存 MAY 继续服务已命中内容，SHALL 标记为降级并暴露源站不可用（`CACHE_SOURCE_UNAVAILABLE`），SHALL NOT 使数据资产被判定为健康。
- 预热是管理动作，可走 Operation；逐块加载、淘汰与指标上报 SHALL NOT 进入 Operation（与 `KERNEL-002`/`P1-WRITE-004` 的四类路径一致）。

## Capabilities

### New Capabilities

- `checkpoint-recovery`：新建。Purpose 明确"只管 checkpoint 记录的完整性、可恢复性与保留"，不含作业失败分类（`JOB-004`）、不含 Dataset 治理（`AI-007`）、不含加速器回收（`ACCEL-006`）。

### Modified Capabilities

- `data-asset-governance`：+ADDED `AI-008`。该 capability 的 Purpose 已预留"不定义数据集缓存与分发 Runtime（`AI-008`，属 C14，将落入本 capability）"，本 change 兑现该预留。

## Impact

- **用户价值**：`JOB-004` 的"complete 且校验通过"第一次有了可验收的落点；"回滚快照接着跑"这条隐性错误路径被明确禁止；缓存陈旧命中从"无定义"变为"按未命中处理"。
- **非目标**：
  1. 不定义作业失败分类与恢复决定（`JOB-004` 已有）；
  2. 不定义缓存产品选型（Fluid/Alluxio/JuiceFS 均为可替换实现）；
  3. 不定义 `Dataset`/`DatasetVersion` 本体（`AI-007` 已有）；
  4. 不定义权重缓存与模型分发（`C16`）；
  5. 不定义镜像分发实现（镜像 P2P 只要求暴露状态，不要求具体方案）；
  6. 不改代码、镜像与 `deploy/`。
- **兼容性**：`CKPT-002` 复用 `JOB_CHECKPOINT_NOT_RESUMABLE`，不新造错误码；`AI-008` 追加不修改 `AI-007`/`AI-011` 正文。
- **风险**：
  1. **新建 capability 的理由必须站得住**——规划 §3.2 未给 checkpoint 分配任何 capability，本 change 新建 `checkpoint-recovery` 属**规划补白**，须记入 §5.6，不能默认读者知道。
  2. **包含性声明可能被实现成"全选即可"**——若实现总是声明"包含全部"，本条退化为空文。故要求未声明按"不含"处理（fail-closed），使"声明"成为需要证据的动作而非勾选框。
  3. **保留保护可能与容量压力冲突**——"最近一个可恢复版本不得删除"在磁盘打满时会阻塞清理。此时 SHALL 报阻塞并交由策略处置，SHALL NOT 静默删除该版本。
  4. **缓存一致性依赖源站校验能力**——若源站不提供校验和，无法判定陈旧。此时 SHALL 报告为"无法校验一致性"，不得假定命中即正确。
- **资源预算**：0 常驻增量。`CKPT-002` 的演练与保留清理是低频动作；`AI-008` 的缓存 Runtime 由 Provider 提供，本 change 只定契约。
- **可观测要求**：每个 checkpoint 的发布状态、分片核对结果、包含性、兼容性判定与演练证据；缓存的命中/未命中/**陈旧视为未命中**计数、回源流量、源站可用性必须可查。
- **退出判据**：
  1. `openspec validate --all` 通过，`CKPT-001/002`、`AI-008` 无孤儿引用；
  2. `JOB-004` 中"complete 且校验通过"的每处引用均可在 `CKPT-001` 找到定义；
  3. `AI-008` 与 `AI-007` 无对象重复——前者只定义 Runtime 与其一致性，后者定义 Dataset/Version；
  4. 四类缓存模式与 V5.3 §6.5 表格逐行对应，无遗漏模式。
