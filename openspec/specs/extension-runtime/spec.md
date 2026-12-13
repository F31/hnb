# extension-runtime Specification

## Purpose

定义能力包在平台侧的运行期契约：以 CapabilityPack / PackRelease / PackInstallation 三对象分离逻辑身份、不可变制品与目标侧安装实例，规定 Release 最小清单与不可变性、安装与升级前置预检、Disable 三阶段与数据保护、以及扩展故障的隔离边界；并定义能力的组合阶段——跨 Pack 的可重现最小满足集求解、组合锁定与运行期解耦、离线组装的确定性与外部组件边界。本 capability 不定义 Provider 自身的 Manifest 与生命周期（`provider-conformance`）、不定义投影的数据新鲜度语义（`read-model-contracts`）、也不定义市场侧的发布与分发对象（`app-market`）。

## Requirements

### Requirement: [PACK-001] 能力包三对象分离
平台 SHALL 将扩展分离为三个独立对象：CapabilityPack（逻辑身份与兼容契约，含稳定名称、Owner、`provides`/`requires` 契约范围）、PackRelease（某一不可变版本制品，以 OCI digest 唯一标识）、PackInstallation（某目标上的安装实例与期望状态，含目标 UID、版本、配置版本、启停意图、实际健康与投影状态）。

`PackInstallation` SHALL 分别记录 `installState`（制品与控制器是否就位）与 `enableState`（是否向租户开放），二者 SHALL NOT 合并为单一状态。已发布 Release 的启用 SHALL NOT 要求重启内核。

**Traceability:** KERNEL-023, PROV-001, PROV-003

#### Scenario: 同一 Release 在两个目标安装
- **GIVEN** 一个 `PackRelease`（digest 固定）需安装到集群 A 与集群 B
- **WHEN** 分别创建两个 `PackInstallation`
- **THEN** 两者引用同一不可变 Release，但各自持有独立的配置版本、启停意图与健康状态
- **AND** 集群 A 的升级不影响集群 B 的安装实例

#### Scenario: 已安装但未启用
- **GIVEN** 一个 `PackInstallation` 的 `installState=Installed`
- **WHEN** 其 `enableState=Disabled`
- **THEN** 制品与控制器已就位，但租户无法通过业务入口调用该能力
- **AND** 平台不得将「已安装」报告为「已启用」

### Requirement: [PACK-002] PackRelease 最小清单与不可变性
每个 PackRelease SHALL 声明：API/SPI 版本与内核兼容范围、`provides`/`requires` 契约、管理面与目标面权限、资源预算、迁移与回滚说明、健康检查项、签名、SBOM 与是否提供离线制品。Release SHALL 以不可变 digest 标识，已发布 Release 的制品内容 SHALL NOT 被修改。

缺少签名或 SBOM 的 Release SHALL 被拒绝安装；签名验证失败 SHALL 拒绝且不得降级为警告。声明为不可回滚的迁移 SHALL 在安装前显式告知并要求确认。

**Traceability:** KERNEL-023, SEC-001, PROV-005

#### Scenario: 缺签名的 Release 被拒绝
- **GIVEN** 一个 PackRelease 未携带签名
- **WHEN** 提交安装
- **THEN** 安装被拒绝并返回缺失项
- **AND** 不得以「内部可信」为由跳过

#### Scenario: 不可回滚迁移需显式确认
- **GIVEN** 一个 Release 声明其迁移不可回滚
- **WHEN** 请求升级
- **THEN** 平台展示不可回滚影响并要求显式确认
- **AND** 未确认前不得执行升级

### Requirement: [PACK-004] 安装与升级前置预检
平台 SHALL 在安装与升级前执行依赖求解、契约兼容性、权限风险与目标容量预检；预检失败 SHALL NOT 产生任何半启用状态，SHALL NOT 留下部分 `PackInstallation` 记录。

预检 SHALL 校验 Release 声明的 `kernelCompatibility` 与实际内核版本；不兼容 SHALL 拒绝并返回 `PACK_KERNEL_INCOMPATIBLE`。依赖未满足 SHALL 返回 `PACK_DEPENDENCY_UNSATISFIED`。

**Traceability:** PACK-001, PACK-002, PROV-005

