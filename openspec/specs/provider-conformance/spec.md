# provider-conformance

## Purpose
定义 Provider 的 Manifest 注册、标准生命周期契约、进程与故障隔离、版本兼容矩阵，以及 Production Ready Conformance 认证行为。

## Requirements

### Requirement: [PROV-001] Provider Manifest
每个 Provider SHALL 声明名称、版本、协议版本、支持的 Capability、RuntimeTarget、生命周期动作、权限、资源需求、依赖、兼容范围和健康检查。

**Traceability:** ART-STO-11, GW-06

#### Scenario: 注册不完整 Provider
- **GIVEN** 一个 Provider 缺少权限声明
- **WHEN** 提交到 Provider Registry
- **THEN** 注册被拒绝
- **AND** 返回缺失字段和 Schema 版本

### Requirement: [PROV-002] 进程与故障隔离
T1 及以上外部 Provider SHOULD 独立进程或容器运行；Provider 故障 SHALL 不导致 HNB Core 崩溃或阻塞无关领域 Operation。

**Traceability:** AI-ARCH-02

#### Scenario: 数据库 Provider 崩溃
- **GIVEN** 平台同时运行应用部署和数据库备份
- **WHEN** 数据库 Provider 停止响应
- **THEN** 数据库 Operation 超时并告警
- **AND** 应用部署仍可继续

### Requirement: [PROV-003] 统一生命周期契约
Domain Provider SHALL 通过标准契约实现 Validate、Plan、Provision、Observe、Update、Scale、Backup、Restore、Delete 等其声明支持的动作；未声明动作 SHALL 在预检阶段被拒绝。

**Traceability:** AI-RUN-04, GW-07

#### Scenario: 调用未支持的恢复动作
- **GIVEN** 一个轻量缓存 Provider 未声明 Restore
- **WHEN** 用户请求恢复
- **THEN** 平台预检拒绝
- **AND** 界面不展示不可用动作

### Requirement: [PROV-004] Conformance 认证
Provider SHALL 经过契约测试、功能测试、故障测试、安全测试和性能基线；Production Ready 状态 SHALL 绑定证据、版本和认证有效期。

**Traceability:** GW-18, GOV-02

#### Scenario: 升级 Provider 主版本
- **GIVEN** 一个已认证 Provider 发布新主版本
- **WHEN** 申请 Production Ready
- **THEN** 必须重新运行完整认证
- **AND** 旧版本证据不得自动继承

### Requirement: [PROV-005] 版本与兼容矩阵
平台 SHALL 维护 HNB Core、Provider、RuntimeTarget、外部 CRD/Controller 和数据面版本的兼容矩阵；不支持组合 SHALL 被阻止。

**Traceability:** GW-04, GOV-05

#### Scenario: 选择不兼容 Gateway 组合
- **GIVEN** 目标 Kubernetes 与 Gateway Bundle 不兼容
- **WHEN** 用户选择该 GatewayProfile
- **THEN** 平台拒绝安装并展示矩阵原因
- **AND** 矩阵不应写死在业务代码中

### Requirement: [PROV-006] Extension controller owns Provider lifecycle
Provider installation, enablement, upgrade, rollback, health reconciliation and uninstall SHALL be reconciled by extension-controller or an equivalent dedicated lifecycle controller. platform-api SHALL expose Provider catalog and compatibility APIs but SHALL NOT directly deploy Provider Bundles on request paths.

**Traceability:** PROV-001, PROV-003, PROV-004, KERNEL-001

#### Scenario: User installs a Provider Bundle
- **GIVEN** a signed Provider Bundle with a verified manifest and digest
- **WHEN** an authorized user requests installation
- **THEN** the platform creates or correlates an Operation
- **AND** extension-controller reconciles the Bundle deployment and status

#### Scenario: platform-api receives a Provider catalog query
- **GIVEN** a user requests Provider metadata
- **WHEN** platform-api serves the query
- **THEN** it returns catalog and compatibility data
- **AND** it does not deploy or mutate Provider runtime workloads as part of that query

