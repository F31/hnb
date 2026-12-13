# identity-tenancy

## Purpose
定义企业多租户体系中租户、项目、环境、身份、角色、权限与审批上下文在 API、事件、Provider 和可观测链路中的传播、隔离和最小凭据暴露行为；并定义默认拒绝基线下的系统例外与可审计放行，以及目标能力按版本与子特性协商（而非按版本号推导）的判定口径。

## Requirements

### Requirement: [TENANT-005] 租户上下文传播
平台 SHALL 在 API Gateway、Middleware、Service、Repository、Event、Audit、Provider 和 Observability 各层传播 Tenant ID、Project ID、Environment ID、Namespace ID、Actor ID 和 Correlation ID；Context SHALL 在请求入口由 Middleware 从 JWT 或 API Key 提取，注入 Go context，并在所有下游组件中自动可用。

**Traceability:** COMPUTE-001, KERNEL-018

#### Scenario: 跨组件请求追踪
- **GIVEN** 用户通过 API Gateway 发起部署请求
- **WHEN** 请求经过 API、Operation Engine、Provider 和 Runtime Driver
- **THEN** 每个阶段 Log 和 Span 均包含 Tenant ID、Project ID、Environment ID、Namespace ID 和 Correlation ID
- **AND** 审计记录可还原完整跨组件追踪

#### Scenario: 多 Namespace 环境部署
- **GIVEN** Production 环境包含 api、worker、cache 三个 K8s Namespace
- **WHEN** 用户发起部署到 Production 环境
- **THEN** 部署请求携带目标 Namespace ID
- **AND** Middleware 验证用户有该 Namespace 的操作权限

### Requirement: [TENANT-006] 跨租户访问控制中间件
平台 SHALL 实现 Tenant Context Middleware，在 API 请求处理前提取租户信息并验证访问权限；跨租户请求 SHALL 默认被拒绝，显式授权对象 SHALL 是唯一共享机制。

**Traceability:** KERNEL-018, TENANT-009

#### Scenario: 跨租户资源读取
- **GIVEN** 租户 A 用户持有租户 A 的 JWT
- **WHEN** 其尝试访问租户 B 的 Alert、Operation 或 Market Listing
- **THEN** Middleware 在路由匹配前拒绝请求
- **AND** 返回 403 Forbidden 并记录审计

### Requirement: [TENANT-007] RBAC 角色与权限
平台 SHALL 支持平台管理员、租户管理员、项目管理员、运维人员、发布者和只读用户六种角色，支持角色继承、权限矩阵和策略绑定，授权作用域 SHALL 支持 tenant/project/namespace 三级；高风险 Operation SHALL 绑定审批策略，进入 PendingApproval 状态。`user_roles` 表的变更 SHALL 触发 K8s RoleBinding 的自动同步。

**Traceability:** KERNEL-018, PAG-002

#### Scenario: 审批策略阻止高风险操作
- **GIVEN** 运维用户提交生产数据库切换 Operation
- **WHEN** 审批策略要求租户管理员审批
- **THEN** Operation 进入 PendingApproval
- **AND** 只有租户管理员审批后进入 Queued

#### Scenario: Namespace 级授权
- **GIVEN** 用户被授予 Project A 的 Namespace NS1 的 `operator` 角色
- **WHEN** 其尝试操作 Project A 的同环境下另一 Namespace NS2
- **THEN** 授权引擎拒绝该请求
- **AND** 返回 403 Forbidden

#### Scenario: 角色分配触发 K8s 同步
- **GIVEN** 平台管理员为用户授予 Project P1 的 `operator` 角色
- **WHEN** `user_roles` 表写入新记录
- **THEN** K8s RBAC Syncer 在 30 秒内在 P1 的所有 namespace 中创建 RoleBinding
- **AND** 同步结果记录在审计日志中

### Requirement: [TENANT-008] SecretReference 凭据管理
平台 SHALL 使用 SecretReference 格式引用凭据，格式为 `secret://tenant/{tenant_id}/{secret_name}`；凭据 SHALL 使用 AES-256-GCM 加密存储，仅平台凭据服务有解密权限；运行凭据 SHALL 由目标侧工作负载身份或平台凭据服务按最小权限解析。

**Traceability:** KERNEL-002, PAG-005

#### Scenario: 市场触发部署引用 Secret
- **GIVEN** 市场 Release 引用 `secret://tenant/t1/db-password`
- **WHEN** 平台生成 ExecutionPlan
- **THEN** 计划只包含 SecretReference 而不包含明文密码
- **AND** Provider 执行时通过工作负载身份获取实际凭据

