# define-unified-compute-contracts

- **Change ID**: `define-unified-compute-contracts`（规划编号 C03 的规格部分，V5.3 交付名同名）
- **Tier**: T0（两条补位契约 + 一处主规格引用缺陷清理；不新增常驻组件、不改内核）
- **影响平面**: 身份与租户平面（默认拒绝策略的系统例外、目标能力协商）；跨平面引用 `runtime-target` 的能力快照
- **受影响 specs**:
  - `identity-tenancy`（+ADDED `TENANT-009` 默认拒绝的系统例外与可审计放行、`TENANT-010` 目标能力按版本与子特性协商）
  - **不改任何既有 Requirement 正文**；另清理 4 个 capability 中 13 行指向退役编号 `TENANT-001~004` 的 Traceability（见 §What Changes 三）
- **依赖 change**:
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`TENANT-006` 的默认拒绝基线、`TENANT-011` 的三级配额链、`COMPUTE-001` 的公共语义均已就位；`TENANT-009` 正是 `TENANT-006` 的配套边界。
  - `define-v5-architecture-decisions`（C01，已归档）——`RT-001` 已吸收类型封闭与裸金属供给（见 §What Changes 一），`KERNEL-018` 的双层动作授权是 `TENANT-007` 的上游。
- **迁移影响**: 纯规格追加 + 元数据（Traceability）修正。`TENANT-009`/`010` 在 `openspec/specs` 与其余 change 零命中；无既有正文改动。
- **回滚策略**: 删除本 change；13 行 Traceability 的改动可在同一 commit 内还原（均无正文变化）。

## Why

**1. 默认拒绝若不配例外清单，实现只能二选一：把平台自己拒死，或者偷偷放行。**`TENANT-006` 定了「跨租户请求默认拒绝、显式授权是唯一共享机制」，但它只管租户之间的访问，没说**平台自身**维持可用所需的流量怎么办——探针、DNS、审计上报、Provider 回调。没有例外清单这一层，实现要么在默认策略里给系统组件开大洞（等于没有默认拒绝），要么在目标侧改注解绕开策略（审计里看不到）。两种都比写出清单更糟。

**2. 大版本号不是能力清单。**这一类能力（Pod Certificates 是首个实例）挂在目标版本上，但同一大版本下特性门控可以关着、节点可以不齐、组件版本可以不同。用版本号推导可用性会得到一个**看起来对、在部分节点上必错**的结论，而错误发生在凭据获取路径上——直接表现为工作负载起不来或拿不到凭据。

**3. 13 行 Traceability 指向了不存在的需求。**`TENANT-001~004` 在 `openspec/specs` 全库零定义（只在归档 change 里残留），但 `alert-notification`、`identity-tenancy`、`platform-kernel`、`portal-experience` 四个 capability 里仍有 13 行引用它们。validator **不检查上游 ID 是否存在**（C10 的 `AI-DATA-01` 已证明这条路能一路通过校验），所以这批悬空引用一直没被发现。后果不是报错，是**假的可追溯性**：查「这条依据什么」时看到一个编号，顺藤摸下去什么都没有。

## What Changes

### 一、C03 的范围收缩（先说清它不再做什么）

V5.3 change 表把 C03 描述为「增强资源规格与配额视图」。核查后，这份描述的三块内容**已分别被先行 change 吸收**：

| 原属 C03 的内容 | 现状 |
|---|---|
| 三级配额链（租户→工作空间→命名空间，含 VGPU/VRAM/GPU）沉淀为主规格 | **已由 `TENANT-011` 完成**（C03a 归档，5 Scenario，V5.3 §9.8 遗留问题的前半句已闭合） |
| 类型封闭（`COMPUTE-002`，三类 RuntimeTarget） | **已由 `RT-001` 承载**（C01 归档时并入，含「新增第四类须独立架构决议」Scenario） |
| 裸金属供给（`COMPUTE-003`，替代 `HNB53-R02`） | **已由 `RT-001` 承载**（C01 归档时并入，含「裸金属节点供给」Scenario：经既有供给层、不建平行事实源与第二套节点账本） |
| 资源规格视图与实例模板 | 归 **C17** 的 `COMPUTE-004`/`COMPUTE-005` |

因此：**`COMPUTE-002` 与 `COMPUTE-003` 本 change 不设**。前者是历史空号（C01 的 ID 查册结论是「全库 0 引用、0 定义，可安全分配」，但其语义若再立会与 `RT-001` 重复）；后者在规划 §3.1 的登记已陈旧——裸金属要求已经在 `RT-001` 正文与 Scenario 里，再立一条 `COMPUTE-003` 会造成同一语义两处定义。

C03 实际剩下的是**两处补位**与**一处清理**。

### 二、`TENANT-009` / `TENANT-010`（ADDED，`identity-tenancy`）