### Requirement: [PROV-007] Capability and navigation metadata registration
After a Provider lifecycle transition succeeds, the controller SHALL update capability registry and raw plugin/navigation metadata snapshots using versioned, tenant-safe records. The metadata SHALL include route identity, plugin/component or schema target, required permission, capability conditions, parent/child navigation hierarchy, icon, enabled state, locale, and `sort_order`. apiserver SHALL consume these records or their promoted Console registry projection to compute final navigation, and SHALL NOT infer installed capability solely from browser plugin manifests.

**Traceability:** UX-006, PROV-001, CONTRACT-001

#### Scenario: Provider exposes a new menu route
- **GIVEN** a Provider Bundle declares a menu route and required permission
- **WHEN** the Bundle is enabled successfully
- **THEN** the raw metadata snapshot includes the route and permission
- **AND** apiserver only returns it to users with matching capability and permission

#### Scenario: Provider registers ordered menu metadata
- **GIVEN** a Provider Bundle declares a menu route and required permission
- **WHEN** the Provider is enabled
- **THEN** the raw metadata snapshot includes route, permission, parent relationship, locale, and `sort_order`
- **AND** apiserver only returns it to users with matching capability and permission in the stored order

#### Scenario: Provider unregister hides navigation
- **GIVEN** a Provider is disabled or uninstalled
- **WHEN** its navigation metadata is no longer active
- **THEN** apiserver omits its routes and menu items from `/api/v1/navigation/menus`
- **AND** Web unloads or prevents access to those plugin routes after navigation refresh

### Requirement: [PROV-008] Safe upgrade and rollback
Provider upgrade SHALL install the target version as a candidate, verify digest/signature, run compatibility and health checks, and promote only after success. Rollback SHALL restore the previous active version and capability/navigation snapshot. Failed upgrades SHALL leave the previous active Provider serving existing Operations unless policy requires disablement.

**Traceability:** PROV-004, PROV-005, GOV-05

#### Scenario: Upgrade health check fails
- **GIVEN** Provider version `v1` is active and version `v2` is requested
- **WHEN** `v2` fails its health or conformance gate
- **THEN** `v1` remains active
- **AND** the Operation records failure evidence and rollback status

### Requirement: [PROV-009] Uninstall refusal and dependency checks
Provider uninstall SHALL be refused while active Operations, RuntimeTargets, capabilities, release plans, navigation routes or protected resources still depend on that Provider. The refusal response SHALL list dependency categories and safe remediation steps.

**Traceability:** KERNEL-002, PROV-003, CONTRACT-003

#### Scenario: Active Operation depends on Provider
- **GIVEN** an active Operation has a step assigned to Provider `p1`
- **WHEN** a user requests uninstall of `p1`
- **THEN** the controller refuses uninstall
- **AND** the response identifies active Operation dependency as a blocker

### Requirement: [PROV-010] Provider lifecycle events contain metadata only
Provider lifecycle commands and events SHALL contain Provider IDs, versions, artifact digests, operation IDs, capability IDs and SecretReferences only. They SHALL NOT contain inline Secret values, kubeconfigs, tokens or Provider artifact bytes.

**Traceability:** CONTRACT-005, PROV-001, SEC-001

#### Scenario: Lifecycle event includes a token
- **GIVEN** a lifecycle event payload contains an inline token field
- **WHEN** the event contract validator runs
- **THEN** the event is rejected before publish
- **AND** logs report only the field path and violation type

### Requirement: [PROV-011] Provider 所有权注册与冲突处理
每个声明式对象与共享字段 SHALL 有且仅有一个写入 Owner。Provider SHALL 在其 `PROV-001` Manifest 的 `ownership` 段中静态声明：拥有的对象类型、字段范围（含租户边界）、治理模式、冲突策略、目标侧 fencing 能力等级与投影契约。所有权 SHALL NOT 在运行时自注册或由 Provider 自证。

