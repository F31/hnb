## ADDED Requirements

### Requirement: [PACK-010] 能力求解与可重现最小满足集

求解 SHALL 以三件输入为唯一起点：能力意图（Profile、`required`、`optional`、`constraints`）、**被固定标识**的 `CapabilitySnapshot`（含来源序列与新鲜度，按 `RT-003`/`RT-005`）、以及现有组件发现结果（已安装 `PackInstallation` 与已登记的外部组件）。求解 SHALL NOT 使用未标注来源与观测时间的即席能力清单。

求解 SHALL 分两级处理约束：强约束先过滤（API/SPI 版本区间兼容、安全与信任域、授权、Owner 归属、版本、容量、离线制品可用性），满足强约束后软目标再稳定排序（已存在可复用 > 常驻成本 > 性能 > 维护成本）。常驻成本排序 SHALL 使用 `PACK-007` 的常驻/峰值双口径，SHALL NOT 另立预算模型。相同输入 SHALL 给出相同结果与相同顺序。

求解输出 SHALL 为**候选集**，每项标注满足情况与被拒原因（含被哪一条强约束过滤）；SHALL NOT 只输出单一结论或静默丢弃被过滤的候选。

求解 SHALL 产出**最小满足集**：未被 `required` 声明、未被选中为 `optional`、且不属于其传递依赖的能力 SHALL NOT 进入组合闭包。

求解 SHALL 为确定性算法。模型推理 MAY 用于解释候选差异与生成变更说明，SHALL NOT 参与可行性判定、过滤与排序。

输入不足时（`CapabilitySnapshot` 超出新鲜度窗口、能力未上报、版本区间不可判定）SHALL 列为未知项并给出保守候选或明确拒绝，SHALL NOT 以默认值填充后当作已定条件。循环依赖、无解、认证过期 SHALL 返回原因，SHALL NOT 产生部分结果。

本要求约束**跨多个 Pack 的组合求解**；单次安装与升级的前置预检归 `PACK-004`。求解结果 SHALL NOT 替代安装预检，安装预检 SHALL NOT 替代求解。

**Traceability:** PACK-010, PACK-001, PACK-002, PACK-004, PACK-007, PACK-009, RT-003, RT-005, KERNEL-019, TENANT-011, COMPUTE-001, HNB53-D10

#### Scenario: 强约束先过滤、软目标后排序

- **GIVEN** 两个候选都能满足 `required` 中的同一组能力，其中一个已在目标上安装、另一个需要新装
- **WHEN** 平台求解该意图
- **THEN** 复用已安装组件的候选排在前面，并给出两者的常驻成本差异
- **AND** 排序依据必须是强约束过滤之后的结果，不得用软目标掩盖强约束冲突

#### Scenario: 被拒候选必须带原因

- **GIVEN** 某候选因 `ownedResources` 与 `PROV-011` 的所有权声明冲突而被过滤
- **WHEN** 求解完成并输出候选集
- **THEN** 该候选出现在结果中并标注 `OWNER_CONFLICT`
- **AND** 不得静默丢弃该候选，也不得只输出「无可行解」而不说明拒绝项

#### Scenario: 同输入可重现

- **GIVEN** 同一能力意图、同一 `CapabilitySnapshot` 标识与同一发现结果
- **WHEN** 分两次独立求解
- **THEN** 两次得到的候选集内容与顺序一致
- **AND** 不得因遍历顺序、并发调度或缓存状态导致结果漂移

#### Scenario: 不装入未被要求的能力

- **GIVEN** 意图中有一个未被选中的 `optional` 能力，且它不在任何已选能力的传递依赖中
- **WHEN** 生成组合闭包
- **THEN** 该能力不进入闭包，也不作为待安装项出现
- **AND** 不得以「反正有用」为由扩大安装范围

#### Scenario: 无解时不产生部分组合

- **GIVEN** 三个 Pack 之间存在循环依赖
- **WHEN** 求解
- **THEN** 返回循环依赖的具体环路并拒绝产出组合
- **AND** 不得返回一个「先装一部分」的部分结果

#### Scenario: 快照过期须列为未知项

