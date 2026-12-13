## MODIFIED Requirements

### Requirement: [RT-001] 运行目标分类
平台 SHALL 以 KubernetesTarget、ContainerEngineTarget 和 EdgeRuntimeTarget 作为三类容器执行目标；ExternalServiceConnector SHALL 仅表示外部服务绑定，不得执行容器部署。

集群 Read Model、集群列表、集群详情和集群节点接口 SHALL 仅接受 `targetKind` 为 `KubernetesTarget` 或 `EdgeRuntimeTarget` 的目标。`ContainerEngineTarget` SHALL 作为独立运行时目标展示和管理，SHALL NOT 被投影为集群，也 SHALL NOT 复用 Kubernetes 集群节点模型。服务端 SHALL 在数据库查询和计数边界执行该分类过滤，而不是依赖客户端隐藏不符合条件的目标。

本期 SHALL 仅实施与认证上述三类目标。新增运行时类型、更换管理底座或以独立裸金属门户提供供给 SHALL NOT 通过普通 change 引入，SHALL 先经独立架构决议、需求论证与认证矩阵。裸金属节点供给 SHALL 通过既有 RuntimeTarget 的供给层接入，SHALL NOT 建立平行事实源或第二套节点账本。该约束为本期范围限定，SHALL NOT 被解释为架构永久禁止；同时 SHALL NOT 预建虚拟化或未认证运行时的专用接口。

**Traceability:** EDGE-01, GOV-05, UX-021, RT-002

#### Scenario: 绑定外部数据库
- **GIVEN** 用户选择一个云数据库 Connector
- **WHEN** 应用创建绑定
- **THEN** 平台只生成连接绑定而不尝试部署数据库容器
- **AND** 对象类型在 Read Model 中保持可区分

#### Scenario: 查询集群列表
- **GIVEN** 同一租户拥有 KubernetesTarget、EdgeRuntimeTarget 和 ContainerEngineTarget
- **WHEN** 用户查询集群 Read Model
- **THEN** 结果和精确总数仅包含 KubernetesTarget 与 EdgeRuntimeTarget
- **AND** ContainerEngineTarget 仅可从独立运行时目标接口查询

#### Scenario: 以普通 change 新增第四类运行目标
- **GIVEN** 一个提案要求新增第四类 RuntimeTarget
- **WHEN** 该提案以普通 change 形式提交
- **THEN** 平台拒绝该提案并指向独立架构决议流程
- **AND** 不得以"Provider 已实现"作为类型扩展的依据

#### Scenario: 裸金属节点供给
- **GIVEN** 客户需要为通算或智算提供裸金属节点
- **WHEN** 平台开放该供给能力
- **THEN** 该能力通过既有 RuntimeTarget 的供给层表达
- **AND** 不产生独立业务门户、平行事实源或第二套节点账本
