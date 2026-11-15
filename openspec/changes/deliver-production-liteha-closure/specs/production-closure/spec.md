## ADDED Requirements

### Requirement: [PRODCLOSE-001] LiteHA 生产组合固定
平台 SHALL 将首个生产声明限定为 `LiteHA` + `in-cluster-ha` + `air-gap`，并在发布物料、控制台和证据 registry 中使用同一组合身份。该声明 SHALL 仅覆盖实测的 OS/Kubernetes/CSI/CNI/Gateway/拓扑矩阵，SHALL NOT 由 Minimal、lab、fixture、单主机或联网环境结果推导 StandardHA/Enterprise 生产资格。

**Traceability:** PREADY-001, PREADY-002, GOV-002

#### Scenario: 未认证组合请求生产声明
- **GIVEN** 目标为 StandardHA 或未实测 CSI/CNI/Gateway 组合
- **WHEN** 生成生产发布或安装授权
- **THEN** 平台返回未认证原因并保持该组合为 blocked
- **AND** 不把 LiteHA 的通过记录复制给其他组合

#### Scenario: lab 证据被用于生产
- **GIVEN** 只有单主机或 fixture 生成的通过记录
- **WHEN** 计算生产证据
- **THEN** 该记录仅保留为 lab/partial，不进入生产声明

### Requirement: [PRODCLOSE-002] 离线与 air-gap 交付
平台 SHALL 使用 digest-pinned 的离线 release lock、bundle、镜像、Chart、CLI、迁移、OS 依赖、SBOM 和受信 Harbor 完成无公网安装、升级、回滚和恢复。离线校验 SHALL 在任何节点写入前完成；缺失物料、摘要不符、外部 DNS/registry 或公网 fallback SHALL 失败关闭。离线证据 SHALL 在禁公网环境产生，并单独记录该环境条件。

**Traceability:** DBND-001, DBND-003, PREADY-005

#### Scenario: 离线包缺依赖
- **GIVEN** release lock 中的某个镜像或 OS 包未进入 bundle
- **WHEN** 执行离线 verify/install
- **THEN** 平台在节点写入前失败并列出缺失摘要
- **AND** 不尝试公网下载

#### Scenario: 无公网安装
- **GIVEN** 3 AZ 环境禁止公网 egress，只有内部 Harbor/cache
- **WHEN** 执行正式离线包安装和升级
- **THEN** 安装、登录、应用部署和升级均成功，且日志记录无公网 fallback

### Requirement: [PRODCLOSE-003] 3 故障域 HA 与恢复
平台 SHALL 在 3 个独立故障域验证 LiteHA：控制面、CloudNativePG 和 JetStream 的节点/leader 故障，以及 Harbor 单实例故障。恢复 SHALL 使用批准的 SLO/RTO/RPO 和业务持续探针，SHALL NOT 以 Pod Ready 或 Operation succeeded 代替业务可用。备份恢复 SHALL 覆盖平台元数据、PG/JetStream 水位、身份/撤销版本、制品摘要与业务卷，并在隔离环境验证。

**Traceability:** ICHB-001, ICHB-002, OBSLOOP-002, OBS-009

#### Scenario: 单故障域失效
- **GIVEN** LiteHA 的 control-plane、PG、NATS 和业务探针均处于健康状态
- **WHEN** 一个故障域整体不可用
- **THEN** 控制面、数据面和业务探针在批准 RTO 内恢复或保持可用
- **AND** 报告实际 RTO/RPO 与业务影响

#### Scenario: Harbor 单实例失效
- **GIVEN** Harbor HA 有多个实例且受信 TLS
- **WHEN** 一个实例不可用
- **THEN** 拉取和离线补包继续工作，且不使用 `skip_verify`

### Requirement: [PRODCLOSE-004] 控制台完整生命周期
平台 SHALL 通过真实 API 在 Portal 覆盖节点、边缘、存储和网络生命周期。节点 SHALL 支持加入、排空、移除、升级；边缘 SHALL 支持入网、重入网、断连恢复和退役；存储 SHALL 支持供给、扩容、快照、恢复和删除/保留；网络 SHALL 支持 CNI 生命周期、Gateway/HTTPRoute、策略和入口诊断。未实现动作 SHALL 返回稳定 `UNSUPPORTED`，SHALL NOT 以 fixture、SQL seed、只读页面或 CLI 补步骤冒充完成。

**Traceability:** UXLOOP-001, UXLOOP-002, PREADY-003

#### Scenario: 节点加入
- **GIVEN** 一个 LiteHA 目标处于 FRESH 且 node-add 已认证
- **WHEN** 运维在 Portal 提交新 worker 和 SSH SecretReference
- **THEN** Portal 展示 Operation 进度，节点 Ready 且已有节点不重复 init
- **AND** 失败时展示可恢复原因

#### Scenario: 未实现网络动作
- **GIVEN** 目标网络后端未提供生命周期 API
- **WHEN** 用户打开网络页面或提交动作
- **THEN** 页面显示真实不可用状态和原因
- **AND** 不渲染 fixture 数据或伪造成功

### Requirement: [PRODCLOSE-005] 精简运维与发布门
平台 SHALL 在无独立 SRE/安全/前端 owner 的条件下采用精简交付模型：单一支持矩阵、8×5 支持边界、平台负责人兼任可靠性 owner、外部安全审计和独立 HA/DR 评审作为 GA 门。发布 SHALL 包含 runbook、告警、备份恢复步骤、非实现者复装和未完成项清单；任一 P0 门未关闭时 SHALL NOT 声明生产就绪。

**Traceability:** PREADY-005, PREADY-006, PREADY-007

#### Scenario: 缺少外部安全审计
- **GIVEN** 功能、HA 和离线证据已完成，但外部安全审计未执行
- **WHEN** 申请生产发布
- **THEN** 发布保持生产候选状态并列出未关闭门
- **AND** 不以实现者自评替代审计

#### Scenario: 非实现者复装
- **GIVEN** 正式离线包与 runbook 已发布
- **WHEN** 非实现者按文档在 3 AZ 环境复装
- **THEN** 安装、登录、四域生命周期和业务探针可重复通过
- **AND** 记录人工步骤、耗时和偏差