治理模式 SHALL 按「目标 + 对象范围」声明，取值 Observe、Govern、Adopt、Manage：Observe 只读发现且外部系统为事实源；Govern 保留原生写入但受目标侧 RBAC、准入与审计约束；Adopt 显式迁移指定对象与字段；Manage 由 HNB 意图经 Operation 后由控制器持有原生子资源。

同一受管字段被两个 Provider 声明，或 Provider 写入其未注册的字段，平台 SHALL 返回 `OWNER_CONFLICT` 并按旁路记录审计证据，SHALL NOT 以「先写入者」或「已安装」作为授权依据，SHALL NOT 允许抢夺。

Adopt 模式 SHALL 要求目标侧具备强制 fencing 或可靠撤权能力并完成在途写收敛；目标侧无法强制校验且无法可靠撤权时 SHALL 拒绝接管并返回 `OWNER_FENCING_UNSUPPORTED`。中心 CAS、Kubernetes resourceVersion、Server-Side Apply 或仅持有 Lease SHALL NOT 被视为足以证明旧写者已无法写入。

**Traceability:** PROV-001, KERNEL-002, TENANT-005, SEC-001

#### Scenario: Provider 声明其拥有的字段范围
- **GIVEN** 一个 TrainingProvider 在其 Manifest 的 `ownership` 段声明拥有 `TrainJob` 的 `status` 与原生子资源，且 `mode: Manage`
- **WHEN** 该 Provider 向 Registry 注册
- **THEN** 注册成功并记录其对象类型、字段范围、fencing 等级与投影契约
- **AND** 该声明成为判定其后续写入是否合法的唯一依据

#### Scenario: 两个 Provider 声明同一字段
- **GIVEN** Provider A 已注册拥有 `AIJob.spec.accelerator`
- **WHEN** Provider B 注册时也声明拥有该字段
- **THEN** 注册被拒绝并返回 `OWNER_CONFLICT`
- **AND** 不因 B 启动更晚或版本更高而转移所有权

#### Scenario: 未注册字段被写入
- **GIVEN** 某控制器未在 Manifest 中声明拥有 `AIJob.spec.priority`
- **WHEN** 它写入该字段
- **THEN** 平台将该写入判定为旁路并记录 Provider 身份与目标 UID
- **AND** 不得以「该控制器已安装」作为授权依据

#### Scenario: 目标侧无 fencing 能力时拒绝接管
- **GIVEN** 一个存量命名空间需从外部控制器 Adopt 到 HNB 管理
- **WHEN** 目标侧 fencing 等级为 `SingleOwner`（无可靠强制校验与撤权）
- **THEN** 平台拒绝接管并返回 `OWNER_FENCING_UNSUPPORTED`
- **AND** 该命名空间保持原 Owner，不得激活第二个写者

#### Scenario: Observe 模式不产生写权
- **GIVEN** 一个外部集群以 `mode: Observe` 接入
- **WHEN** 平台读取其对象状态
- **THEN** 平台不写入任何字段，也不接管其生命周期
- **AND** 投影明确标注事实源为外部系统

### Requirement: [PROV-012] 四种治理模式的写入边界与切换序列

治理模式 SHALL 按「目标 + 对象范围」声明，取值 Observe、Govern、Adopt、Manage。模式 SHALL NOT 被表述或实现为成熟度等级，SHALL NOT 因某对象范围处于 Manage 而推定其相邻范围也应升级。

各模式在运行期的写入边界 SHALL 按下列约束执行：

