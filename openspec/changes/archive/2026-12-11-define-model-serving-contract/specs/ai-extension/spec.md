## MODIFIED Requirements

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

## ADDED Requirements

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