- **GIVEN** 目标的能力快照已超出新鲜度窗口，而意图要求 `offline: true`
- **WHEN** 平台求解
- **THEN** 输出标注快照过期与受影响的能力项，并给出保守候选或拒绝
- **AND** 不得把过期快照当作当前环境事实

### Requirement: [PACK-011] 组合锁定与运行期解耦

求解结果经授权后 SHALL 锁定为 `CompositionRelease`，固定 digest、各 `PackRelease` 版本、所用 `CapabilitySnapshot` 标识、依赖闭包与变更计划。`CompositionRelease` 的对象定义、`ExecutionPlan` 生成与 DAG 语义归 `OP-001`/`OP-002`，本要求 SHALL NOT 重定义其结构与执行语义。

授权 SHALL 由人员或既有确定性授权策略给出；AI SHALL NOT 授权组合变更，SHALL NOT 以「已通过校验」替代授权。

组合变更 SHALL 经 Operation 执行（`KERNEL-002`）。Composer SHALL NOT 直接写入目标侧资源，SHALL NOT 绕过 Operation 建立第二条写路径。

锁定之后，常规业务提交、调度与恢复 SHALL NOT 依赖 Composer 在线。Composer 停止时，已锁定组合 SHALL 仍可提交、运行与恢复。

平台 SHALL NOT 因环境变化静默替换已运行的 Provider，SHALL NOT 改写已锁定组合。环境漂移 SHALL 仅被报告为差异并生成候选，替换须重新求解并显式授权。

未被要求的 Pack SHALL NOT 被隐式拉起，未被启用的能力 SHALL NOT 因一次组装而安装或启用。

执行失败 SHALL 按 `OP-005` 补偿并回到组合前状态，SHALL NOT 遗留半安装。补偿结果无法判定时 SHALL 标记为需人工介入，SHALL NOT 报告为成功。

锁定记录 SHALL 保存求解输入摘要（意图、`CapabilitySnapshot` 标识、候选取舍理由）与拒绝项，使「为何选这个组合」在事后可审计。

**Traceability:** PACK-011, PACK-001, OP-001, OP-002, OP-005, KERNEL-002, HNB53-D10, HNB53-R11, A53-10

#### Scenario: Composer 停止后已锁定组合仍可运行

- **GIVEN** 一个已锁定的组合正在承载业务，且 Composer 进程已停止
- **WHEN** 用户提交新负载、触发调度或执行故障恢复
- **THEN** 三项操作均按已锁定组合正常进行
- **AND** 不得因 Composer 不在线而阻塞提交、调度或恢复

#### Scenario: AI 不能授权组合变更

- **GIVEN** 系统根据漂移分析给出一份「建议组合」
- **WHEN** 该建议被提交为组合变更
- **THEN** 平台要求人员或既有确定性策略授权后才锁定并执行
- **AND** 不得由 AI 或自动诊断结论直接授权

#### Scenario: 不静默替换已运行 Provider

- **GIVEN** 目标上出现了更优的新版本 Provider，某个已锁定组合正在使用旧版本
- **WHEN** 平台再次发现环境
- **THEN** 平台仅报告版本差异并生成候选组合
- **AND** 不得自动替换正在服务的 Provider，也不得改写既有锁定记录

#### Scenario: 未启用 Pack 不被隐式拉起

- **GIVEN** 某个已安装但 `enableState=Disabled` 的 Pack
- **WHEN** 组装另一个需要同类能力的组合
- **THEN** 该 Pack 保持未启用状态，不被本次组装拉起
- **AND** 不得以「已安装」为由隐式启用

#### Scenario: 失败不留半安装

- **GIVEN** 组合变更在第三个步骤失败，前两步已产生目标侧变更
- **WHEN** 平台处理失败
- **THEN** 按补偿策略回退前两步并报告最终状态
- **AND** 不得留下未登记的半安装，也不得在补偿未完成时报告成功

#### Scenario: 锁定记录可追溯选择理由

- **GIVEN** 一个已于三个月前锁定的组合
- **WHEN** 审计人员询问为何选择了当前这组 Provider
- **THEN** 锁定记录给出当时的意图、快照标识、候选取舍理由与被拒项
- **AND** 不得只保存组合结果而无判定依据

