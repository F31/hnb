# define-instance-template-and-spec-view

- **Change ID**: `define-instance-template-and-spec-view`（规划编号 C17 的规格部分，V5.3 交付名 `deliver-instance-blueprints-and-resource-fabric`）
- **Tier**: T1（纯契约；不新增常驻组件、不改内核、不引入新顶层领域对象）
- **影响平面**: 通算/智算公共治理面（规格视图与模板）；跨平面引用 `service-blueprint` 的蓝图与能力协商、`composition-operation` 的解析执行链
- **受影响 specs**:
  - `unified-compute`（+ADDED `COMPUTE-004` 资源规格视图与实例模板）
  - `service-blueprint`（+ADDED `BLUE-006` 黄金路径模板与自服务供给，属 V5.3「V4.0 保留不动」的三条之一）
- **依赖 change**:
  - `define-v5-architecture-decisions`（C01，已归档）——`KERNEL-002` 唯一写入口是「模板不得直接写目标」的上游依据。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`TENANT-011` 的配额单位（VRAM 用 MiB、VGPU 用 1–100 百分比、GPU 用整卡数）是规格视图**唯一**允许的单位口径。
  - `define-unified-compute-contracts`（C03，已归档）——`TENANT-010` 能力按版本与子特性协商是模板「所需能力」的判定来源；`COMPUTE-002/003` 已确认不单设，本 change 不回头补。
  - `define-capability-composer-contract`（C05，已归档）——`PACK-010` 求解输出候选集与拒绝原因；本 change 的模板选型**不是**求解，二者分工已写入正文。
- **本 change 刻意不含**: `COMPUTE-005`（联合预留、租约、跨集群）。V5.3 change 表对 C17 写明「Application 实例模板可先依赖 C03a/C04a 单独交付；**联合预留、租约、跨集群另证**」，且 C17 的完整依赖是 `C03,C04,C06,C07`（复杂协同）。租约与跨集群派发要碰加速器回收（`ACCEL-006`）与调度责任链（C07 `SCHED-*`）、高速网络（C13 `FABRIC-*`），三者均未产出。故本轮只落「模板先行」，`COMPUTE-005` 保持在规划 §3.2 的未产出状态，已记入 §5.11。
- **迁移影响**: 纯规格追加。`COMPUTE-004`、`BLUE-006` 在 `openspec/specs` 与其余 change 零占用（`COMPUTE-004` 只出现在 C03a/C03 归档件的「归 C17」预留声明里）；`unified-compute` 既有 1 条、`service-blueprint` 既有 5 条 Requirement 正文均不改。
- **回滚策略**: 纯规格变更。回滚即删除本 change；两个 capability 回到 1 条与 5 条。

## Why

**1. 没有规格视图，「三类目标 + 四口径容量」在用户侧是空的。** C01 的 `RT-001` 定了本期三类执行目标，C03a 的 `COMPUTE-001` 定了物理/可分配/已分配/实际使用四口径，但**用户申请环境时不看四口径**，只看「有什么规格可选」。缺这一层，实现只能用两种坏办法补：把节点标签直接暴露成规格（耦合集群细节），或在门户里写死一份规格清单（第二套容量副账，且与四口径对不上）。V5.3 §5.5 把 InstanceType 明确定义为「资源规格视图」，就是要求它**只投影、不拥有**。

**2. 实例模板是把「算力即服务」压回既有领域的那道闸门。** V5.3 §5.7 的结论很硬：算力实例是产品工作台，不是新顶层领域；用 ServiceBlueprint/Profile + Application + InstanceType + Lease 实现，`ComputeInstance` 不进入本期必需对象，并且**只有证明 Application 无法表达必要生命周期、访问或计量语义后**才可提新领域 ADR。这条结论如果不落成规格正文，实现时「顺手新建一个 `ComputeInstance` CRD」几乎必然发生——因为它看起来更干净、更贴合「算力实例」这个词，而代价是多出一个顶层领域、一套新的配额与计量路径。

**3. 「模板」最容易变成 Provider 参数的透传口。** 模板一旦允许写 Chart 值或 CRD 字段，就退化成 YAML 片段库：默认值失去意义、升级无法编排、能力协商形同虚设，用户看到的「受支持选项」与实际可填的字段两套并存。`BLUE-001` 已经把「隐藏底层 CRD/Chart/Provider 参数」写进服务蓝图，实例模板必须守同一条线。

**4. 黄金路径模板缺位时，自服务会退化成「找一个外部 IDP」。** V5.3 的处置是复用 Blueprint 而不引入 Backstage（`BLUE-006` 是 V4.0 三条「保留不动」之一）。若平台不提供分类模板与自服务入口，业务侧自建门户的结果一定是外部门户变成事实源——版本与状态查两处、审批走两条链，平台侧再也没有权威目录。

## What Changes

### 一、`COMPUTE-004` 资源规格视图与实例模板（ADDED，`unified-compute`）

