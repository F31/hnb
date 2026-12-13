# model-serving Specification

## Purpose

定义模型推理服务的运行契约：从已发布模型创建服务、ServingProvider 能力声明与拒绝、部署与变更策略、入口治理归属、弹性判据与推理可观测、资源估算与实测校准、权重缓存与分发分层、Benchmark 与性能知识。

本 capability **不**定义模型如何被制作、评测、审批与发布（归 `ai-extension` 的 `AI-010`），**不**定义模型对象目录与引用约束（归 `AI-002`），**不**定义训练作业（归 `ai-workload`），也**不**规定具体 ServingProvider 的实现选型（KServe 等是可替换实现，不是规格要求）。

## Requirements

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

### Requirement: [SERV-009] 资源估算与实测校准

资源估算 SHALL 输出候选配置、上下界、假设、未知项与拒绝原因，SHALL NOT 只输出单一数值。输入缺失时 SHALL 显式列为未知项，SHALL NOT 以默认值填充后当作已知条件。

估算 SHALL 使用 `TENANT-011` 已声明的资源单位（`VRAM` 为 MiB、`GPU` 为整卡数、`VGPU` 为 1–100 百分比），SHALL NOT 引入第二套资源单位或隐式换算。

逐设备需求 SHALL 按引擎实际分片方式（TP/PP/DP/EP）分别计算，SHALL NOT 以「总需求除以卡数」推定任一设备的需求。

估算 SHALL NOT 作为部署的硬性门禁：仅当**下界**已超出物理上限时才 MAY 拒绝并给出理由；估算服务不可用时 SHALL 允许已认证配置按手动方式提交，SHALL NOT 因其不在线而阻塞部署。

估算结果 SHALL 标注校准来源（基础理论、Runtime 专用、历史证据、实际启动或 Benchmark）与证据时效。跨配置复用历史证据时 SHALL 标注差异，SHALL NOT 将缺少版本键的旧数据当作有效证据。

估算 SHALL NOT 替代运行时信号：启动前预测 SHALL NOT 单独作为弹性或扩缩容决策依据。

**Traceability:** SERV-009, HNB53-D09, HNB53-R10, A53-09, TENANT-011, COMPUTE-001, SERV-002

#### Scenario: 估算输出必须带假设与未知项

- **GIVEN** 目标模型使用 MLA 结构，而引擎版本未提供该结构的专用估算
- **WHEN** 平台给出资源估算
- **THEN** 输出包含上下界、已用假设，并把 MLA 相关显存列为未知项
- **AND** 不得以基础理论值充当确定结论

#### Scenario: 逐卡需求不得用总量均分

- **GIVEN** 一个采用流水线并行的模型配置，各段包含的层与附属结构不同
- **WHEN** 计算每张卡的需求
- **THEN** 平台按各段实际内容分别给出需求，并指出峰值所在设备
- **AND** 不得用总需求除以卡数作为每卡需求

#### Scenario: 估算不在线不阻塞已认证配置

- **GIVEN** 一个已认证的模型与资源配置组合，且估算服务当前不可用
- **WHEN** 用户提交部署
- **THEN** 平台按手动配置受理并继续部署流程
- **AND** 不得因缺少估算结果而拒绝该部署

#### Scenario: 仅下界超限才拒绝

- **GIVEN** 估算给出某配置的需求区间，下界未超出可用显存而上界超出
- **WHEN** 平台评估该配置
- **THEN** 平台不拒绝部署，但提示上界风险与可能失败的环节
- **AND** 不得以「上界超限」直接判定不可部署

#### Scenario: 陈旧证据须标注时效与差异

- **GIVEN** 估算引用了半年前在该设备上采集的历史证据，而驱动版本已升级
- **WHEN** 输出估算结果
- **THEN** 平台标注证据采集时间与驱动差异，并标记需重验
- **AND** 不得将该证据当作当前配置的有效依据

#### Scenario: 估算不得作为弹性依据

- **GIVEN** 某服务启动前估算显示资源余量充足，但运行中请求队列持续积压
- **WHEN** 弹性控制器决策是否扩容
- **THEN** 扩容决策依据请求侧信号与实际观测，不依据启动前估算
- **AND** 不得因估算显示「余量充足」而拒绝扩容

