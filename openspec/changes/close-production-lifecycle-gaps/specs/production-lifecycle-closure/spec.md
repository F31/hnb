## ADDED Requirements

### Requirement: [PLC-001] 生产闭环登记、证据分级与失败关闭
平台 SHALL 维护一份 Git 管理的生产闭环登记表，覆盖本变更全部 Requirement、当前状态、owner、门禁、证据和 blocker。状态只允许 `functional`、`partial`、`blocked`、`done`；只有绑定正式 release lock、镜像 digest、目标 UID、真实 3 AZ/Ubuntu 环境和 production 报告的 `done` 才能用于生产声明。`functionalTest=true`、kind、fixture、mock、synthetic release、同机 registry 或联网环境结果 SHALL NOT 提升为 production 证据。任一必需门未关闭时，平台 SHALL 返回稳定 blocker 并保持 `productionAuthorized=false`。

**Traceability:** PRODCLOSE-001, PRODCLOSE-005, GOV-002

#### Scenario: lab 或 functional 证据被用于生产
- **GIVEN** 登记条目只有 kind/functional 证据
- **WHEN** 计算生产发布资格
- **THEN** 平台将该条目保持为 functional/partial
- **AND** 输出未关闭门和 `productionAuthorized=false`

#### Scenario: 缺少证据却标记 done
- **GIVEN** 登记条目没有正式 release digest、目标 UID 或报告
- **WHEN** 校验登记表
- **THEN** 校验失败并拒绝发布

### Requirement: [PLC-002] 生产环境、拓扑与基础设施门
平台 SHALL 在生产声明前验证 3 个独立故障域、3 control-plane、至少 3 worker、Harbor HA（2+ 实例与受信 backing）、受信 CA/DNS、单一默认 StorageClass、accepted GatewayClass、≥3 台 4GB 边缘和批准容量。仅有 3 台同区主机、单实例 Harbor、无默认 StorageClass 或无 accepted GatewayClass SHALL 保持环境门 blocked。

**Traceability:** PRODCLOSE-003, GOV-001, ICHB-001

#### Scenario: 单区三主机伪装成 3 AZ
- **GIVEN** 三台控制面位于同一故障域
- **WHEN** 执行生产预检
- **THEN** 预检返回独立故障域不足并阻塞 HA/GA
- **AND** 不生成生产 HA 证据

#### Scenario: Harbor 单实例
- **GIVEN** Harbor 只有一个 ready endpoint
- **WHEN** 申请生产发布
- **THEN** Harbor HA 门保持 blocked
- **AND** 报告单点故障影响

### Requirement: [PLC-003] 正式发布、离线闭包与供应链门
平台 SHALL 使用正式 release lock、digest-pinned Chart/CLI/镜像/迁移/OS 依赖、SBOM、CVE 门、镜像签名和离线 bundle。生产包 SHALL NOT 包含 `skip_verify`、public project、lab tunnel、root agent 或公网 fallback。Harbor 证书、robot 凭据和离线 package key SHALL 支持轮换、撤销和过期 fail-closed。

**Traceability:** SEC-001, SEC-003, GOV-004, PRODCLOSE-002

#### Scenario: 离线包缺物料或摘要不符
- **GIVEN** lock 中的镜像、迁移或 OS 包未进入 bundle
- **WHEN** 执行 verify/install
- **THEN** 平台在节点写入前失败并列出缺失项
- **AND** 不尝试公网下载

#### Scenario: 生产包保留 skip_verify 或 public project
- **GIVEN** release 物料包含跳过 TLS 校验或匿名 Harbor 项目
- **WHEN** 执行发布门检查
- **THEN** 该 release 被拒绝进入 production
- **AND** 生成 blocker 报告

### Requirement: [PLC-004] 集群安装、升级、回滚与恢复的生产闭环
平台 SHALL 在真实 Ubuntu 24.04/amd64、正式 3 AZ/HA 环境和禁公网条件下完成正式离线包安装、升级、回滚和整组恢复。升级/回滚 SHALL 校验目标 lock、备份、迁移可逆性、PVC/re-backing 条件；不可逆迁移、PVC 缩容和 re-backing SHALL 在 plan 阶段拒绝。恢复 SHALL 使用完整 manifest（PG、JetStream、身份/撤销、制品摘要、业务卷）并在隔离目标验证登录、读写、幂等/fencing 和业务探针。synthetic target lock、kind 集群或同机 registry 不得作为生产证据。

