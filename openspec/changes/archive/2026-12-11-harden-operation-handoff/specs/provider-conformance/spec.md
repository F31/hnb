## ADDED Requirements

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