### Requirement: [SERV-010] 权重缓存与分发分层

模型权重分发 SHALL 支持制品源、集群级缓存与节点本地缓存的可选分层组合，各层 SHALL 暴露容量、命中、淘汰、回源与摘要校验状态。

缓存条目 SHALL 绑定 `ModelRelease` 引用的不可变 `ModelArtifact` 摘要。摘要不匹配时 SHALL 视为未命中并回源，返回 `WEIGHT_CACHE_DIGEST_MISMATCH`，SHALL NOT 用该内容启动服务。

权重缓存 SHALL NOT 与 `AI-008` 的数据缓存共用同一对象或同一淘汰策略：数据缓存可按下发顺序淘汰、代价为回源延迟；权重缓存 SHALL 保护当前存在运行实例或待启动实例引用的版本不被自动淘汰。淘汰原因的报告中 SHALL 能区分「无引用」「超限」「摘要失效」。

缓存命中 SHALL 仅作为**软放置目标**：SHALL NOT 为提升命中率而突破故障域、资源硬约束或租户隔离，硬约束冲突时 SHALL 放弃命中并回源。

运行时 KV Cache SHALL NOT 被视为权重缓存的下一层。跨请求共享 KV SHALL 默认关闭，仅在引擎版本一致、租户隔离、网络与路由正确、数据清除四项均经验证后才 MAY 启用。

冷启动与热启动 SHALL 分别记录为可区分证据：热为命中且未回源，冷为完整回源且摘要校验通过。SHALL NOT 用单一启动耗时混淆两者。

预热 SHALL 属管理动作并 MAY 经 Operation 执行；逐块拉取、淘汰与指标上报 SHALL NOT 进入 Operation。缓存层不可用时 SHALL 降级为直接回源并暴露该状态，SHALL NOT 使模型服务被判定为不可用。

**Traceability:** SERV-010, SERV-003, AI-002, AI-008, STO-001

#### Scenario: 摘要不匹配不得启动服务

- **GIVEN** 节点本地缓存中存在某 `ModelArtifact` 摘要的副本，但内容已被替换
- **WHEN** 一个 ModelService 使用该副本启动
- **THEN** 平台判定为未命中并回源，返回 `WEIGHT_CACHE_DIGEST_MISMATCH`
- **AND** 不得以该缓存内容启动服务实例

#### Scenario: 被引用版本不被自动淘汰

- **GIVEN** 某模型版本的节点缓存占用已超限额，而该版本仍有运行中的推理实例引用
- **WHEN** 缓存执行自动淘汰
- **THEN** 该版本不被淘汰，淘汰继续作用于无引用的其他版本
- **AND** 淘汰报告中列出「因被引用而跳过」的版本清单

#### Scenario: 命中不得突破硬约束

- **GIVEN** 仅有一个节点缓存了目标模型权重，但该节点不满足租户隔离或故障域约束
- **WHEN** 为 ModelService 选择放置节点
- **THEN** 平台放弃缓存命中，改在其他满足硬约束的节点启动并回源
- **AND** 不得为利用命中而放宽隔离或故障域要求

#### Scenario: 冷热启动分别记录

- **GIVEN** 同一个模型在两次重启中，一次命中节点缓存、一次需要完整回源
- **WHEN** 查看启动证据
- **THEN** 两次分别标记为热启动与冷启动，并各自记录耗时与是否回源
- **AND** 不得合并为一个「启动耗时」指标

#### Scenario: 缓存层不可用降级为回源

- **GIVEN** 集群级权重缓存不可达，但制品源正常
- **WHEN** 启动一个 ModelService
- **THEN** 平台从制品源直接回源并成功启动，同时暴露缓存层不可用状态
- **AND** 不得因缓存层故障将模型服务判定为不可用

### Requirement: [SERV-011] Benchmark 与性能知识

Benchmark SHALL 作为任务型能力提供，SHALL NOT 新增常驻控制面、第二套状态定义或第二条提交/取消路径。其提交与取消 SHALL 走 `JOB-003` 的短 Operation，其运行态 SHALL 映射到 `JOB-003` 的既有状态集（`Queued`/`Running`/`Recovering`/`Succeeded`/`Failed`），SHALL NOT 引入新的运行态枚举。

