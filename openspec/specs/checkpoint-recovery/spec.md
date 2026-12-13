# checkpoint-recovery Specification

## Purpose

定义训练 checkpoint 的记录契约：完整性的判定（分片清单与包含性声明）、原子发布状态机、恢复兼容性与保留/过期语义。

本 capability **不**定义作业失败何时重试与恢复策略（`JOB-004` 已有）、**不**定义 Dataset 与血缘对象（`AI-007`/`AI-011` 已有）、**不**定义缓存与分发（`AI-008` 已有）、**不**定义加速器回收与硬件重配置（`ACCEL-006`）、**不**定义权重缓存与模型分发（属 C16），也**不**规定 checkpoint 的存储后端（对象存储、并行文件系统或卷均为可替换实现）。

## Requirements

### Requirement: [CKPT-001] CheckpointRecord 与原子发布

平台 SHALL 以 `CheckpointRecord` 表示一次训练产出的可恢复快照，至少记录：`AIJob` UID、运行代次、step/epoch、框架与模型版本；对象 URI、大小、分片清单、校验和、完成时间与保留策略；包含性声明（优化器、学习率调度器、数据游标、随机状态是否包含）；发布状态；恢复兼容性摘要与最近验证结果。

发布状态 SHALL 按 `writing → validating → complete → expired/deleted` 单向推进。校验失败 SHALL 产生新记录，SHALL NOT 回退为 `writing` 复用同一标识。

分片清单 SHALL 在写入前声明、写入后逐一核对；缺片、多片或清单未声明 SHALL 判 `validating` 失败并返回 `CKPT_PARTS_INCOMPLETE`。单一整体校验和 SHALL NOT 被视为分片齐全的证据。

包含性未声明的记录 SHALL 按"不含"处理并返回 `CKPT_INCLUSION_UNDECLARED`，SHALL NOT 用于自动恢复。存储卷或存储快照 SHALL NOT 被登记为 `CheckpointRecord`（`CKPT_SNAPSHOT_NOT_CHECKPOINT`）；快照 MAY 单独登记为快照类引用，SHALL NOT 进入 `complete` 可用集。

**Traceability:** CKPT-001, JOB-004, AI-007, STO-001

#### Scenario: 未声明的分片清单判失败

- **GIVEN** 一次训练写出八个分片，其中第七个分片写入后被截断
- **WHEN** 平台执行校验
- **THEN** 按写入前声明的分片清单逐一核对并发现缺片，返回 `CKPT_PARTS_INCOMPLETE`
- **AND** 该记录不进入 `complete`，不得用于自动恢复

#### Scenario: 整体校验和不能替代分片核对

- **GIVEN** 某 checkpoint 的整体校验和与记录值一致，但声明的分片数多于实际存在
- **WHEN** 平台校验该记录
- **THEN** 判 `validating` 失败
- **AND** 不得因"整体校验和一致"而标记为 `complete`

#### Scenario: 快照不得登记为 checkpoint

- **GIVEN** 运维对训练数据卷执行了一次存储快照
- **WHEN** 有人试图将该快照登记为 `CheckpointRecord`
- **THEN** 平台拒绝并返回 `CKPT_SNAPSHOT_NOT_CHECKPOINT`
- **AND** 该快照只能作为快照类引用存在，不进入可用 checkpoint 集

#### Scenario: 包含性未声明不得自动恢复

- **GIVEN** 一条 `complete` 的记录未声明是否包含优化器状态与数据游标
- **WHEN** 作业发生可重试故障并请求自动恢复
- **THEN** 平台按"不含"处理并返回 `CKPT_INCLUSION_UNDECLARED`
- **AND** 不得使用该记录自动恢复

#### Scenario: 校验失败产生新记录

- **GIVEN** 一条记录在 `validating` 阶段因校验失败被拒
- **WHEN** 训练进程重新写出该 step 的 checkpoint
- **THEN** 平台创建新的 `CheckpointRecord` 标识
- **AND** 不复用原标识，两条记录的校验结论各自可查

### Requirement: [CKPT-002] 恢复兼容性、保留与过期

平台 SHALL 在记录进入 `complete` 前判定恢复兼容性。阻断性维度至少包含框架版本、模型结构摘要与分片布局/并行度；运行代次 SHALL 被记录以支持追溯，但代次不同 SHALL NOT 单独构成不兼容——故障后跨代次恢复是恢复的常态。兼容性 SHALL 由 checkpoint 运行时与 Provider 判定，SHALL NOT 由用户声明；不兼容 SHALL 返回 `JOB_CHECKPOINT_NOT_RESUMABLE`。

保留策略 SHALL 保证「最近一个可恢复版本」不被自动清理删除，除非作业已终态且超出保留期；违反时 SHALL 拒绝删除并返回 `CKPT_LAST_RESUMABLE_DELETE_DENIED`，SHALL NOT 静默删除。

`expired` SHALL 仅标记过期并保留元数据，`deleted` 才移除内容。过期与删除 SHALL NOT 使 `AI-011` 的血缘失效，SHALL NOT 影响更早的 `complete` 版本与既有血缘记录。

平台 SHALL 记录恢复演练证据并与其恢复兼容性判定关联；无演练证据 SHALL 表现为"无证据"，SHALL NOT 表现为通过。

**Traceability:** CKPT-002, CKPT-001, JOB-004, AI-011, ACCEL-006

#### Scenario: 并行度变化后不可恢复

- **GIVEN** 一个在 4 卡、TP=2 布局下写出的 checkpoint
- **WHEN** 作业以 8 卡、TP=4 布局请求从该记录恢复
- **THEN** 平台判定分片布局不兼容并返回 `JOB_CHECKPOINT_NOT_RESUMABLE`
- **AND** 不得尝试加载后由框架随机初始化缺失分片

#### Scenario: 不得删除最后一个可恢复版本

- **GIVEN** 某作业的保留策略为"仅保留最近三个"，且这三个都属于同一失败代次，唯一可恢复版本是更早的一条
- **WHEN** 清理任务按策略执行
- **THEN** 平台拒绝删除该可恢复版本并返回 `CKPT_LAST_RESUMABLE_DELETE_DENIED`
- **AND** 报告清理阻塞而非静默删除

#### Scenario: 过期不移除血缘

- **GIVEN** 一条 checkpoint 已过期，其产出已被登记为 `ModelArtifact`
- **WHEN** 该记录被标记 `expired` 并随后删除内容
- **THEN** 其标识与删除标记保留，`AI-011` 的血缘仍可正查与反查
- **AND** 不得因清理而使"这批模型由哪个作业训出"无法回答

#### Scenario: 无演练证据不等于通过

- **GIVEN** 一个生产环境版本从未执行过真实恢复演练
- **WHEN** 查看该版本的恢复能力证据
- **THEN** 显示"无演练证据"
- **AND** 不得显示为已通过演练
