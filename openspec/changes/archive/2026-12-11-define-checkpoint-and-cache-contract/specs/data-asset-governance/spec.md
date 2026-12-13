## ADDED Requirements

### Requirement: [AI-008] 缓存与分发 Runtime

数据缓存与分发 SHALL 由独立的 `CacheProvider`/`DataRuntime` 承担，SHALL NOT 内嵌于 Dataset 对象或训练作业。该 Runtime SHALL 暴露版本、容量、命中、淘汰、回源与一致性状态；节点本地缓存、分布式数据缓存、并行文件系统/加速层与镜像 P2P/预热四类模式 SHALL 各自暴露与 `AI-007` 中对应后端相符的状态。

缓存条目 SHALL 绑定 `DatasetVersion` 与校验和。校验和不匹配时 SHALL 视为未命中并回源，返回 `CACHE_CONTENT_MISMATCH`，SHALL NOT 返回缓存内容。

缓存 SHALL NOT 成为事实源：未命中 SHALL 可回退源站，缓存 SHALL NOT 改变 `DatasetVersion` 语义，SHALL NOT 将不同版本的块混入同一次命中。源站不可用时，缓存 MAY 继续服务已命中的内容，但 SHALL 标记为降级并暴露源站不可用（`CACHE_SOURCE_UNAVAILABLE`），SHALL NOT 使该数据资产被判定为健康。

预热 SHALL 属于管理动作并 MAY 经 Operation 执行；逐块加载、淘汰与指标上报 SHALL NOT 进入 Operation。源站不提供校验能力时，平台 SHALL 报告为"无法校验一致性"，SHALL NOT 假定命中即正确。

**Traceability:** AI-008, AI-007, AI-011, STO-001, KERNEL-002

#### Scenario: 陈旧命中按未命中处理

- **GIVEN** 缓存中存在某 `DatasetVersion` 的一个分块，其校验和与源站当前内容不一致
- **WHEN** 训练作业读取该块
- **THEN** 平台视为未命中并回源，返回 `CACHE_CONTENT_MISMATCH`
- **AND** 不得把缓存中的旧内容返回给作业

#### Scenario: 不同版本不混合命中

- **GIVEN** 同一 Dataset 的两个版本在同一节点缓存中都有副本
- **WHEN** 作业固定引用其中一个版本读取
- **THEN** 返回的块全部来自该固定版本
- **AND** 不得出现跨版本混合的内容

#### Scenario: 源站不可用时降级而非判健康

- **GIVEN** 缓存命中率正常，但其源站存储已不可达
- **WHEN** 查询该数据资产状态
- **THEN** 缓存标记为降级并暴露源站不可用（`CACHE_SOURCE_UNAVAILABLE`）
- **AND** 不得将该数据资产报告为健康

#### Scenario: 预热走 Operation，逐块加载不走

- **GIVEN** 运维对一个大模型训练数据集发起预热
- **WHEN** 平台执行预热
- **THEN** 预热作为管理动作经 Operation 受理并报告交接状态
- **AND** 预热过程中的逐块加载、淘汰与指标上报不创建 Operation
