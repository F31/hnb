## Purpose

定义模型推理服务的运行契约：从已发布模型创建服务、ServingProvider 能力声明与拒绝、部署与变更策略、入口治理归属、弹性判据与推理可观测。

本 capability **不**定义模型如何被制作、评测、审批与发布（归 `ai-extension` 的 `AI-010`），**不**定义模型对象目录与引用约束（归 `AI-002`），**不**定义训练作业（归 `ai-workload`），也**不**规定具体 ServingProvider 的实现选型（KServe 等是可替换实现，不是规格要求）。

## ADDED Requirements

### Requirement: [SERV-001] 独立 ModelService 不以训练作业为前置
平台 SHALL 提供独立的 ModelService 领域对象，允许从已发布 ModelRelease 直接创建服务。创建 ModelService SHALL NOT 要求存在同租户的 AIJob、训练历史或数据集引用作为前置条件。

ModelService SHALL 绑定 ModelRelease 摘要、运行时版本与发布记录，其生命周期 SHALL 独立于任何训练作业：训练作业删除、失败或从未存在，SHALL NOT 影响已运行服务的状态。

**Traceability:** SERV-001, AI-010, COMPUTE-001, A53-14

#### Scenario: 外部已有模型直接服务
- **GIVEN** 一个已登记、已评测并已发布的 ModelRelease，且该租户从未提交过 AIJob
- **WHEN** 用户创建 ModelService
- **THEN** 平台无需创建 AIJob 即可部署该服务
- **AND** 服务仍绑定模型摘要、发布记录与运行时版本

#### Scenario: 训练作业删除不影响在线服务
- **GIVEN** 一个 ModelService 正在运行，其 ModelRelease 由某个 AIJob 的产出演化而来
- **WHEN** 该 AIJob 被删除或清理
- **THEN** ModelService 保持运行，引用关系不变
- **AND** 审计仍可回溯到原 AIJob 与产物摘要

### Requirement: [SERV-002] ServingProvider 能力声明与明确拒绝
ServingProvider SHALL 在其注册声明中给出：支持的模型格式与量化方式、Runtime 及版本范围、单机与多机拓扑、是否支持弹性、升级方式（原地、滚动或蓝绿）、流量能力（灰度、权重分流、镜像分流），以及不满足能力时的原因码。

平台 SHALL 在 ModelService 创建与变更时按声明校验请求。请求超出声明范围时 SHALL 明确拒绝并返回 `SERVING_CAPABILITY_UNSUPPORTED`，并指明缺少哪一项能力；SHALL NOT 静默降级为单机、忽略多机要求或跳过灰度。

ServingProvider SHALL NOT 声称其未声明的能力，SHALL NOT 在运行期扩展声明范围。

**Traceability:** SERV-002, SERV-003, PROV-011, HNB521-08, A53-14, A53-15

#### Scenario: 多机请求被单机 Provider 拒绝
- **GIVEN** 一个 ServingProvider 仅声明单机能力
- **WHEN** 用户提交 `replicas: 4` 且要求跨节点张量并行的 ModelService
- **THEN** 平台拒绝并返回 `SERVING_CAPABILITY_UNSUPPORTED`
- **AND** 说明缺失的是多机拓扑能力，不得降级为单机部署

#### Scenario: 不支持的模型格式在创建时暴露
- **GIVEN** 某 ServingProvider 声明支持 Safetensors 与 GGUF，不支持某专有格式
- **WHEN** 用户以该专有格式的 ModelRelease 创建服务
- **THEN** 在校验阶段即被拒绝，不得延迟到实例启动失败
- **AND** 返回原因码中列出支持的格式集合

### Requirement: [SERV-003] 不可变 Release 引用与受控变更
ModelService SHALL 支持不可变 ModelRelease 引用、运行时版本、资源声明、最小可用副本、灰度策略、回滚策略与下线策略。

变更 SHALL 通过新代次执行，SHALL NOT 原地修改已运行实例的模型引用或运行时版本。最小可用副本未达成时 SHALL 报告为未就绪并标注实际就绪数，SHALL NOT 以部分副本就绪宣称服务可用。

回滚 SHALL 指向先前的完整代次（含其 Release 与运行时版本），SHALL NOT 仅回滚镜像而保留新版本的模型引用。

**Traceability:** SERV-003, AI-010, OP-010, A53-15