#### Scenario: 依赖缺失时不留半启用状态
- **GIVEN** 一个 Pack 依赖 `runtime-target.v1` 但目标未提供
- **WHEN** 提交安装
- **THEN** 预检失败并返回 `PACK_DEPENDENCY_UNSATISFIED`
- **AND** 不创建 PackInstallation 记录，不部署任何控制器

#### Scenario: 内核版本不兼容
- **GIVEN** 一个 Release 声明 `kernelCompatibility: ">=5.1 <6.0"`
- **WHEN** 在 5.0 内核上安装
- **THEN** 拒绝并返回 `PACK_KERNEL_INCOMPATIBLE`
- **AND** 不执行任何迁移

### Requirement: [PACK-005] Disable 三阶段与数据保护
Disable SHALL 区分三个阶段：停止接纳新请求与新准入、停止控制器、以及（仅 Uninstall 时）卸载制品。Disable SHALL NOT 默认驱逐运行中业务负载，SHALL NOT 删除业务数据或 CRD。

Uninstall SHALL 检查残留 CR、finalizer、Webhook、CRD、数据与第三方 Owner，并在存在依赖时拒绝或要求显式强制。Disable 是可逆操作，Uninstall 不保证可逆，二者 SHALL NOT 使用同一措辞对外呈现。

**Traceability:** PROV-009, PACK-001

#### Scenario: Disable 不驱逐运行中负载
- **GIVEN** 一个 Pack 已启用且其上运行着业务工作负载
- **WHEN** 执行 Disable
- **THEN** 新请求与新准入被停止，控制器按声明策略退出
- **AND** 既有工作负载继续运行，业务数据未被删除

#### Scenario: Uninstall 遇残留依赖
- **GIVEN** 一个 Pack 仍存在残留 CR 或 finalizer
- **WHEN** 请求 Uninstall
- **THEN** 平台拒绝或要求显式强制并列出残留项
- **AND** 不得以删除 Deployment 作为卸载完成

### Requirement: [PACK-006] 扩展故障隔离与内核不受影响
任一扩展的故障、崩溃或投影落后 SHALL 被隔离在该扩展范围内，SHALL NOT 导致身份认证、授权判定、审计写入、Operation 提交与其他无关 Pack 失效。

扩展处于 Degrade 或断连状态时，平台 SHALL 在健康与投影状态中明确呈现，SHALL NOT 将缓存状态呈现为实时健康。

**Traceability:** KERNEL-023, PROV-002, SEC-001

#### Scenario: 扩展崩溃不影响审计
- **GIVEN** 全部 AI 与观测类扩展同时不可用
- **WHEN** 执行一次受治理管理动作
- **THEN** 审计记录仍完整写入
- **AND** 授权判定不依赖任何已故障扩展

#### Scenario: 扩展断连时诚实降级
- **GIVEN** 某 Provider 与中心断连
- **WHEN** 查询其投影状态
- **THEN** 平台返回 Degraded 或 Unknown 并标注数据时效
- **AND** 不得继续返回「健康」

### Requirement: [PACK-003] 六种执行形态与选择判据

平台 SHALL 将后端扩展限定为六种执行形态，并按下列适用条件与约束运行：

| 形态 | 适用条件 | 运行与退出约束 |
|---|---|---|
| 静态可信模块 | 极简公共功能、编译期审查 | 仅随正式版本更新；禁止动态注入 |
| 声明式扩展 | UI、模板、规则、映射 | 只加载数据，须 schema 与签名校验，禁止携带任意代码 |
| 任务型扩展 | 诊断、迁移、备份、评估 | 事件触发，限时限资源，完成即释放 |
| 共享扩展宿主 | 同信任域低风险 Provider | 仅限同信任域的可信低风险模块；共享地址空间 SHALL NOT 被视为安全隔离 |
| 独立进程/控制器 | 常驻协调、高风险或第三方代码 | 独立身份、资源限额、健康与退出 |
| 外部连接器 | 已有存储、网关、观测或模型服务 | 复用而不重复部署，须明确认证方式与所有权 |

形态 SHALL 在 Pack 声明中显式给出，SHALL NOT 依据部署时的资源余量、容器数量或运维偏好推断。运行期启用或停用扩展 SHALL NOT 要求重启内核。

