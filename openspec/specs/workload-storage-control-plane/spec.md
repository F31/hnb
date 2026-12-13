# workload-storage-control-plane

## Purpose
定义工作负载存储驱动、后端系统、服务规格、StorageClass 映射、容量健康和受治理操作，使平台管理员统一管理异构存储供给，并使应用管理员仅消费经过授权的 Kubernetes 存储抽象。存储接入按「接入机制（CSI / 原生协议客户端）× 访问形态（块 / 文件 / 对象）」两维建模，不以访问形态推定接入机制；配额与 QoS 是否强制须以后端生效证据判定，「仅记账」与「已强制」不得混同。

## Requirements

### Requirement: [STO-001] 分离的工作负载存储领域模型
平台 SHALL 分别建模驱动包、驱动安装、存储后端、工作负载存储服务和 StorageClass Binding，SHALL NOT 使用单一类型字段加任意 JSON 替代其独立身份、作用域和生命周期。

**Traceability:** HNB-STO-01, RT-003, PROV-005

#### Scenario: 同一驱动连接多个后端
- **GIVEN** 一个 CSI 驱动安装已就绪
- **WHEN** 平台接入两个独立存储后端
- **THEN** 平台保留一个驱动安装和两个独立 StorageBackend
- **AND** 每个后端具有独立健康、SecretReference 和服务列表

### Requirement: [STO-002] 存储服务与集群映射
WorkloadStorageOffering SHALL 使用结构化公共能力描述业务服务，并通过 StorageClassBinding 显式映射到特定 RuntimeTarget 的 StorageClass UID/resourceVersion；平台 SHALL 支持一个 Offering 绑定多个集群。

**Traceability:** HNB-STO-02, RT-004

#### Scenario: 高性能服务映射到两个集群
- **GIVEN** 租户有一个高性能块存储 Offering
- **WHEN** 管理员导入两个集群的不同 StorageClass
- **THEN** 平台创建两个独立 Binding 并保留各自目标、UID、拓扑和同步状态
- **AND** 应用管理员仅看到被授权集群的可用服务

### Requirement: [STO-003] 真实容量与未知状态
容量、性能和健康数据 SHALL 包含来源、单位、observedAt 与新鲜度；来源无法提供值时平台 SHALL 使用 Elastic、Unknown 或 NotReported，SHALL NOT 显示为零或推断为健康。

**Traceability:** HNB-STO-03, OBS-001

#### Scenario: 云盘没有固定总容量
- **GIVEN** 云盘 Provider 只上报配额而不提供固定池容量
- **WHEN** Portal 展示容量总览
- **THEN** 总容量显示为 Elastic 或 NotReported
- **AND** 不把配额或零值冒充为后端总容量

### Requirement: [STO-004] 受治理的存储写操作
所有驱动安装、升级、卸载、Offering 绑定、StorageClass 变更、PVC 扩容和数据回收 SHALL 生成不可变 ExecutionPlan 与 Operation，并执行细粒度授权、预检、幂等、fencing、审计和观察后确认；Portal SHALL NOT 通过任意 Kubernetes proxy 报告写入成功。

**Traceability:** P1-WRITE-001, P1-WRITE-002, OP-007

#### Scenario: 扩容 PVC
- **GIVEN** Offering、驱动和 StorageClass 均声明支持扩容
- **WHEN** 授权用户提交 PVC 扩容意图
- **THEN** planner 固定目标、资源 UID/resourceVersion、Provider 和幂等键后创建 Operation
- **AND** 最终容量仅由后续观察事实确认

### Requirement: [STO-005] 禁止不安全通用 PV 回收
平台 SHALL NOT 把删除 PV claimRef 视为数据擦除或通用回收；Retain 卷的重新分配 SHALL 使用 Provider 专属清理证据或明确的手动释放工作流。

**Traceability:** HNB-STO-05, SEC-005

#### Scenario: Retain 卷仍含旧数据
- **GIVEN** 一个 Released PV 的后端未提供清理证据
- **WHEN** 用户尝试回收该卷
- **THEN** 平台拒绝自动重新分配并显示数据仍保留
- **AND** 不删除 claimRef 或将卷标记为可安全复用

