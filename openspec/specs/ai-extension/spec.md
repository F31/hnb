# ai-extension

## Purpose
定义 AI Access、Runtime、Governance、Copilot 和 AIOps 的可选边界。

## Requirements

### Requirement: [AI-001] AI 平面可独立启停
AI Extension Plane SHALL 可独立安装、升级、停用和卸载；停用 SHALL 不影响 T0/T1 平台、普通 Gateway 和传统服务。

**Traceability:** AI-ARCH-01, AI-ARCH-02, AI-ARCH-05

#### Scenario: 停用 AI Access Pack
- **GIVEN** 平台存在传统应用
- **WHEN** AI Gateway 被停用
- **THEN** 传统应用交付和运行不受影响
- **AND** AI 菜单和入口按能力隐藏

### Requirement: [AI-002] 统一模型资源模型
AI 扩展 SHALL 提供 ModelArtifact、ModelService、ModelEndpoint、AIProvider、PromptTemplate、GuardrailPolicy、EvaluationSuite 和 AIUsageRecord 的对象目录，并为每个对象固定稳定 ID、租户归属、来源与版本引用。

模型引用 SHALL 使用不可变版本或内容摘要；SHALL NOT 以 `latest` 一类可漂移标签作为运行依据。引用固定后，源对象的后续变更 SHALL NOT 改变已运行实例实际加载的物。外部模型以 `externalRef` 登记时，平台 SHALL 固定提供方、版本、区域与策略；该登记 SHALL NOT 构成发布，也 SHALL NOT 使其获得流量。

本 Requirement SHALL 只定义对象目录、归属与引用约束，SHALL NOT 定义模型从登记到获得流量的治理流程——该流程由 `AI-010` 单独承载。二者 SHALL NOT 互相包含：`AI-010` SHALL NOT 重列对象清单，本 Requirement SHALL NOT 规定评审、审批、签名或撤回。

**Traceability:** AI-RUN-01, AI-RUN-02, AI-RUN-03, AI-GOV-01, AI-010

#### Scenario: 发布外部模型引用
- **GIVEN** 模型不存储在 HNB Registry
- **WHEN** 发布者登记 externalRef
- **THEN** 系统固定提供方版本、区域、策略和评测状态
- **AND** 调用前可验证租户授权

#### Scenario: 可漂移标签不得作为运行依据
- **GIVEN** 某 ModelService 的模型引用写作 `family:latest`
- **WHEN** 创建或升级该服务
- **THEN** 平台拒绝并以 `MODEL_REF_NOT_IMMUTABLE` 说明须改用摘要或不可变版本
- **AND** 不得以"创建时解析到某一摘要"为由放行

#### Scenario: 源对象变更不改已运行实例
- **GIVEN** 一个正在运行的实例已固定到某个 ModelArtifact 摘要
- **WHEN** 同族模型发布新摘要
- **THEN** 已运行实例的实际加载物不变
- **AND** 新摘要仅在显式升级（新代次）后生效

### Requirement: [AI-003] AI Gateway 流量治理
AI Gateway SHALL 支持 HTTP、SSE、WebSocket、OpenAI-compatible、路由、限流、重试、熔断、Fallback、安全围栏、脱敏、用量和成本；普通业务流量 SHALL NOT 经过该数据面。

**Traceability:** AI-GW-01, AI-GW-02, AI-GW-03, AI-GW-04, AI-GW-05

#### Scenario: 外部模型超时
- **GIVEN** 租户配置了可用 Fallback
- **WHEN** 模型请求超时
- **THEN** AI Gateway 按策略路由到备用模型
- **AND** 调用审计记录主备 Provider 和成本

### Requirement: [AI-004] Copilot 无执行旁路
Copilot 和 AIOps SHALL 输出证据、时间范围、影响对象、置信度和不确定性；任何写操作 SHALL 转换为结构化计划并经过权限、策略、审批和 Operation。

**Traceability:** AI-OPS-01, AI-OPS-02, AI-OPS-03

