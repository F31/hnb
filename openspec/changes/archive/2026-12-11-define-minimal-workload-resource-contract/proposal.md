# define-minimal-workload-resource-contract

- **Change ID**: `define-minimal-workload-resource-contract`（规划编号 C03a）
- **Tier**: T1（公共治理与资源语义；不引入具体调度器、设备插件或资源数据库）
- **影响平面**: 平台内核平面（治理语言与配额权威）、运行治理平面（资源视图）
- **受影响 specs**: `unified-compute`（**新建**，ADDED `COMPUTE-001`）、`identity-tenancy`（ADDED `TENANT-011`）
- **依赖 change**: `define-v5-architecture-decisions`（C01）、`define-minimal-pack-provider-contract`（C02a）。C01 确立四类执行路径，C02a 确立所有权与投影契约；本 change 在其上补"资源与治理用什么语言表达"。
- **迁移影响**: 无代码迁移。`TENANT-011` 是把**已实现**的三级配额链沉淀为主规格，不改变既有行为；但新增两项强制要求——单位必须显式声明、`0` 的语义必须明确——实现侧需要补齐声明（见 §Impact 的兼容性说明）。
- **回滚策略**: 纯规格变更。回滚即还原两份 delta 与 `unified-compute` 目录，无数据面影响。

## Why

V5.3 §5.1 提出"统一的不是一种工作负载 CR，而是治理与资源语言"。这个判断是对的，但落到 OpenSpec 有三个具体缺口：

**1. 公共语义没有任何一条 Requirement 承载。** `openspec/specs` 下没有 `unified-compute` 领域，`COMPUTE` 前缀全库 0 引用 0 定义。V5.3 §5.1 列的七类公共语义（租户层级、身份策略、资源池/配额、不可变引用、Profile、调度意图、观测与成本）散落在各领域，没有任何一条要求规定"容器应用、AIJob、ModelService 必须共享同一套"。缺这一条，实现时必然出现三套并行语义——例如 AIJob 自建一套配额、ModelService 自建一套成本归属。

**2. 配额链是"代码先行、规格缺失"的典型。** 实测证据：

| 能力 | 代码位置 | 状态 |
|---|---|---|
| 租户→集群配额分配 | `pkg/core/target.go` `TenantClusterAllocation{Quota, NamespacePrefix, IsolationEnabled}` | 已实现 |
| 工作空间配额 | `Workspace.Quota`（含 `VGPU`/`VRAM`/`GPU`） | 已实现 |
| 命名空间配额校验 | `tenant/service.go` `NamespaceQuotaFitsAllocation` | 已实现 |
| 工作空间总和不超过租户额度 | `tenant/service.go` `UpdateWorkspaceQuota` 内逐项求和比对 | 已实现 |

但 `identity-tenancy` 主规格只有 `TENANT-005~008`（上下文传播、跨租户拦截、RBAC、Secret），**没有任何一条配额要求**。更严重的是：`TENANT-001~004` 在 openspec 全库已不存在（仅归档 change 残留引用），说明它们在某次重构中被退役——因此**不能通过"补 TENANT-003"来承载配额语义**，必须用新编号。

**3. 单位与零值语义完全未定义。** `core.Quota` 六个字段全是裸 `int64`，代码只做求和与大小比较，没有任何单位标注或换算。同时 `UpdateWorkspaceQuota` 里写的是 `if tenantQuota.CPU > 0 && sumCPU > tenantQuota.CPU`——**`0` 被当作"不限额"**。这个语义从未写进任何文档，属于隐式约定。后果很直接：接 HAMi 时 `VRAM` 到底是 MiB 还是 GiB、`VGPU` 是卡数还是百分比，一旦猜错，配额校验会静默放行或误拒。

## What Changes

### 一、`unified-compute` 新建 capability（`COMPUTE-001`）

规定容器应用、批任务、AIJob、ModelService **共享**同一套公共语义，并明确它**不是**一种统一工作负载 CRD：