### Requirement: [STO-006] 制品与对象存储边界
ArtifactStorageProfile SHALL 继续由 App Market 管理；普通对象桶服务 SHALL NOT 被表示为 StorageClass/PV/PVC，除非安装并声明了独立、通过 Conformance 的桶服务契约。

**Traceability:** ART-STO-10, HNB-STO-06

#### Scenario: 接入 MinIO 桶服务
- **GIVEN** 管理员接入一个 MinIO API
- **WHEN** Provider 未声明 Kubernetes 卷能力
- **THEN** 平台不创建 StorageClassBinding
- **AND** 桶服务通过独立 Connector/API 暴露

### Requirement: [STO-007] 通用存储后端接入与可配置映射

平台 SHALL 让管理员以配置方式接入存储后端，SHALL NOT 要求为每个新阵列发布新版本。接入 SHALL 以两个独立维度建模——**接入机制**（CSI 驱动、原生协议客户端、后端扩展接口）与**访问形态**（块、文件、对象）——SHALL NOT 用单一枚举把两者混为一谈。文件形态 MAY 通过 CSI 驱动接入，平台 SHALL NOT 因形态为文件而假定必须使用原生挂载。每类接入的连接参数、StorageClass 模板（存储池、协议、QoS、冗余策略）与容量档位 SHALL 可配置，SHALL NOT 硬编码厂商名或阵列型号。接入前 SHALL 以目标的能力快照校验驱动与特性可用性；校验不通过时 SHALL 在计划阶段拒绝并列出缺失项，SHALL NOT 创建半成品 PVC。对象形态的接入 SHALL 遵循 `STO-006` 的边界，SHALL NOT 被表示为 StorageClass、PV 或 PVC。

**Traceability:** STO-001, STO-002, STO-003, STO-004, STO-006, RT-003, TENANT-010

#### Scenario: 以配置接入新阵列
- **GIVEN** 一个已部署对应 CSI Driver 的目标集群
- **WHEN** 管理员以配置登记该阵列的存储池与 StorageClass 模板
- **THEN** 平台可基于模板动态供给 PVC
- **AND** 无需发布新版本

#### Scenario: 文件系统经 CSI 接入
- **GIVEN** 一个文件系统后端已提供 CSI 驱动且该驱动声明支持 ReadWriteMany
- **WHEN** 管理员把它登记为文件形态的存储服务
- **THEN** 平台经 CSI 路径供给，与其他 CSI 后端共享同一受治理写操作与容量上报链路
- **AND** 不额外引入绕过该链路的原生挂载旁路

#### Scenario: 后端能力缺失时拒绝
- **GIVEN** 目标能力快照中无对应 CSI 驱动或该驱动未声明所需访问模式
- **WHEN** 提交需要该形态存储的工作负载
- **THEN** 计划阶段拒绝并返回 `CAPABILITY_MISSING`，同时列出缺失的驱动或访问模式
- **AND** 不创建半成品 PVC

#### Scenario: 同一后端同时提供块与文件
- **GIVEN** 一个阵列同时提供块与文件两种访问形态
- **WHEN** 管理员登记两种形态的服务
- **THEN** 平台保留一个驱动安装与一个后端身份，创建两个独立 Offering
- **AND** 每个 Offering 的 StorageClass Binding 独立，健康与容量分别报告

#### Scenario: 对象形态不得表示为存储类
- **GIVEN** 管理员接入一个 S3 兼容对象存储
- **WHEN** 该后端的接入声明中无 Kubernetes 卷能力
- **THEN** 平台不创建 StorageClassBinding
- **AND** 对象服务按 `STO-006` 的独立接口暴露

#### Scenario: 模板变更不影响存量卷
- **GIVEN** 一个已被多个 PVC 使用的 StorageClass 模板
- **WHEN** 管理员调整该模板的 QoS 档或容量档位
- **THEN** 变更仅作用于此后新供给的 PVC
- **AND** 存量 PVC 的既有参数不被就地改写