本要求只定义"有哪几种形态、按什么条件选"，具体声明字段与预算法则见 `PACK-007`，宿主共处准入见 `PACK-009`。

**Traceability:** KERNEL-023, PACK-001, PACK-002, HNB521-01

#### Scenario: 第三方代码不得以共享宿主形态运行

- **GIVEN** 一个由外部厂商提供的扩展声明 `executionMode: shared-host`
- **WHEN** 提交安装预检
- **THEN** 预检拒绝并要求改为独立进程或独立身份
- **AND** 不得以"该厂商已签署合作协议"作为降级理由

#### Scenario: 运行期启停不重启内核

- **GIVEN** 内核正在服务业务请求，某扩展当前为 Disabled
- **WHEN** 运维人员将该扩展置为 Enabled
- **THEN** 扩展按声明的形态启动并注册能力
- **AND** 内核进程不重启，既有业务请求不中断

#### Scenario: 任务型扩展完成即释放

- **GIVEN** 一个诊断类任务型扩展被事件触发
- **WHEN** 诊断任务完成
- **THEN** 其占用的执行实例被释放，不保留常驻
- **AND** 该次执行的产物与结论按声明留存

#### Scenario: 声明式扩展夹带可执行代码

- **GIVEN** 一个声明为 `executionMode: declarative` 的扩展，其制品中包含可执行脚本
- **WHEN** 安装预检校验制品
- **THEN** 预检拒绝并指出夹带的代码位置
- **AND** 不得因"脚本仅用于安装"而放行

### Requirement: [PACK-007] 形态声明完整性与资源预算

Pack SHALL 在声明中提供 `executionMode`、`activationTriggers`、`idlePolicy`、`trustClass`、`resourceBudget`、`ownedResources`、`requiredForLiveWorkloads` 七项。

`resourceBudget` SHALL 分别给出常驻占用与峰值占用两个口径。任务型扩展的常驻占用 SHALL 允许为零。仅声明峰值而非常驻 SHALL 视为声明不完整并返回 `PACK_BUDGET_INCOMPLETE`。

声明不完整的 Pack SHALL NOT 被拒绝安装，但 SHALL NOT 参与需要形态判定的动作——包括自动休眠、按需部署决策与宿主合并。平台 SHALL 在投影中标注其"形态声明不完整"。

`ownedResources` SHALL 与 `PROV-011` 的所有权声明一致；两者不一致时 SHALL 返回 `OWNER_CONFLICT`。

**Traceability:** PACK-001, PACK-003, PROV-011, HNB521-01

#### Scenario: 仅声明峰值预算被拒

- **GIVEN** 一个 Pack 的 `resourceBudget` 只给出 `peak`，未给出 `resident`
- **WHEN** 提交安装预检
- **THEN** 返回 `PACK_BUDGET_INCOMPLETE` 并允许补齐后重试
- **AND** 该 Pack 不得进入休眠候选集与宿主合并候选集

#### Scenario: 任务型扩展常驻为零

- **GIVEN** 一个声明为任务型的扩展，`resourceBudget.resident` 为 0
- **WHEN** 平台统计常驻成本
- **THEN** 该扩展计入零常驻，不计入常驻成本基线
- **AND** 其峰值预算仍参与容量预检

#### Scenario: 预算字段与所有权声明不一致

- **GIVEN** 一个 Pack 在 `ownedResources` 中声明拥有 `Dataset.spec.retention`
- **WHEN** 其 `PROV-011` 的 `ownership` 段未声明该字段
- **THEN** 返回 `OWNER_CONFLICT` 并要求对齐
- **AND** 不得以 Pack 声明为准自动扩权

### Requirement: [PACK-008] 休眠资格与恢复对账

扩展休眠 SHALL 仅在同时满足下列四项条件时允许：

- 无业务工作负载依赖该扩展提供的能力；
- 不存在其拥有对象上的未完成 finalizer；
- 无进行中的迁移；
- 无在途 Operation 引用该扩展。

任一条件不满足时，平台 SHALL 拒绝休眠并返回 `PACK_SLEEP_BLOCKED` 及阻塞项清单。平台 SHALL NOT 以"长时间无请求"单独作为休眠依据。