- 共享：租户/项目/工作空间/环境层级、身份与策略、配额与预留/租约、不可变制品引用（镜像/制品/数据集/模型）、网络与存储 Profile、调度意图、观测与成本归属、审计与证据；
- 各领域对象可独立演进，但引用同一套公共对象与标识；
- 容量 SHALL 区分物理、可分配、已分配、实际使用四个口径，SHALL NOT 混用；
- 资源池 SHALL 是治理视图，SHALL NOT 替代 Kubernetes Node/Device/PVC 等底层事实源。

### 二、`TENANT-011` 配额链沉淀（`identity-tenancy`，ADDED）

把已实现的三级配额链写进主规格，并补两项当前缺失的强制约束：

- 三级链：租户→集群分配、工作空间配额、命名空间配额，逐级校验，下级总和 SHALL NOT 超过上级；
- **单位必须显式**：每个配额字段 SHALL 声明单位，SHALL NOT 依赖隐式约定；内部统一存储单位与对外展示单位之间 SHALL 有明确换算规则；
- **零值语义必须显式**：`0` SHALL 被明确为"不限额"或"不允许"之一，SHALL NOT 留作隐式行为；
- 配额变更 SHALL 经受治理管理动作（`KERNEL-002`），SHALL NOT 由租户直接改底层对象绕过。

## Capabilities

### New Capabilities

- **`unified-compute`**：通算与智算共享的治理与资源语言。它不定义任何工作负载 CRD，只定义"不同工作负载必须共用哪些语义"。这是 `COMPUTE-003`（裸金属供给归位，属 C03）、`COMPUTE-004/005`（资源规格视图与实例模板，属 C17）的上位依据。

### Modified Capabilities

- **`identity-tenancy`**：新增 `TENANT-011`。既有 `TENANT-005~008` 与 `P1-ING-001~006` 文本**不改**。

## Impact

- **用户价值**：科研团队申请额度、审批、分配、按课题归集这条链，此前只有代码没有规格。沉淀后，配额的单位与零值语义不再靠口口相传，跨团队协作不会因"MiB 还是 GiB"出错。
- **非目标**：
  1. 不新建统一 Workload CRD（V5.3 §5.1 明确反对）；
  2. 不定义 ResourcePool/ComputeClass/AcceleratorClass 的 CRD 结构（属 C17 资源规格视图）；
  3. 不定义调度意图（`SCHED-*`，C07）；
  4. 不定义设备分配与共享（`ACCEL-*`，C06/C06a）；
  5. 不定义裸金属供给归位（`COMPUTE-003`，C03）；
  6. 不改造 `core.Quota` 结构（实现任务；本 change 只要求单位与零值语义显式化）。
- **兼容性**：`TENANT-011` 是**规格补课**，不是行为变更——既有三级校验逻辑不变。但"单位必须显式"与"零值语义必须显式"是新增要求，实现侧需要补声明与文档；若现有数据中 `0` 的实际用法是"不限额"（代码如此），则须在规格与 API 文档中固化该语义，**不得静默改变为"不允许"**，否则会立刻锁死所有未设配额的租户。
- **安全风险**：配额是租户隔离的资源维度。若 `TENANT-011` 允许下级绕过上级校验，会出现"租户超额分配"。本 change 以两条封口：逐级校验不可跳过、配额变更必须经受治理管理动作。
- **资源预算**：0 常驻增量。
- **可观测要求**：`COMPUTE-001` 要求容量区分四口径，这要求投影暴露"已分配"与"实际使用"两个独立数值（由 `READ-001` 的投影契约承载）。具体指标由 C17 定义。
- **退出判据**：
  1. `openspec validate --all --strict` 通过，`COMPUTE-001`、`TENANT-011` 无孤儿引用；
  2. `TENANT-011` 与既有 `TENANT-005~008` 无重叠（前者管配额数值与单位，后者管上下文传播与访问控制）；
  3. `COMPUTE-001` 明确"不新建统一 Workload CRD"，且不与其他领域的对象定义冲突；
  4. 单位映射表与零值语义在规格中有确定结论，不再依赖代码隐式行为；
  5. 后续 C03（`COMPUTE-003`）、C17（`COMPUTE-004/005`）、C07（`SCHED-*`）可直接引用 `COMPUTE-001` 的公共语义。
