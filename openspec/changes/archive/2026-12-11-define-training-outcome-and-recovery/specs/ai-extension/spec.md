## ADDED Requirements

### Requirement: [AI-009] 训练产出登记为模型候选

训练作业到达成功终态且产出集声明完整时，平台 SHALL 可将其产出登记为 `ModelArtifact` 候选，初始状态 SHALL 为候选态。

登记 SHALL 携带可回溯来源：`AIJob` UID、运行代次、产出清单、所用 `DatasetVersion` 与镜像摘要。来源缺失 SHALL 拒绝登记并返回 `MODEL_CANDIDATE_SOURCE_MISSING`，SHALL NOT 以未知来源候选入库。登记 SHALL 幂等，幂等键为「`AIJob` UID + 运行代次 + 产出标识」；控制器重启或重试 SHALL 返回同一 `ModelArtifact`，SHALL NOT 产生第二个候选。

登记 SHALL NOT 自动批准、发布或赋予流量，SHALL NOT 自动创建 `ModelEvaluation` 或 `ModelRelease`（与 `AI-010` 一致）。

作业成功而登记失败时，作业 SHALL 保持 `Succeeded`；登记失败 SHALL 作为独立可重试项报告，SHALL NOT 使作业转为 `Failed`。

中间 checkpoint SHALL NOT 自动登记为候选。未声明产出集时，平台 SHALL 只登记终态产出，SHALL NOT 扫描工作目录推断产出。产物内容 SHALL 不可变：同一 URI 内容变化 SHALL 拒绝覆盖并返回 `MODEL_REF_NOT_IMMUTABLE`。

本 Requirement 不定义 `ModelArtifact` 的评测与发布（`AI-010` 已有），不定义 checkpoint 的物化、校验与保留（归 checkpoint 运行时）。

**Traceability:** AI-009, AI-010, AI-007, AI-011, JOB-003

#### Scenario: 成功作业的产出登记为候选但不发布

- **GIVEN** 一个 `Succeeded` 的 AIJob，其声明的产出集包含最终权重、配置与分词器
- **WHEN** 平台登记该产出
- **THEN** 平台创建一个候选态 `ModelArtifact`，携带作业 UID、运行代次与所用 `DatasetVersion`
- **AND** 不产生 `ModelRelease`，该候选不获得任何流量

#### Scenario: 来源缺失拒绝登记

- **GIVEN** 一份产出无法关联到任何 AIJob UID 与运行代次
- **WHEN** 请求将其登记为候选
- **THEN** 平台拒绝并返回 `MODEL_CANDIDATE_SOURCE_MISSING`
- **AND** 不以"未知来源候选"入库

#### Scenario: 重复登记不产生第二个候选

- **GIVEN** 某个 (AIJob UID, 运行代次, 产出标识) 组合已登记成功
- **WHEN** Provider 控制器重启后重试同一登记
- **THEN** 平台返回同一 `ModelArtifact` ID
- **AND** 候选池中该产出只有一个条目

#### Scenario: 登记失败不改判作业终态

- **GIVEN** 作业已 `Succeeded`，登记时制品存储不可用
- **WHEN** 登记失败
- **THEN** 作业保持 `Succeeded`，登记失败作为独立可重试项报告
- **AND** 不得将作业改判为 `Failed`，也不得因此触发作业重跑

#### Scenario: 中间 checkpoint 不自动成为候选

- **GIVEN** 一个作业按周期写出了十个中间 checkpoint，并声明产出集为最终权重
- **WHEN** 作业进入成功终态
- **THEN** 只登记声明的产出集
- **AND** 中间 checkpoint 不被自动登记为候选