Benchmark SHALL 使用 `JOB-001` 已声明的任务类型承载，SHALL NOT 为它扩展 `task` 枚举或新增专用作业对象；其专属参数 SHALL 经 `runtimeConfig` 传递。

Benchmark SHALL 仅在明确授权的测试环境或目标执行，未授权时返回 `BENCHMARK_ENV_NOT_AUTHORIZED`。对生产服务发起主动压测或直接应用调优参数 SHALL 被拒绝并返回 `BENCHMARK_PROD_WRITE_DENIED`；生产服务 SHALL 仅做被动观测与建议。

结果 SHALL 记录请求分布与输入输出长度、并发、模型与芯片与驱动与引擎及配置的 digest、TTFT/TPOT/P99、吞吐、功耗、成本、失败率与置信区间。缺失置信区间或失败率的结果 SHALL NOT 被视为可复用证据。

成功判据 SHALL 为满足 SLO 的有效吞吐与成本，SHALL NOT 以单一 GPU 利用率判定。

性能知识 SHALL 以完整键索引：模型摘要 × 设备与拓扑 × 驱动与固件 × 引擎版本 × 精度与并行 × 负载分布 × 参数。任一维度缺失或不同时 SHALL NOT 直接复用，SHALL 标注差异并触发重验；SHALL NOT 跨芯片无依据外推。

调优输出 SHALL 为建议或候选配置。将其应用到正式服务 SHALL 经人员授权并通过 Operation 执行，SHALL NOT 由 Benchmark 任务自行改写运行中的服务配置。

**Traceability:** SERV-011, SERV-005, SERV-006, JOB-001, JOB-003, COMPUTE-001

#### Scenario: 生产环境拒绝主动压测

- **GIVEN** 一个正在承载在线请求的生产 ModelService
- **WHEN** 用户尝试对其发起 Benchmark 压测任务
- **THEN** 平台拒绝并返回 `BENCHMARK_PROD_WRITE_DENIED`
- **AND** 不得以「只跑很短时间」或「低并发」为由放行

#### Scenario: 未授权环境拒绝执行

- **GIVEN** 某个目标集群未被标记为 Benchmark 授权环境
- **WHEN** 提交 Benchmark 任务
- **THEN** 平台拒绝并返回 `BENCHMARK_ENV_NOT_AUTHORIZED`
- **AND** 不得默认任意集群均可执行压测

#### Scenario: 不为 Benchmark 扩展任务类型

- **GIVEN** 平台已有 `JOB-001` 声明的任务类型集合
- **WHEN** 引入 Benchmark 能力
- **THEN** Benchmark 以既有任务类型承载，并通过 `runtimeConfig` 传递压测参数
- **AND** 不得为它新增专用作业对象或扩展 `task` 枚举

#### Scenario: 复用近似配置须标注差异

- **GIVEN** 性能知识库中存在同模型但与当前引擎版本不同的历史结果
- **WHEN** 为当前部署给出参数建议
- **THEN** 建议中标注引擎版本差异并标记该证据需重验
- **AND** 不得将该历史结果直接作为当前配置的有效证据

#### Scenario: 缺置信区间不得作为证据

- **GIVEN** 一次 Benchmark 只记录了平均吞吐，未记录失败率与置信区间
- **WHEN** 该结果被引用为部署依据
- **THEN** 平台将其标记为不完整证据并拒绝用于自动建议
- **AND** 不得以平均值代表该配置的稳定表现

#### Scenario: 不跨芯片外推

- **GIVEN** 同一模型在一种加速卡上有完整 Benchmark 结果
- **WHEN** 为另一种架构的加速卡生成参数建议
- **THEN** 平台不按算力或显存带宽比例折算给出确定性建议
- **AND** 须在该设备上重新执行 Benchmark 或明确标注为未验证

#### Scenario: 调优结果不直接改写运行中服务

- **GIVEN** 一次 Benchmark 得出更优的并发与批处理参数
- **WHEN** 该结果被采纳
- **THEN** 平台生成候选配置变更，经人员授权后以 Operation 执行
- **AND** Benchmark 任务不得直接修改运行中 ModelService 的配置