### Requirement: [PACK-012] 离线组装确定性与外部组件边界

离线约束生效时（意图声明 `offline: true` 或目标处于隔离网络），求解 SHALL 只使用本地已有制品与本地缓存的 `PackRelease`。制品缺失时 SHALL 拒绝并列出缺失的 Pack 与 Release digest，SHALL NOT 联网回源，SHALL NOT 降级为在线求解而不告知。

离线 SHALL NOT 放宽任何强约束。安全、授权、Owner、版本区间与容量在离线时同样过滤；SHALL NOT 因「离线无法取证」而放行，SHALL NOT 因无法联网校验而跳过签名与 SBOM 检查。

同一意图、同一 `CapabilitySnapshot` 标识与同一离线制品集 SHALL 产出同一组合结果与同一 digest。离线制品集发生增减时既有结果 SHALL 失效并要求重新求解，SHALL NOT 静默沿用旧结果。

外部已管理组件（`PACK-003` 的「外部连接器」形态）SHALL 标注为 external，其治理模式 SHALL 与 `PROV-011` 的声明一致。组装与卸载 SHALL NOT 删除 external 组件，SHALL NOT 接管其生命周期；external 组件的变更归外部系统。

`AssemblyMode`（`DeployOnDemand`、`ActivateOnDemand`、`AdaptiveAssembly`）SHALL 在锁定记录中登记，SHALL NOT 被当作成熟度等级、能力优先级或部署顺序。模式 SHALL 与 `PACK-003` 的执行形态分开表述：模式决定**何时组装**，执行形态决定**跑在哪里**。

断网或隔离环境下 Composer 不可用且已存在锁定组合时，业务 SHALL 按 `PACK-011` 继续运行；需要重新组装时平台 SHALL 明示求解不可用及其影响范围，SHALL NOT 以旧结果冒充针对当前环境的新解。

**Traceability:** PACK-012, PACK-002, PACK-003, PACK-007, PROV-011, HNB53-D10, HNB53-D13

#### Scenario: 离线缺制品拒绝并列出 digest

- **GIVEN** 目标处于隔离网络，意图要求 `offline: true`，而某个必需 Pack 的 Release 不在本地
- **WHEN** 平台求解
- **THEN** 拒绝产出组合，并列出缺失的 Pack 名称与 Release digest
- **AND** 不得尝试联网拉取，也不得在未告知的情况下改用在线制品

#### Scenario: 离线不放宽强约束

- **GIVEN** 离线制品集中存在一个签名已过期的 Release，而它是唯一满足某必需能力的候选
- **WHEN** 平台求解
- **THEN** 该候选被过滤并给出过期原因
- **AND** 不得因「离线别无选择」而放行未通过校验的制品

#### Scenario: 同输入同结果

- **GIVEN** 相同的意图、相同的快照标识与相同的离线制品集
- **WHEN** 在两个隔离环境分别求解
- **THEN** 两个环境得到相同组合与相同 digest
- **AND** 不得因本机缓存目录或遍历顺序差异产生不同结果

#### Scenario: 制品集变化使旧结果失效

- **GIVEN** 一个已锁定的离线组合，其依赖的某个 Pack 在本地被替换为新 Release
- **WHEN** 再次评估该组合
- **THEN** 平台报告制品集变化并使原结果失效，要求重新求解
- **AND** 不得沿用旧 digest 继续组装

#### Scenario: 外部组件不被误删

- **GIVEN** 组合中的某个存储或网关组件由外部系统管理，已标注 external
- **WHEN** 卸载该组合
- **THEN** 平台只移除自身登记引用，外部组件的实例与数据保持不动
- **AND** 不得以「组合已删除」为由删除或接管外部组件

#### Scenario: 模式不是成熟度等级

- **GIVEN** 两个组合分别登记为 `DeployOnDemand` 与 `AdaptiveAssembly`
- **WHEN** 查看组合的成熟度或发布状态
- **THEN** 两者的成熟度判定依据是各自证据与认证结果，与模式无关
- **AND** 不得把 `AdaptiveAssembly` 视为更高级或更可信的部署方式