#### Scenario: 最小可用未达成不宣称可用
- **GIVEN** ModelService 声明最小可用 3 副本
- **WHEN** 仅 1 副本就绪且其余处于崩溃循环
- **THEN** 服务状态为未就绪并报告就绪数 1/3
- **AND** 不将流量路由到该服务的健康端点上宣称已可用

#### Scenario: 变更不原地改模型引用
- **GIVEN** 一个 4 副本的 ModelService 正在服务
- **WHEN** 用户将引用切换到新的 ModelRelease
- **THEN** 平台创建新代次并按声明策略逐步替换，旧代次在替换完成前保持可服务
- **AND** 已运行实例的加载物在替换前不改变

### Requirement: [SERV-004] 推理入口复用 Gateway 治理
推理入口 SHALL 复用平台 Gateway 的认证、授权、限流、重试、熔断、审计与策略归属。模型感知路由（按模型名、版本或租户权重分流）MAY 作为可选能力启用。

平台 SHALL NOT 为推理单独建立与 Gateway 平行的认证与审计链路。路由、认证、限流与审计的变更 SHALL 有统一策略归属，且 SHALL 留下可审计记录。

普通业务流量 SHALL NOT 因服务推理而进入推理数据面（与 `AI-003` 一致）。

**Traceability:** SERV-004, AI-003, AI-GW-01, AI-GW-03, HNB521-08

#### Scenario: 推理流量不绕过既有治理
- **GIVEN** 某租户对 Gateway 配置了限流与审计策略
- **WHEN** 该租户通过推理入口发起请求
- **THEN** 请求经同一 Gateway 执行限流与审计
- **AND** 不得因推理入口而绕过上述策略

#### Scenario: 模型感知路由可关闭
- **GIVEN** 部署未启用模型感知路由
- **WHEN** 请求携带模型名与版本头
- **THEN** 请求按常规路由规则转发
- **AND** 不因缺少模型感知能力而拒绝请求

### Requirement: [SERV-005] 弹性判据与缩容排空
弹性 SHALL 支持请求速率、并发数、队列长度、TTFT、TPOT、KV Cache 占用与加速器指标中的适用组合，并按 ServingProvider 声明选择可用信号。

扩容 SHALL NOT 仅以 CPU 或 GPU 利用率作为唯一判据。所用信号不可用或延迟超过阈值时，平台 SHALL 报告弹性为降级并说明缺失信号，SHALL NOT 静默退化为按利用率伸缩。

缩容 SHALL 先排空在途请求再终止实例；实例 SHALL NOT 在持有未完成请求时被直接终止。

**Traceability:** SERV-005, SERV-006, OBS-001, A53-15

#### Scenario: 仅利用率的扩容判据被拒
- **GIVEN** 一个 ModelService 仅声明 GPU 利用率作为扩容信号，且该 Provider 声明支持队列与 TTFT
- **WHEN** 保存弹性策略
- **THEN** 平台拒绝并说明须至少包含一项请求侧信号
- **AND** 不将"利用率低"解释为无需扩容

#### Scenario: 缩容排空在途请求
- **GIVEN** 队列中仍有未完成请求且触发缩容
- **WHEN** 平台决定移除一个实例
- **THEN** 该实例先停止接受新请求并完成在途请求后再终止
- **AND** 被中断请求数计入观测并可审计

### Requirement: [SERV-006] 推理可观测与故障恢复验证
平台 SHALL 提供 TTFT、TPOT、吞吐、队列深度、错误率、模型加载时长、Token 用量与推理成本观测，并按模型与租户维度归属成本。

平台 SHALL 验证长请求排空与推理实例故障恢复；容量评估 SHALL 使用实测值，SHALL NOT 仅引用声明值。高频指标 SHALL 进入时序系统，Read Model SHALL 只保存索引与摘要（与 `READ-001` 一致）。

**Traceability:** SERV-006, OBS-001, OBS-002, READ-001, A53-15

#### Scenario: 长请求在滚动升级中不被打断
- **GIVEN** 一个持有长时间流式响应的推理实例
- **WHEN** 触发滚动升级
- **THEN** 该实例完成在途流式响应或在其声明的 drain 时限内被排空后再终止
- **AND** 被强制中断的流式响应计入错误并标注原因

#### Scenario: 高频指标不入投影
- **GIVEN** 一个每秒产生大量 Token 与延迟指标的服务
- **WHEN** 这些指标被采集
- **THEN** 明细进入时序系统，Read Model 只保存聚合摘要与索引
- **AND** 不因指标写入而增加内核事务库负载