### Requirement: [P1-ING-001] Unified Verified Identity Contract
Every protected platform entry point SHALL accept only a versioned identity
credential whose signature, algorithm, issuer, audience, expiry, not-before,
key identifier, subject, and subject type are verified against the same
approved claim profile. Verification failure SHALL stop processing before any
domain handler or repository access.

**Traceability:** P0-BASE-004, TENANT-005, TENANT-006

#### Scenario: Token was issued for a different audience
- **GIVEN** a correctly signed token whose audience does not include the HNB platform entry point
- **WHEN** the token is presented to a protected route
- **THEN** the request is rejected before the handler and the reason is recorded without logging the token

### Requirement: [P1-ING-002] Trusted Context Derivation and Header Sanitization
The trusted ingress SHALL derive subject and tenant context from verified
claims and authorized membership, SHALL remove or overwrite inbound identity
headers, and SHALL propagate a typed context to downstream code. A caller
supplied tenant, user, role, permission, or approval value SHALL NOT become
authoritative identity.

**Traceability:** P0-BASE-004, TENANT-005

#### Scenario: Caller spoofs tenant and user headers
- **GIVEN** a valid tenant-A token and caller-supplied headers naming tenant B and another user
- **WHEN** the request crosses trusted ingress
- **THEN** downstream code receives only the verified tenant-A subject context and the spoofed values cannot influence authorization

### Requirement: [P1-ING-003] Scope-Aware Fail-Closed Authorization
Every protected operation SHALL be authorized using subject, tenant,
resource kind, resource identifier, action, and applicable
project/environment/namespace scope. Missing policy data, unavailable policy
evaluation, or scope mismatch SHALL deny the operation, and repositories SHALL
apply the same tenant boundary used by the decision.

**Traceability:** TENANT-006, TENANT-007, P0-BASE-004

#### Scenario: Subject has permission in a different namespace
- **GIVEN** a subject may read pods in namespace A but has no grant in namespace B
- **WHEN** the subject requests a pod in namespace B
- **THEN** authorization denies the request and no namespace-B repository or target query is performed

### Requirement: [P1-ING-004] Audience-Restricted Service Identity
Service-to-service calls SHALL use an authenticated workload or service
identity restricted to the intended audience and action. Services SHALL NOT
trust network location, shared caller-controlled headers, or unrestricted
replayed end-user tokens as service authentication.

**Traceability:** TENANT-005, CONTRACT-001, P0-BASE-004

#### Scenario: Internal request lacks a service audience
- **GIVEN** a request reaches an internal intent endpoint with a user token not issued for that service
- **WHEN** the service authenticates the caller
- **THEN** it rejects the request and creates no intent or Operation

### Requirement: [P1-ING-005] Key Rotation and Credential Revocation
Identity signing and verification keys SHALL have versioned identifiers,
bounded overlap, protected private material, and tested rotation and emergency
revocation procedures. Disabled subjects and revoked credentials SHALL cease
authorizing new requests within the documented propagation bound.

**Traceability:** TENANT-008, OBS-004, P0-BASE-004

#### Scenario: Signing key is emergency-revoked
- **GIVEN** a previously valid token signed by a compromised key
- **WHEN** the key is marked revoked and the maximum propagation bound elapses
- **THEN** every protected entry point rejects that token while accepting tokens signed by active keys

### Requirement: [P1-ING-006] Security Audit and Correlation
Security-sensitive actions SHALL emit tenant-scoped audit evidence for
authentication, tenant selection, authorization, intent submission, approval,
denial, cancellation, and credential lifecycle actions with subject, decision, policy/key version,
resource/action, correlation ID, and outcome. Evidence SHALL redact tokens,
Secrets, credentials, and sensitive request values.

**Traceability:** OP-006, OBS-001, SEC-005

#### Scenario: Auditor traces a denied runtime mutation
- **GIVEN** a subject attempts a runtime mutation without the required scoped permission
- **WHEN** authorization denies the request
- **THEN** audit evidence identifies the verified subject, scope, action, policy version, correlation, and denial outcome without sensitive values

### Requirement: [TENANT-009] 默认拒绝的系统例外与可审计放行

默认拒绝基线（`TENANT-006`）SHALL 保留一份**受控的系统例外清单**，覆盖平台维持自身可用所必需的流量：内核与控制器间通信、DNS 解析、健康探针、审计与投影上报，以及经认证的 Provider 回调。

