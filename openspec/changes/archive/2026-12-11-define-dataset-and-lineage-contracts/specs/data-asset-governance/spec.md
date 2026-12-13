## Purpose

定义 AI 数据资产的治理契约：Dataset 与不可变版本的建模、版本固定与删除保护，以及跨对象血缘记录与开放交换。

本 capability **不**定义数据集缓存与分发 Runtime（`AI-008`，属 C14，将落入本 capability），**不**定义 checkpoint 语义（属 C14），**不**定义卷生命周期与 StorageClass（`STO-001~006` 已有），**不**定义模型资产与发布流程（`ai-extension` 的 `AI-002`/`AI-010` 已有），**不**定义训练作业（`ai-workload` 已有），也**不**规定具体缓存或血缘产品（Fluid/Alluxio/JuiceFS/OpenLineage 均为可替换实现）。

## ADDED Requirements

### Requirement: [AI-007] Dataset 不可变版本、版本固定与删除保护
平台 SHALL 提供 Dataset 与 DatasetVersion 两个对象：Dataset 表达逻辑数据集，DatasetVersion 表达其不可变版本。

每个 DatasetVersion SHALL 携带来源 URI、格式、大小、对象数、校验和、存储后端与区域或故障域、加密与凭证引用、访问控制、数据分级、保留策略、质量与合规标签；MAY 携带 Schema 与样本统计等可选元数据。所有权与租户归属 SHALL 复用统一租户模型。

DatasetVersion SHALL 不可变：内容变化 SHALL 产生新版本，SHALL NOT 原地修改已发布版本的校验和或来源。作业与外部引用 SHALL 固定到具体版本与校验和，SHALL NOT 以数据集名称或"最新版本"作为运行依据。

Dataset SHALL 可引用块存储、文件存储或对象存储，SHALL NOT 等同于一个 PVC，SHALL NOT 要求平台成为数据的唯一副本持有者。外部受管数据集 MAY 只登记元数据而不复制数据，此时 SHALL 标注数据实际控制方。

删除 DatasetVersion 前 SHALL 检查引用该版本的运行中作业、模型血缘与保留策略；任一存在时 SHALL 拒绝删除并返回 `DATASET_VERSION_IN_USE` 及引用方清单，SHALL NOT 级联删除引用方。

数据访问凭证 SHALL 通过 SecretReference 或工作负载身份传递，SHALL NOT 进入作业明文、Dataset 元数据或血缘事件。

**Traceability:** AI-007, AI-011, JOB-001, COMPUTE-001, STO-001

#### Scenario: 数据集版本不可变
- **GIVEN** 某 DatasetVersion 已被一个作业固定引用
- **WHEN** 源数据内容发生变化
- **THEN** 平台产生新的 DatasetVersion，原版本校验和与来源不变
- **AND** 运行中作业继续读取其固定版本

#### Scenario: 未固定版本被拒绝
- **GIVEN** 作业的 `datasetRefs` 只给出数据集名称、未给版本
- **WHEN** 提交该作业
- **THEN** 平台拒绝并返回 `DATASET_VERSION_REQUIRED`
- **AND** 不得自动解析为当前最新版本

#### Scenario: 删除在用版本被拒绝且不级联
- **GIVEN** 某 DatasetVersion 同时被一个运行中作业与一条模型血缘引用
- **WHEN** 请求删除该版本
- **THEN** 平台拒绝并返回 `DATASET_VERSION_IN_USE`，附引用方清单
- **AND** 不得删除或中断该作业，也不得删除引用它的模型

#### Scenario: 外部受管数据集只登记不复制
- **GIVEN** 一个由外部系统实际持有的数据集
- **WHEN** 用户登记其元数据
- **THEN** 平台只保存元数据并标注实际控制方
- **AND** 平台不复制数据，读取时按外部凭证访问

#### Scenario: 凭证不进入明文与血缘
- **GIVEN** 某 DatasetVersion 需要对象存储访问凭证
- **WHEN** 作业引用该版本
- **THEN** 凭证经 SecretReference 或工作负载身份传递
- **AND** 作业明文、Dataset 元数据与血缘事件中均不含凭证内容

### Requirement: [AI-011] 血缘记录与开放交换
平台 SHALL 记录 LineageRecord，覆盖 DatasetVersion、AIJob、镜像与代码版本、Runtime、ModelArtifact 与 ModelRelease 之间的产生与消费关系。

每条记录 SHALL 包含关系方向（输入或输出）、对象标识与版本、发生时间与执行主体。血缘图 SHALL 支持按对象正查（谁产出了它）与反查（它被谁消费）。

内部 LineageRecord SHALL 为事实源，SHALL NOT 依赖外部系统作为唯一记录。平台 MAY 通过 OpenLineage 等开放协议交换血缘；该交换 SHALL 为可选能力，其失败 SHALL NOT 影响内部记录，并 SHALL 记为可重试的投递失败。

血缘记录 SHALL NOT 被级联删除：上游对象删除后，平台 SHALL 保留其标识与删除标记，SHALL NOT 因清理而丢失可追溯性。

训练产出登记本身由 `AI-009` 单独承载；本 Requirement 只规定登记与消费发生后**产生的血缘关系**，SHALL NOT 定义登记动作本身。

**Traceability:** AI-011, AI-007, AI-010, OBS-001

#### Scenario: 从模型反查到数据集
- **GIVEN** 一次使用某 DatasetVersion 的训练产出了 ModelArtifact 并形成 ModelRelease
- **WHEN** 从该 ModelRelease 反查来源
- **THEN** 可依次得到 ModelArtifact、AIJob、镜像与代码版本、DatasetVersion
- **AND** 每一跳均含版本标识与发生时间

#### Scenario: 交换失败不丢内部记录
- **GIVEN** 已配置 OpenLineage 出口且外端不可用
- **WHEN** 产生新的血缘关系
- **THEN** 内部记录成功写入
- **AND** 交换失败被记为投递失败并可重试，不得丢弃记录

#### Scenario: 反查消费方以界定影响范围
- **GIVEN** 某 DatasetVersion 被多个作业引用
- **WHEN** 用户反查该版本的消费方
- **THEN** 返回全部引用作业与由其产出的模型
- **AND** 已删除的作业以删除标记形式出现，不被静默过滤

#### Scenario: 上游删除后血缘仍可追溯
- **GIVEN** 产出某 ModelArtifact 的 AIJob 已被删除
- **WHEN** 查询该 ModelArtifact 的血缘
- **THEN** 仍可见该 AIJob 的标识与删除标记及发生时间
- **AND** 不得返回"来源未知"或空血缘