### Requirement: [STO-008] 后端侧配额与 QoS 联动

平台 SHALL 区分**卷配额**与**后端侧配额**两种语义：卷配额由 CSI 卷容量表达并在 PVC 层面生效；后端侧配额（共享文件系统的目录配额、阵列卷配额）SHALL 通过后端配额接口设置，SHALL NOT 假定可由 CSI 达成。把「CSI 已接入」当作「配额已解决」SHALL 被视为违反本条——CSI 负责卷生命周期，不负责目录级配额。

平台 SHALL NOT 把「已提交配额请求」表述为「已强制生效」。强制生效 SHALL 有后端生效证据（后端读回值、配额对象 observed 状态或等效凭据）；证据缺失或未在观察窗口内出现时 SHALL 将该配额标注为「仅记账，无强制隔离」，SHALL NOT 标记为已强制。「仅记账」状态 SHALL 在看板与审计中如实反映，SHALL NOT 计入任何声称配额已强制的报表或验收结论。QoS（IOPS、带宽）约束 SHALL 仅在后端声明支持时启用，平台 SHALL NOT 在前端伪造限速结果或把未生效的档位显示为已生效。

**Traceability:** STO-003, STO-004, TENANT-011, PSCALE-004

#### Scenario: 共享文件系统设置目录配额
- **GIVEN** 一个团队共享的 NFS/Lustre 文件系统，且其阵列开放配额接口
- **WHEN** 为其分配目录配额
- **THEN** 平台调用后端配额接口设置该目录配额
- **AND** 超限写入按后端策略被拒绝或告警

#### Scenario: 配额接口不可用时诚实降级
- **GIVEN** 阵列未开放配额接口
- **WHEN** 申请存储配额
- **THEN** 平台标注为「仅记账，无强制隔离」
- **AND** 看板与审计中如实反映该状态

#### Scenario: 请求被接受但后端未生效
- **GIVEN** 后端对配额请求返回接受，但读回值仍为旧值
- **WHEN** 观察窗口结束仍无生效证据
- **THEN** 该配额状态为「仅记账」，并记录「请求已发出、未获证实」
- **AND** 不得因「接口返回成功」而标记为已强制

#### Scenario: 卷配额与目录配额并存
- **GIVEN** 同一后端上既有 PVC 卷容量约束，又有目录配额约束
- **WHEN** 展示该工作空间的存储约束
- **THEN** 两者分别报告各自语义与生效状态
- **AND** 不合并为单一「已限额」数字

#### Scenario: 后端不支持 QoS
- **GIVEN** 某后端未提供 QoS 接口
- **WHEN** 管理员为其设置 IOPS 档位
- **THEN** 平台拒绝或标注为不可执行
- **AND** 不把该档位显示为已生效

#### Scenario: 仅记账不进入强制类结论
- **GIVEN** 某工作空间的存储配额处于「仅记账」状态
- **WHEN** 生成配额强制性验收报表
- **THEN** 该工作空间不计入「已强制」统计
- **AND** 报表显式列出其降级原因

### Requirement: [STO-009] 工作空间存储配额动态供给
平台 SHALL 支持按工作空间（科研团队）动态调整存储配额，变更 SHALL 经 Operation 执行、受租户配额上限约束、并可回滚；缩容 SHALL 校验实际用量，SHALL NOT 导致数据不可访问。

**Traceability:** STO-002, OP-002

#### Scenario: 科研团队扩容
- **GIVEN** 一个工作空间当前配额 5 TiB，租户上限 50 TiB
- **WHEN** 申请提升到 12 TiB
- **THEN** 平台校验后经 Operation 调整并记录审计

#### Scenario: 缩容低于实际用量被拒绝
- **GIVEN** 工作空间实际占用 8 TiB
- **WHEN** 申请将配额降到 6 TiB
- **THEN** 平台拒绝并返回 `STORAGE_QUOTA_BELOW_USAGE`
- **AND** 不影响现有数据访问
