# read-model-contracts Specification

## Purpose

定义 Read Model 作为运行态事实投影的工程契约：投影写入的幂等、消费者背压、重放与重算、以及来源与延迟标识，并规定目标断连时必须返回 stale/unknown 而非伪造实时健康。本 capability 只约束"投影如何被生产与消费"，不定义被投影的业务状态机（`composition-operation`）、不定义各领域的状态字段（属对应领域 capability）、也不规定投影的存储选型。

## Requirements

### Requirement: [READ-001] Read Model 投影工程约束
Read Model SHALL 满足以下约束，且该约束适用于一切投影，不因领域而异：

投影事件 SHALL 携带目标 UID、对象 UID、generation、事件 ID、Provider 版本与采集时间；消费端 SHALL 幂等，并 SHALL 支持至少一次投递下的去重、乱序处理与重放。投影 SHALL 采用异步批量写入并具备背压与限流，SHALL NOT 反向阻塞目标 API Server 或其准入链路。

投影记录 SHALL 包含 `lastObservedGeneration`、`observedAt`、`source` 与 `lag`。当 `observedGeneration` 落后于当前 `generation`、数据超过时效阈值或来源断连时，读接口 SHALL 返回 stale 或 unknown 并标注时效，SHALL NOT 继续返回「健康」或「Ready」。

高频训练 step、日志、Token 与设备利用率指标 SHALL 进入时序或日志系统，Read Model SHALL 只保存索引与摘要，SHALL NOT 承载高频时序点。Portal SHALL NOT 直接穿透查询所有业务集群；受控的实时诊断通道 MAY 存在，但 SHALL 标明数据来源与是否实时。

**Traceability:** KERNEL-002, PROV-011, OBS-001, OBS-002

#### Scenario: 乱序事件不得回退状态
- **GIVEN** 投影已处理 generation 5 的状态
- **WHEN** 一条 generation 4 的事件因重投递晚到
- **THEN** 投影保持 generation 5 的状态
- **AND** 晚到事件被记录但不覆盖较新状态

#### Scenario: 断连时返回 unknown 而非健康
- **GIVEN** 某目标集群与中心断连已超过时效阈值
- **WHEN** Portal 查询其工作负载状态
- **THEN** 接口返回 unknown 或 stale 并标注最后观测时间与 lag
- **AND** 不得继续显示 Ready

#### Scenario: 投影反压不得阻塞目标
- **GIVEN** 某目标在短时间内产生大量状态事件
- **WHEN** 投影消费速度低于生产速度
- **THEN** 投影按背压策略丢弃可重建的中间态或延迟处理
- **AND** 目标 API Server 的写入与准入延迟不受影响

#### Scenario: 高频遥测不入投影
- **GIVEN** 一个训练作业每步上报 loss 与吞吐
- **WHEN** 这些指标进入观测链路
- **THEN** 时序点写入时序后端，Read Model 只保存作业级索引与摘要
- **AND** 内核事务库不承载逐 step 记录