每条例外 SHALL 声明其归属组件、用途、作用范围（目标/命名空间/端口/协议）与失效条件。无法说明归属与用途的放行 SHALL NOT 被登记为例外，SHALL 按普通拒绝处理。

系统例外 SHALL NOT 覆盖租户间隔离：例外 SHALL 仅在其声明的作用范围内生效，SHALL NOT 被解释为跨租户可访问。租户数据面流量 SHALL NOT 通过系统例外取得访问权限。

例外清单 SHALL 可查询，且同一平台版本下 SHALL 可复现。例外的新增、变更与移除 SHALL 经 Operation 执行并写入审计，记录操作者、原因与影响范围。SHALL NOT 存在仅经由配置文件、启动参数或目标侧注解生效、却不进入清单的隐性放行。

例外存在这一事实 SHALL 对运维可见（数量、命中情况与最近变更）。平台 SHALL NOT 以「不影响业务」为由默认隐藏例外。

**Traceability:** TENANT-006, TENANT-007, KERNEL-001, KERNEL-002, KERNEL-018

#### Scenario: 必需系统流量不被默认拒绝误伤

- **GIVEN** 一个目标刚接入且默认拒绝策略已生效
- **WHEN** 目标侧 kubelet 对工作负载发起健康探针
- **THEN** 该流量按已登记的探针例外放行，并计入例外命中统计
- **AND** 不得要求用户为该探针单独开白名单

#### Scenario: 无法说明归属的放行不得登记

- **GIVEN** 一个提案要求放行任意源地址到某管理端口
- **WHEN** 提交该例外申请
- **THEN** 平台拒绝登记，并要求给出归属组件、用途与作用范围
- **AND** 不得以「临时排查」为由登记无范围限制的例外

#### Scenario: 系统例外不得跨租户

- **GIVEN** 一条系统例外允许平台审计服务访问租户 A 的命名空间
- **WHEN** 租户 B 的工作负载尝试访问同一审计服务
- **THEN** 请求被拒绝并记录为跨租户越权尝试
- **AND** 不得因该服务属平台组件而放宽租户边界

#### Scenario: 隐性放行须被检出

- **GIVEN** 某 Provider 在目标侧用启动参数放行了清单之外的一段地址
- **WHEN** 平台核对实际放行与例外清单
- **THEN** 报告不一致项，并拒绝该 Provider 通过 Conformance
- **AND** 不得以「清单外配置由 Provider 负责」为由忽略差异

#### Scenario: 例外变更经 Operation 并留痕

- **GIVEN** 运维需要新增一条到日志采集端点的例外
- **WHEN** 提交该变更
- **THEN** 变更经 Operation 执行，审计记录操作者、原因与生效范围
- **AND** 不得通过直接修改目标侧策略生效

#### Scenario: 例外对运维可见

- **GIVEN** 一个已运行数月的平台
- **WHEN** 运维查看当前隔离状态
- **THEN** 可看到例外总数、各条命中情况与最近变更
- **AND** 不得只展示「默认拒绝已启用」而不暴露例外

### Requirement: [TENANT-010] 目标能力按版本与子特性协商

目标侧能力的可用性 SHALL 按「目标版本 × 子特性」协商判定，SHALL NOT 仅凭大版本号或单一字段统一开放。Pod Certificates 是此类能力的首个实例，SHALL NOT 被视为唯一实例。

能力可用性 SHALL 来源于目标上报的实测能力（`RT-003` 的 `CapabilitySnapshot`），SHALL NOT 由版本号推导，SHALL NOT 以文档承诺或厂商声明替代实测。

未上报、上报为未知或未通过验证的能力 SHALL 按不可用处理，并走已声明的降级路径。平台 SHALL NOT 假定其可用后直接下发依赖该能力的配置。

降级路径 SHALL 明确且可观测：启用降级时平台 SHALL 报告降级原因、影响范围与所走的替代机制，SHALL NOT 静默切换。

同一目标内因节点版本或组件版本不一致导致能力不同时，平台 SHALL 按节点分别判定，或取最保守的公共子集；SHALL NOT 以集群级版本号一刀切放行。

协商结果 SHALL 绑定目标版本与观测序列。目标升级或组件变更后 SHALL 重新协商，SHALL NOT 沿用变更前的协商结果。

**Traceability:** TENANT-008, RT-003, RT-005, KERNEL-019, PROV-011

#### Scenario: 版本够但子特性未启用