**Traceability:** PRODCLOSE-002, PUPG-001, PUPG-002, PUPG-003, OBS-009

#### Scenario: 使用 synthetic release 申请生产升级
- **GIVEN** 目标 lock 只改 Chart 版本且无正式发布身份
- **WHEN** 执行生产升级授权
- **THEN** 平台拒绝该 target lock 作为生产证据
- **AND** 保持 functional-only

#### Scenario: 回滚包含不可逆变更
- **GIVEN** 升级计划包含不可逆迁移、PVC 缩容或 re-backing
- **WHEN** 请求回滚
- **THEN** 平台在 plan 阶段失败并给出前向修复/整组恢复路径

#### Scenario: 整组恢复到隔离目标
- **GIVEN** 完整恢复 manifest 已通过校验
- **WHEN** 在隔离 3 AZ 目标执行恢复
- **THEN** 业务登录、读写、消息幂等和撤销版本校验通过
- **AND** 记录实际 RTO/RPO 和业务影响

### Requirement: [PLC-005] 节点生命周期闭环
平台 SHALL 通过真实 BFF/Operation 支持节点加入/join、cordon、drain、remove、replace 和滚动 OS/Kubernetes 升级，并对 node-add/upgrade 动作登记未过期 conformance。节点动作 SHALL 校验目标 UID、节点身份、权限、SSH SecretReference、已有节点不重复 init、workload 迁移和失败补偿。未实现的节点动作 SHALL 返回 `UNSUPPORTED`，不得只记录目标版本或依赖手工 CLI。

**Traceability:** PRODCLOSE-004, RT-001, RT-003, PROV-005

#### Scenario: 节点加入
- **GIVEN** LiteHA 目标为 FRESH，node-add conformance 有效
- **WHEN** 运维提交新 worker 和 SSH SecretReference
- **THEN** 节点 Ready，已有节点不重复 init
- **AND** Portal 显示 Operation 进度和失败恢复路径

#### Scenario: 节点 drain/remove
- **GIVEN** 节点上有可迁移 workload 且目标健康
- **WHEN** 执行 drain/remove
- **THEN** workload 迁移/驱逐完成，节点删除且审计记录完整
- **AND** 失败时不产生半删除状态

### Requirement: [PLC-006] 边缘生命周期闭环
平台 SHALL 支持 EdgeGroup 创建、批量 enrollment/re-enrollment、断连重连、离线缓存、退役和旧 generation fencing；生产 edge SHALL 使用受信 TLS、非 root agent、最小 RBAC，不得依赖 hostNetwork/host-local forward 或手工 bootstrap。KubeEdge 节点 SHALL NOT 重复部署 HNB Agent。

**Traceability:** PRODCLOSE-004, ERT-001, ERT-002, ERT-003

#### Scenario: 边缘批量重入网
- **GIVEN** EdgeGroup 有多个已撤销/过期节点
- **WHEN** 执行批量 re-enrollment
- **THEN** 新 generation 生效，旧 agent 被 fencing
- **AND** 断连缓存策略和退役状态可见

#### Scenario: 边缘退役
- **GIVEN** 边缘节点仍需保留审计但不再承载业务
- **WHEN** 执行退役
- **THEN** 节点退出调度、凭据撤销、租户/目标状态更新
- **AND** 不删除审计事实

### Requirement: [PLC-007] 网络生命周期闭环
平台 SHALL 通过真实 BFF/Provider 支持 CNI 安装/升级、Gateway/HTTPRoute、NetworkPolicy、DNS/TLS 配置和入口诊断。所有网络动作 SHALL 经过 Provider、conformance、tenant/target 权限校验和 Operation 审计；未实现动作 SHALL 返回 `UNSUPPORTED`，Portal SHALL NOT 展示 fixture 数据或伪造成功。生产网络 SHALL 使用受信证书并保留回滚路径。

**Traceability:** PRODCLOSE-004, GW-001, GW-003, GW-005

#### Scenario: Gateway/HTTPRoute 生命周期
- **GIVEN** 目标有 accepted GatewayClass 和受信证书
- **WHEN** 创建/更新 HTTPRoute 并执行入口诊断
- **THEN** Provider 应用变更，诊断返回真实状态
- **AND** 失败时回滚到前一路由

#### Scenario: 未实现网络动作
- **GIVEN** 目标网络后端未提供该动作
- **WHEN** Portal 提交或展示该动作
- **THEN** BFF 返回 `UNSUPPORTED` 和原因
- **AND** 页面不显示 fixture 成功状态