#### Scenario: Copilot 提议扩容
- **GIVEN** 诊断建议将副本从 2 扩到 4
- **WHEN** 用户确认建议
- **THEN** 系统生成可审计 Operation
- **AND** Copilot 不直接调用 kubectl

### Requirement: [AI-005] 高风险自动化限制
删除、数据库切换、灾备、网络、存储和大规模扩缩容 SHALL NOT 无确认自动执行；自动修复 SHALL 支持熔断、冷却、回滚和效果验证。

**Traceability:** AI-OPS-05, AI-OPS-06, AI-OPS-07

#### Scenario: 自动修复无改善
- **GIVEN** AIOps 已执行一次低风险修复
- **WHEN** 验证指标未改善
- **THEN** 系统停止连续动作并升级人工处理
- **AND** 保留失败证据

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

### Requirement: [AI-010] 模型资产四对象分离与发布治理
平台 SHALL 将 ModelArtifact、ModelEvaluation、ModelRelease、ModelService 作为四个独立对象，各自具备独立生命周期、稳定 ID 与租户归属。

ModelArtifact SHALL 表示训练或导入产出的不可变产物（权重、配置、分词器与内容摘要）。登记 ModelArtifact SHALL NOT 使其可发布，SHALL NOT 使其获得任何流量，SHALL NOT 视为评测通过。

ModelEvaluation SHALL 绑定特定 ModelArtifact 摘要与评测套件版本，记录结果、数据集版本与执行者。重跑评测 SHALL 产生新的 ModelEvaluation，SHALL NOT 覆盖或删除既有记录。

ModelRelease SHALL 只引用已存在的 ModelArtifact 与 ModelEvaluation，并携带发布策略、审批记录、签名与撤回状态。生产发布 SHALL 经显式策略或审批；SHALL NOT 由训练完成或评测通过自动触发。策略 MAY 声明"自动通过"，但审批记录、签名与撤回能力 SHALL NOT 因此省略。

ModelService SHALL 只引用 ModelRelease，SHALL NOT 直接引用 ModelArtifact。

撤回 SHALL 阻止新建 ModelService 引用该 Release，SHALL NOT 静默停止已运行的 ModelService；已运行实例的处置（继续运行、限期下线或立即下线）SHALL 由撤回声明显式给出，未声明时 SHALL 保持运行并产生待处置项。

**Traceability:** AI-RUN-01, AI-RUN-02, AI-GOV-01, AI-009, SERV-001, SERV-003

#### Scenario: 登记产物不等于可服务
- **GIVEN** 一个 AIJob 产出并登记了 ModelArtifact
- **WHEN** 未创建任何 ModelRelease 时尝试创建 ModelService
- **THEN** 平台拒绝并返回 `MODEL_RELEASE_REQUIRED`
- **AND** 该 ModelArtifact 保持候选态，不获得流量

#### Scenario: 评测通过不自动发布
- **GIVEN** 某 ModelArtifact 的最新 ModelEvaluation 结果为通过
- **WHEN** 无人提交发布申请且策略未声明自动通过
- **THEN** 不产生 ModelRelease
- **AND** 平台不因"评测通过"生成待审批项以外的任何动作

#### Scenario: 重跑评测不覆盖历史
- **GIVEN** 某 ModelArtifact 已有一条 ModelEvaluation
- **WHEN** 用新的评测套件版本重跑
- **THEN** 产生新的 ModelEvaluation 并保留原记录
- **AND** 两条均可在审计中被引用，且各自标注套件版本

#### Scenario: 服务不得直接引用产物
- **GIVEN** 用户提交的 ModelService 直接指向 ModelArtifact
- **WHEN** 平台校验引用
- **THEN** 拒绝并返回 `MODEL_ARTIFACT_NOT_SERVABLE`
- **AND** 提示须先形成 ModelRelease

#### Scenario: 撤回不静默停服
- **GIVEN** 一个 ModelRelease 被撤回，且已有 ModelService 在运行
- **WHEN** 撤回生效
- **THEN** 新建对该 Release 的引用被拒绝并返回 `MODEL_RELEASE_REVOKED`
- **AND** 已运行服务保持其声明状态，并生成待处置项，不得自行下线
