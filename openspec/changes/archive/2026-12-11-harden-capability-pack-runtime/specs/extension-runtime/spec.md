## ADDED Requirements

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