- InstanceType SHALL 是只读投影。CPU、内存、整卡数、VRAM（MiB）、VGPU（1–100 百分比）SHALL 沿用 `TENANT-011` 的单位与作用域，SHALL NOT 定义第二套资源单位、厂商折算系数或可写容量副账。
- 规格视图的容量 SHALL 按 `COMPUTE-001` 四口径分别报告，SHALL NOT 以单一「分配率」替代（复用 `COMPUTE-001` 既有判据，不重写）。
- 实例模板 SHALL 声明：分类、默认值及其来源、所需能力、网络与存储 Profile、到期与回收策略。
- 模板分类 SHALL 为**可扩展声明**，SHALL NOT 成为调度、计量或配额分支的硬编码枚举（V4.0 §4.11 已警告过「把工作负载硬编码为训练/推理」这一错误）。
- 模板 SHALL NOT 内嵌 Provider 私有参数、Chart 值或 CRD 字段，只通过受支持选项暴露（与 `BLUE-001` 同一约束）。
- 模板产出 SHALL 经既有解析与执行链落成**既有**工作负载对象（Application / AIJob / ModelService 之一），SHALL NOT 直接写目标（`KERNEL-002`）。
- SHALL NOT 引入 `ComputeInstance` 等新顶层领域对象；只有 ADR 证明既有对象无法表达生命周期、访问与计量语义时才可提出。
- 模板 SHALL 版本化且不可变；存量实例 SHALL 固定其引用版本，模板新版本 SHALL NOT 静默迁移存量实例。

### 二、`BLUE-006` 黄金路径模板与自服务供给（ADDED，`service-blueprint`，V4.0 原文保留）

- 按 Web 服务 / 批处理 / AI 推理分类的黄金路径模板，模板内含网络、存储、安全与可观测的默认最佳实践。
- 租户 SHALL 能通过自服务流程（CLI 或 Portal）基于模板申请环境。
- 平台价值 SHALL 以 DORA 指标度量；SHALL NOT 将外部 IDP 门户作为服务目录的事实源。

> 本条为 V5.3 明确的「V4.0 文档内 Requirement：保留不动」三条之一（另两条 `COST-001`、`STO-009`）。**正文与 Scenario 一字未改**，只把 Traceability 的首项从 V4.0 的 `v2.1 §8.9` 换成了在 V5.3 里真正承载它的决议编号 `HNB53-D07`（算力实例复用 Application/Blueprint）。理由见 design §5。

## Capabilities

| capability | 变更类型 | 需求 |
|---|---|---|
| `unified-compute` | ADDED | `COMPUTE-004` |
| `service-blueprint` | ADDED | `BLUE-006` |

两个 capability 的 Purpose 均需在归档后做**描述性**补充（不改任何 Requirement 行为）：`unified-compute` 现 Purpose 只讲「统一语言与治理、不统一工作负载 CRD」，未含规格视图与模板；`service-blueprint` 现 Purpose 只讲「应用/数据库/中间件蓝图、能力协商、首批服务、Binding」，未含黄金路径模板与自服务。已登记 tasks 5.3、5.4。

## Impact

**非目标（本 change 明确不定义）**

1. 不定义 `COMPUTE-005` 的联合预留、租约与跨集群唯一派发（依赖 C06/C07/C13，见上「本 change 刻意不含」）；
2. 不定义 Application 对象本体与状态机（本库无 capability 承载，见 design §4 与规划 §5.11）；
3. 不定义加速器回收与分时复用判据（归 `ACCEL-006` 与 C06）；
4. 不定义调度意图到队列的映射（归 C07 `SCHED-*`）；
5. 不定义门户信息架构与交互（V5.3 §3.10，产品层）；
6. 不定义 `CompositionRelease` 的对象 schema（归 `app-market` / `composition-operation`，与 §5.9 的三义重叠问题一并待评审）。

**安全风险与缓解**

- 风险：模板成为绕过审批的直写通道。缓解：正文写死「产出经既有解析与执行链、不得直接写目标」，执行链的审批与 fencing 仍由 `OP-*` 与 `KERNEL-002` 承担。
- 风险：规格视图被当作容量权威导致超卖。缓解：`COMPUTE-004` 明写只读投影 + 四口径，与 `COMPUTE-001` 的「资源池不维护可写容量副账」同一判据。
- 风险：模板偏好下推成为租户越权配置入口。缓解：模板只暴露受支持选项，能力可执行性仍由 `TENANT-010` 的协商结果与 `BLUE-002` 的 required/optional 交集决定。

**资源预算**：规格层零运行时开销。实现时规格视图是既有事实源的投影查询，模板是声明式数据（可存于既有配置/发布对象），无新增常驻进程。

**退出判据**

1. `COMPUTE-004`、`BLUE-006` 在 `openspec/specs` 与其余 change 零占用（`COMPUTE-004` 仅见于 C03a/C03 归档件的预留声明）；
2. 与 `COMPUTE-001`、`TENANT-010`、`TENANT-011`、`BLUE-001`/`BLUE-002`、`OP-001`/`OP-002`、`KERNEL-002`、`RT-001`、`PACK-010` 零语义冲突；
3. `validate <change> --type change` 通过；
4. 归档后 `unified-compute` 1→2 条、`service-blueprint` 5→6 条，`BLUE` 编号 001~006 连续。