- **Observe**：平台 SHALL NOT 写入任何字段，SHALL NOT 接管生命周期；投影 SHALL 标注事实源为外部系统并附采集时效。只读 SHALL NOT 作为跳过身份认证与租户边界校验的理由。
- **Govern**：原生工具（`kubectl`、GitOps）保留写入权，但 HNB SHALL NOT 与原生工具写入**同一字段**。字段级分工 SHALL 在 `ownership` 段显式声明；未声明的重叠写入 SHALL 判定为旁路。平台 SHALL 报告治理证据覆盖率及未覆盖的对象与字段清单；覆盖率不足时 SHALL NOT 对外宣称"完整治理"。
- **Adopt**：仅迁移 `ownership` 段已声明的对象与字段。迁移 SHALL 串行且幂等，SHALL 在预检、目标侧 fencing 或撤权确认、在途对账均完成后才视为完成。迁移失败 SHALL 回退至原 Owner 状态，SHALL NOT 停留在半迁移状态。
- **Manage**：HNB 管理意图 SHALL 经 Operation 提交，控制器持有原生子资源。外部对受管字段的直接写入 SHALL 被检测并记录为旁路证据，SHALL NOT 被静默接受。Break-Glass 写入 SHALL 限时、留审计并在到期后自动恢复受管状态。

模式切换 SHALL 沿 `Observe → Govern → Adopt → Manage` 的子序列进行，SHALL NOT 跨级跳转（例如由 Observe 直接进入 Manage）。每次切换 SHALL 产生新的 `generation` 并记录迁移事件。同一对象范围被同时声明为两种模式 SHALL 被拒绝并返回 `OWNER_MODE_CONFLICT`。

本要求与 `PROV-011` 的分工：`PROV-011` 回答"谁拥有、冲突如何判定"，本要求回答"拥有之后在运行期能写到哪、如何切换"。

**Traceability:** PROV-011, KERNEL-002, HNB521-04, SEC-001

#### Scenario: Govern 模式下 HNB 与原生工具写不同字段

- **GIVEN** 一个命名空间声明为 `mode: Govern`，`ownership` 段声明 HNB 拥有 `Application.spec.replicas`，GitOps 拥有 `Application.spec.image`
- **WHEN** GitOps 更新 `spec.image` 且 HNB 更新 `spec.replicas`
- **THEN** 两者均被接受，互不判定为旁路
- **AND** 投影分别标注两个字段的写入来源

#### Scenario: Govern 模式同字段双写被判定为旁路

- **GIVEN** 同一命名空间中 `Application.spec.replicas` 仅由 HNB 声明拥有
- **WHEN** 原生 GitOps 工具也写入 `spec.replicas`
- **THEN** 该写入被记录为旁路并携带工具身份与对象 UID
- **AND** 平台不得因该命名空间为 Govern 模式而放行同字段双写

#### Scenario: 治理证据覆盖率不足不得宣称完整治理

- **GIVEN** 一个 Govern 命名空间含 20 个对象，其中 8 个因权限不足无法采集审计证据
- **WHEN** 门户展示该命名空间的治理状态
- **THEN** 展示覆盖率 60% 并列出 12 个未覆盖对象
- **AND** 不得展示为"已完整治理"

#### Scenario: Observe 直接跳 Manage 被拒绝

- **GIVEN** 一个对象范围当前为 `mode: Observe`
- **WHEN** 请求直接切换为 `mode: Manage`
- **THEN** 平台拒绝并返回 `OWNER_MODE_CONFLICT` 并提示需经 Govern 与 Adopt
- **AND** 不产生新的 generation，不激活任何写权

#### Scenario: Adopt 中途失败回退原 Owner

- **GIVEN** 一个命名空间正在从外部控制器 Adopt 到 HNB，已迁移 5 个对象中的 3 个
- **WHEN** 迁移过程中目标侧撤权确认失败
- **THEN** 已迁移的 3 个对象回退至原 Owner 状态
- **AND** 不留下"部分对象由 HNB 管理、部分由外部管理"的混合态

#### Scenario: Manage 模式下外部直接改受管字段

- **GIVEN** 一个 `AIJob` 处于 `mode: Manage`，其 `spec.accelerator` 由 TrainingProvider 拥有
- **WHEN** 运维人员直接以 `kubectl edit` 修改该字段
- **THEN** 平台检测到旁路写入并记录证据
- **AND** 不得将该修改静默接受为合法意图
