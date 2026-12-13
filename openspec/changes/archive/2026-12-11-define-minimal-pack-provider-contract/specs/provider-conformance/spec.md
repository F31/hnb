## ADDED Requirements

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