休眠期间到达的事件 SHALL 被持久化排队，SHALL NOT 被丢弃。恢复时平台 SHALL 先对账再对外服务：比对休眠期间的期望状态与实际状态，重放遗漏事件，SHALL NOT 直接以休眠前缓存视图对外报告健康。

本要求与 `PACK-005` 的分工：`PACK-005` 约束 Disable 的三阶段与数据保护，本要求约束"空闲时可停、停了可恢复"。

**Traceability:** PACK-001, PACK-003, PACK-007, OP-012

#### Scenario: 有运行中负载时拒绝休眠

- **GIVEN** 某 Provider 的能力正被 3 个工作负载使用
- **WHEN** 触发休眠
- **THEN** 返回 `PACK_SLEEP_BLOCKED` 并列出依赖项
- **AND** 不停止该扩展的任何控制器

#### Scenario: 存在未完成 finalizer 时拒绝休眠

- **GIVEN** 某扩展拥有的对象上有未完成 finalizer
- **WHEN** 触发休眠
- **THEN** 返回 `PACK_SLEEP_BLOCKED` 并标明 finalizer 归属
- **AND** 不得为休眠而强制清除 finalizer

#### Scenario: 休眠期间事件不丢失

- **GIVEN** 一个扩展已休眠，期间有 12 条事件到达
- **WHEN** 该扩展恢复
- **THEN** 12 条事件按序重放，不丢失
- **AND** 重放完成后才对账并对外报告状态

#### Scenario: 恢复后不以缓存视图报告健康

- **GIVEN** 一个扩展休眠 6 小时后恢复
- **WHEN** 门户查询其状态
- **THEN** 在完成对账前报告为 Reconciling 或 Unknown 并标注数据时效
- **AND** 不得直接展示休眠前的"健康"视图

### Requirement: [PACK-009] 宿主边界与信任域

共享扩展宿主 SHALL 仅接纳同一信任域内的低风险模块。下列代码 SHALL 运行于独立进程或独立身份，必要时容器沙箱：高权限模块、第三方可执行代码、持有目标侧写权限的控制器。

共享地址空间 SHALL NOT 被视为安全隔离。同一宿主内的模块越界写入 SHALL NOT 因"同属一个可信包"而被豁免，平台 SHALL 将其判定为旁路并记录身份。

UI 扩展 SHALL 通过签名 manifest、CSP 与隔离 iframe 或受控可信组件加载，SHALL NOT 获得宿主特权。平台 SHALL NOT 支持 `.so` 形式的任意热加载；WASM/WASI SHALL 仅作为未来受限计算的候选，SHALL NOT 在当前版本中被声明为受支持形态。

本要求与 `PROV-002` 的分工：`PROV-002` 约束 Provider 崩溃时的进程级故障隔离，本要求约束宿主共处的准入条件与越界判定。

**Traceability:** KERNEL-023, PROV-002, PACK-003, HNB53-R12

#### Scenario: 高权限模块要求并入共享宿主

- **GIVEN** 一个持有目标集群写权限的控制器声明 `trustClass: high`
- **WHEN** 请求与两个低风险模块并入同一宿主
- **THEN** 平台拒绝合并并要求独立进程或独立身份
- **AND** 不因"减少 Pod 数量"而放宽

#### Scenario: 宿主内越界写入被判定为旁路

- **GIVEN** 两个模块共享同一宿主，其中模块 B 写入了模块 A 拥有的字段
- **WHEN** 平台检测到该写入
- **THEN** 判定为旁路并记录模块身份与对象 UID
- **AND** 不得以"同宿主内的内部调用"为由免于记录

#### Scenario: UI 扩展索取宿主特权

- **GIVEN** 一个 UI 扩展的 manifest 请求访问宿主 localStorage 中的凭据
- **WHEN** 加载该扩展
- **THEN** 平台拒绝该权限请求并在隔离 iframe 中加载
- **AND** 不得为其开放宿主特权接口

#### Scenario: 拒绝 .so 热加载

- **GIVEN** 一个扩展制品以 `.so` 动态库形式提供
- **WHEN** 提交安装
- **THEN** 平台拒绝并说明仅支持静态模块、声明式、任务型、独立进程与外部连接器形态
- **AND** 不得以"内网可信"为由放行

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