### Requirement: [PLC-008] 存储生命周期闭环
平台 SHALL 支持 StorageClass 供给、PVC 创建/扩容、快照/克隆、快照恢复、删除/保留、retained-volume 清洗和回收，并观测 HLVM/TopoLVM 容量、健康、SMART 降级。存储动作 SHALL 校验 target ownership、StorageClass UID、PVC 版本、保留策略和 Provider conformance；fixture/mock/只读 inventory SHALL NOT 作为生产生命周期证据。

**Traceability:** PRODCLOSE-004, STO-001, STO-002, STO-004, STO-006

#### Scenario: PVC 扩容
- **GIVEN** StorageClass 允许扩容且 PVC 版本匹配
- **WHEN** 执行扩容 intent
- **THEN** PVC 扩容完成且 workload 可继续运行
- **AND** 失败时保留原容量并报告原因

#### Scenario: 快照恢复与 retained volume
- **GIVEN** 有效快照和 Released Retain PV
- **WHEN** 执行恢复/清洗/回收
- **THEN** 数据恢复或卷清洗通过校验
- **AND** 删除/保留策略与审计一致

#### Scenario: HLVM 健康降级
- **GIVEN** collector 报告容量/健康/SMART 降级
- **WHEN** Portal/API 读取存储状态
- **THEN** 显示降级和受影响卷
- **AND** 不把 Unknown 显示为 Healthy

### Requirement: [PLC-009] 监控、告警、SLO 与运维闭环
平台 SHALL 部署/接入 Prometheus、Alertmanager、Grafana 和日志后端，并以受信身份生成租户/目标标签。告警 SHALL 覆盖 Node NotReady、target STALE、PVC/磁盘、证书、CNI、Provider 错误、Outbox/JetStream 积压、PG/NATS/Harbor 故障。Portal SHALL 提供告警确认/认领/静默/跳转和 SLO dashboard（错误预算、容量、证书到期）；后端不可用时 SHALL 显示 `Unknown`。安装、升级、回滚、节点替换、Harbor/离线恢复 SHALL 有可演练 runbook。

**Traceability:** OBS-001, OBS-003, OBS-005, OBS-007, OBSLOOP-002

#### Scenario: Provider 错误与积压告警
- **GIVEN** Provider 错误率或 Outbox/JetStream 积压超过阈值
- **WHEN** 告警规则评估
- **THEN** 生成可行动告警并关联资源、Operation、日志/指标和 runbook
- **AND** Portal 告警中心可见

#### Scenario: 监控后端不可用
- **GIVEN** Prometheus/日志后端不可达
- **WHEN** Portal 读取健康/SLO
- **THEN** 显示 `Unknown` 和原因
- **AND** 不显示伪造健康

#### Scenario: Runbook 演练
- **GIVEN** 已发布安装、回滚、Harbor 故障和离线恢复 runbook
- **WHEN** 非实现者按 runbook 演练
- **THEN** 记录耗时、人工步骤和偏差
- **AND** 未通过项回写 closure register

### Requirement: [PLC-010] 安全、Conformance、非实现者复装与 GA 门
平台 SHALL 在生产发布前完成外部安全审计、SBOM/CVE/镜像签名复核、租户隔离/RBAC/Secret/供应链负向测试、有效 conformance 和非实现者仅凭正式离线包/runbook 的复装。GA SHALL 只对实测矩阵开放；任一 P0/G0–G6 门、外部审计或非实现者复装未关闭时 SHALL 保持生产候选，不得声明生产就绪。

**Traceability:** SEC-002, SEC-004, PROV-006, PROV-008, GOV-003

#### Scenario: conformance 过期
- **GIVEN** 某生产动作的 conformance 已过期或绑定旧镜像摘要
- **WHEN** 请求该动作
- **THEN** 平台阻断并返回过期原因
- **AND** 不允许用旧证据继续生产

#### Scenario: 缺少外部安全审计
- **GIVEN** 功能、HA 和离线证据已完成，但外部安全审计未执行
- **WHEN** 申请 GA
- **THEN** 发布保持生产候选
- **AND** 列出未关闭门和负责人

#### Scenario: 非实现者复装
- **GIVEN** 正式离线包和 runbook 已发布
- **WHEN** 非实现者从零复装并复验节点/网络/存储/监控
- **THEN** 记录成功、耗时、人工步骤和偏差
- **AND** 任何需要实现者补步骤的项保持 blocked