- **GIVEN** 目标 Kubernetes 版本已提供 Pod Certificates API，但对应特性门控处于关闭状态
- **WHEN** 平台判定该能力是否可用
- **THEN** 判定为不可用，并走已声明的降级路径
- **AND** 不得因版本号满足而假定能力可用

#### Scenario: 未上报按不可用处理

- **GIVEN** 一个新接入的目标尚未上报该能力项
- **WHEN** 平台准备下发依赖该能力的配置
- **THEN** 按不可用处理并选择降级路径
- **AND** 不得以「稍后会支持」为由先行下发

#### Scenario: 降级须报告而非静默

- **GIVEN** 平台因能力不可用而从免 sidecar 方案降级为注入凭据方式
- **WHEN** 工作负载启动
- **THEN** 平台报告降级原因、影响范围与所走机制
- **AND** 不得在用户无感知的情况下改变凭据获取方式

#### Scenario: 集群内节点能力不一致

- **GIVEN** 同一集群中部分节点支持该子特性、部分不支持
- **WHEN** 平台为该集群生成配置
- **THEN** 按节点分别判定，或统一取公共子集
- **AND** 不得以控制面版本代表全部节点

#### Scenario: 升级后重新协商

- **GIVEN** 一个目标从小版本升级到下一个大版本
- **WHEN** 平台重新评估可用能力
- **THEN** 协商结果按新版本与新的观测序列重新生成
- **AND** 不得沿用升级前的协商结果直接下发

#### Scenario: 同版本不同结果

- **GIVEN** 两个目标版本号相同，但其中一个启用了相关子特性
- **WHEN** 分别判定能力可用性
- **THEN** 两个目标得到不同结论
- **AND** 不得以「版本一致」为由给出相同判定

### Requirement: [TENANT-011] 三级配额链与配额语义
平台 SHALL 提供租户→集群分配、工作空间配额与命名空间配额三级链，逐级校验且不可跳过：工作空间配额总和 SHALL NOT 超过所属租户在该集群的分配额度，命名空间配额 SHALL NOT 超过所属工作空间配额。

每个配额字段 SHALL 声明单位，SHALL NOT 依赖隐式约定。内部统一存储单位 SHALL 为：`CPU` 毫核（1000m = 1 核）、`Memory` MiB、`Storage` MiB、`GPU` 整卡数、`VGPU` 算力百分比 1–100、`VRAM` MiB。对外展示 MAY 换算为 GiB/TiB，但换算规则 SHALL 显式且可逆。

配额值 `0` SHALL 表示不限额（不参与上限校验），SHALL NOT 表示「不允许使用」。表达「不允许」SHALL 使用显式的禁用状态或独立字段，SHALL NOT 复用 `0`。若既有持久化数据的实际单位与上述不一致，迁移 SHALL 提供换算证据与 schema 版本标记；迁移完成前读取 SHALL 按已声明版本解释，SHALL NOT 静默按新单位解读旧数据。

配额变更 SHALL 经受治理管理动作执行并写入审计，SHALL NOT 由租户直接修改底层配额对象绕过校验。负值配额 SHALL 被拒绝。

**Traceability:** TENANT-005, TENANT-006, KERNEL-002, OP-003

#### Scenario: 工作空间总和超过租户额度
- **GIVEN** 租户在某集群的 CPU 分配为 64 核
- **WHEN** 将某工作空间配额调整为使全部工作空间总和达到 72 核
- **THEN** 平台拒绝该变更并说明超出的字段与数值
- **AND** 不产生部分生效的配额

#### Scenario: 命名空间超出工作空间配额
- **GIVEN** 一个工作空间的 GPU 配额为 8 卡
- **WHEN** 为其中一个命名空间申请 12 卡
- **THEN** 校验失败并拒绝
- **AND** 命名空间不被创建或不被授予该配额

#### Scenario: 零值表示不限额
- **GIVEN** 某租户未设置 Memory 配额（值为 0）
- **WHEN** 该租户提交一个内存请求较大的工作负载
- **THEN** 平台不因配额上限拒绝该请求
- **AND** 不得将 0 解读为「不允许使用内存」

#### Scenario: 未声明单位的写入被拒绝
- **GIVEN** 一个配额更新请求未携带单位或 schema 版本
- **WHEN** 提交该请求
- **THEN** 平台拒绝并返回缺失的单位声明
- **AND** 不得按默认单位静默写入

#### Scenario: 负值配额被拒绝
- **GIVEN** 一个租户分配请求中 `CPU` 为负数
- **WHEN** 提交该分配
- **THEN** 平台拒绝并返回字段级错误
- **AND** 不写入任何配额记录