- `TENANT-009` 默认拒绝的系统例外与可审计放行：默认拒绝基线 SHALL 保留受控例外清单（内核与控制器通信、DNS、探针、审计与投影上报、经认证的 Provider 回调）；每条例外 SHALL 声明归属组件、用途、作用范围与失效条件；**例外 SHALL NOT 覆盖租户间隔离**；清单 SHALL 可查询、可复现，变更经 Operation 并写审计；**SHALL NOT 存在不进入清单的隐性放行**；例外存在这一事实对运维可见。
- `TENANT-010` 目标能力按版本与子特性协商：能力可用性 SHALL 按「目标版本 × 子特性」协商，SHALL NOT 凭大版本号统一开放；SHALL 来源于 `RT-003` 的实测能力，SHALL NOT 由版本推导或以厂商声明替代；未上报/未知按不可用处理并走降级；降级 SHALL 报告原因与影响范围、SHALL NOT 静默切换；集群内节点能力不一致时按节点判定或取公共子集；协商结果绑定版本与观测序列，升级后须重新协商。

### 三、退役编号引用清理（13 行 / 14 个键，不改任何正文）

`TENANT-001~004` 在 `openspec/specs` 零定义，属退役编号（C03a 已论证「回填会造成引用歧义」，故不补造，只改引）。逐行处置如下，全部改为指向**真实存在**的条款：

| 文件:行 | 所属需求 | 现有退役键 | 改为 |
|---|---|---|---|
| `alert-notification`:11 | `ALERT-001` 统一告警模型 | `TENANT-001` | `TENANT-005` |
| `alert-notification`:22 | `ALERT-002` 告警生命周期与人工处置 | `TENANT-003` | `TENANT-007` |
| `alert-notification`:56 | `ALERT-004` 多租户通知路由与升级 | `TENANT-002`、`TENANT-003` | `TENANT-006`、`TENANT-007` |
| `alert-notification`:73 | `ALERT-005` 渠道能力分级与用户偏好 | `TENANT-003` | `TENANT-007` |
| `identity-tenancy`:11 | `TENANT-005` 租户上下文传播 | `TENANT-001` | `COMPUTE-001`、`KERNEL-018` |
| `identity-tenancy`:28 | `TENANT-006` 跨租户访问控制中间件 | `TENANT-002` | `KERNEL-018`、`TENANT-009` |
| `identity-tenancy`:39 | `TENANT-007` RBAC 角色与权限 | `TENANT-003` | `KERNEL-018`、`PAG-002` |
| `identity-tenancy`:62 | `TENANT-008` SecretReference 凭据管理 | `TENANT-004` | `KERNEL-002`、`PAG-005` |
| `platform-kernel`:225 | `PAG-002` 高风险 Operation 审批门控 | `TENANT-003` | `TENANT-007` |
| `platform-kernel`:259 | `PAG-004` 只读查询出口 | `TENANT-002` | `TENANT-006` |
| `platform-kernel`:270 | `PAG-005` 租户隔离与 Secret 约束 | `TENANT-002` | `TENANT-006` |
| `platform-kernel`:391 | `KERNEL-019` 权威目标、作用域与新鲜度 | `TENANT-002` | `TENANT-006` |
| `portal-experience`:42 | `UX-004` Web 告警中心与实时通知 | `TENANT-002` | `TENANT-006` |

**处置原则**：`identity-tenancy` 内的 4 行是「退役号自指」——`TENANT-005~008` 正是 `TENANT-001~004` 的继任编号，不能改引到自身，故补真实上游。其余 9 行按语义改引到跨界真实条款（租户上下文→`TENANT-005`、跨租户→`TENANT-006`、角色权限→`TENANT-007`）。

这 13 行是**纯元数据修正**，不改任何需求正文、Scenario 或约束。执行方式为归档后手工改（`MODIFIED` 需整块替换该 Requirement，为改一行 Traceability 而重写整块正文风险更高）。

## Capabilities

| capability | 变更类型 | 需求 |
|---|---|---|
| `identity-tenancy` | ADDED | `TENANT-009`、`TENANT-010` |
| `alert-notification` / `identity-tenancy` / `platform-kernel` / `portal-experience` | 元数据修正（无 Requirement 变更） | 13 行 Traceability 退役引用 |

## Impact

**非目标**

1. 不设 `COMPUTE-002`/`COMPUTE-003`（语义已由 `RT-001` 承载）；
2. 不定义资源规格视图与实例模板（归 C17 `COMPUTE-004`/`COMPUTE-005`）；
3. 不定义三级配额链（已由 `TENANT-011` 完成）；
4. 不定义原地资源调整的证据要求（`PSCALE-004` 归 C24）；
5. 不补造 `TENANT-001~004` 的定义（退役编号，回填会造成引用歧义，C03a 已论证）。

**安全风险与缓解**

- 风险：系统例外被当成新的放行后门。缓解：`TENANT-009` 要求例外必须声明归属与范围、不得覆盖租户隔离、清单外放行须被检出并拒绝 Conformance。
- 风险：能力协商过于乐观导致凭据路径失效。缓解：`TENANT-010` 要求未上报即不可用、降级须报告。

**资源预算**：纯规格，零运行时开销。

**退出判据**

1. `TENANT-009`/`010` 在 `openspec/specs` 与其余 change 零占用（`identity-tenancy` 现有 005~008、011）；
2. 13 行退役引用清理后，`grep -r "TENANT-00[1-4]" openspec/specs/` **零命中**；
3. `validate <change> --type change` 通过；
4. 归档后 `identity-tenancy` 由 5 条变 7 条。
