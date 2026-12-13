# Tasks: define-instance-template-and-spec-view

## 1. 规格产出

- [x] 1.1 `COMPUTE-004` 资源规格视图与实例模板（ADDED，`unified-compute`），6 个 Scenario（规格沿用既有单位、规格视图不是容量权威、模板不暴露 Provider 私有参数、模板经既有执行链落地、不引入新顶层领域对象、模板新版本不改存量实例）。（COMPUTE-004）
- [x] 1.2 `BLUE-006` 黄金路径模板与自服务供给（ADDED，`service-blueprint`），V4.0 原文 2 个 Scenario（模板化供给、不引入外部事实源），正文一字未改，仅 Traceability 首项由 `v2.1 §8.9` 换为 `HNB53-D07` 并补 `A53-07`。（BLUE-006）
- [x] 1.3 `proposal.md` + `design.md`：D1~D8、C17 分段口径、`Application` 缺口、`BLUE-006` 保留处置、待确认 5 项。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`COMPUTE-004` ↔ `COMPUTE-001`**：确认规格视图的四口径报告是**复用**而非重写——`COMPUTE-001` 已定「资源池不维护可写容量副账」，本条只把它落到规格视图这一层，未新增口径。（COMPUTE-004、COMPUTE-001）
- [ ] 2.2 **`COMPUTE-004` ↔ `TENANT-011`**：确认单位口径完全沿用（VRAM 用 MiB、VGPU 用 1–100 百分比、GPU 用整卡数），本条**未引入**第二套单位或厂商折算；配额的计算与校验仍归 `TENANT-011`。（COMPUTE-004、TENANT-011）
- [ ] 2.3 **`COMPUTE-004` ↔ `TENANT-010`**：确认模板「所需能力」的判定来源是 `TENANT-010` 的版本与子特性协商结果（节点粒度），本条**未改写**协商口径、未允许按版本号推导。（COMPUTE-004、TENANT-010）
- [ ] 2.4 **`COMPUTE-004` ↔ `BLUE-001`/`BLUE-002`**：确认「不得内嵌 Provider 私有参数」与 `BLUE-001` 的「隐藏底层 CRD/Chart/Provider 参数」是同一约束；模板的 required/optional 能力仍按 `BLUE-002` 求交集。（COMPUTE-004、BLUE-001、BLUE-002）
- [ ] 2.5 **`COMPUTE-004` ↔ `OP-001`/`OP-002`/`KERNEL-002`**：确认「产出经既有解析与执行链、固定模板版本与 digest」只要求把模板信息带进 `ExecutionPlan`，**未重定义**计划结构与 DAG；`KERNEL-002` 的唯一写入口未被开第二条。（COMPUTE-004、OP-001、OP-002、KERNEL-002）
- [ ] 2.6 **`COMPUTE-004` ↔ `PACK-010`**：确认模板选型与组合求解**分工**成立（design §7）——模板声明 `requires`，跨 Pack 闭包仍归 `PACK-010`；本条**未**让模板承担求解职责，未复制候选集与拒绝原因的语义。（COMPUTE-004、PACK-010）
- [ ] 2.7 **`COMPUTE-004` ↔ `RT-001`**：确认模板与规格视图**不新增执行目标类型**、不绕过三类的本期封闭；模板的产物落到 `RT-001` 已定义的目标类别上。（COMPUTE-004、RT-001）
- [ ] 2.8 **`COMPUTE-004` ↔ `COMPUTE-005`（未产出）/`ACCEL-006`（未产出）**：确认「到期与回收策略」在正文中只要求**声明**，未定义回收判据、宽限期长度、跨集群唯一派发；这些归 `COMPUTE-005` 与 `ACCEL-006`，本轮不越界。（COMPUTE-004、ACCEL-006）
- [ ] 2.9 **`BLUE-006` ↔ `BLUE-001`/`BLUE-002`**：确认黄金路径模板就是 `BLUE-001` 的 ServiceBlueprint 在「分类 + 默认最佳实践」维度上的复用，**未引入 Backstage 类外部目录**，也未另立第二套蓝图抽象。（BLUE-006、BLUE-001、BLUE-002）
- [ ] 2.10 **`BLUE-006` ↔ `MKT-002`/`MKT-004`/`OP-001`**：确认原文中「生成符合模板默认值的 `CompositionRelease`」踩在 §5.9 的三义重叠上，本轮**不改原文**，登记待 §5.9 定夺后统一修订。（BLUE-006、MKT-002、MKT-004、OP-001）
- [ ] 2.11 **`BLUE-006` ↔ `READ-001`**：确认「数据来源为平台 Read Model 而非外部门户缓存」与 `READ-001` 的 stale 标识/幂等/重放契约一致，本条**未定义**投影的新鲜度语义。（BLUE-006、READ-001）
- [ ] 2.12 **`BLUE-006` ↔ `COMPUTE-004`**：确认「Web 服务 / 批处理 / AI 推理」三类是**首批模板集合**，不是枚举上限；`COMPUTE-004` 的可扩展分类条款与之衔接，两处不冲突。（BLUE-006、COMPUTE-004）
- [ ] 2.13 **`Application` 缺口核查**：确认 `openspec/specs/` 确实零定义（仅 `provider-conformance` 的两处字段 Owner 场景作举例），缺口已登记规划 §5.11 与 design §4；本 change 的正文以「既有工作负载对象」措辞回避单方面定义。（COMPUTE-004）

## 3. 反查与既有实现对照

- [ ] 3.1 核实 `pkg/` 与 `cmd/` 是否存在 `InstanceType`、`InstanceTemplate`、`Flavor`、`SpecView` 类类型或字段，确认 `COMPUTE-004` 不覆盖既有概念、也不与既有命名冲突。（COMPUTE-004）
- [ ] 3.2 核实 `cmd/app-market/internal/seed/catalog.go` 是否已有「黄金路径 / 模板 / blueprint」类条目，确认 `BLUE-006` 的分类与既有 catalog 不重复建目录。（BLUE-006）
- [ ] 3.3 核实门户侧是否已有规格/模板的只读接口（`portal-experience` 的 `UX-*` 实现），确认 `COMPUTE-004` 的「只读投影」有可实施落点而非纯新增面。（COMPUTE-004）
- [ ] 3.4 核实 `CompositionRelease` 在 `cmd/app-market` 与 `cmd/apiserver` 的既有结构，与 §5.9 记录的三种字段需求对照，为 2.10 的定夺准备证据。（BLUE-006）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-instance-template-and-spec-view --type change`。
- [x] 4.2 ID 唯一性核查：`COMPUTE-004`、`BLUE-006` 在 `openspec/specs` 与活跃 change 零命中（`COMPUTE-004` 仅见于 C03a/C03 归档件的「归 C17」预留声明）。（—）
- [x] 4.3 编号来源双向核查：先查规划 §3.2 预留（`COMPUTE-004/005` 属 C17、`BLUE-006` 属 C17 且为「保留不动」），再查 spec/change 占用。（—）
- [x] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 `BLUE-006` 行改为已产出待评审、§3.2 `COMPUTE-004` 行拆分为「已产出 / `005` 未产出」、§4.1 W3 波次、§4.4 命名映射新增 C17 行、**新增 §5.11**（C17 分两段 + `Application` 无承载）、§6 与附录登记 C17。（—）
- [x] 4.5 记录 `--all` 与 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [x] 5.1 确认两个 delta **均不含** `## Purpose`（`unified-compute`、`service-blueprint` 均为既有 capability，不得在 delta 中覆盖既有 Purpose）。（—）
- [x] 5.2 已确认：`COMPUTE-004` 追加在 `COMPUTE-001` 之后（现 2 条，`002`/`003` 按 §5.10 刻意不设，故为 001→004 跳号）；`BLUE-006` 追加在 `BLUE-005` 之后，`BLUE-001`~`006` 连续无跳号。**两处均无需重排**。（—）
- [x] 5.3 已补：`unified-compute` 的 Purpose 追加「承载资源规格视图（InstanceType）与实例模板」一句，并新增负清单「不定义实例运行期状态机」；原「不统一工作负载 CRD」负清单**保留**（本 change 未突破该边界）。`validate unified-compute --type spec` → valid。（—）
- [x] 5.4 已补：`service-blueprint` 的 Purpose 追加「提供分类的黄金路径模板与自服务供给入口，使标准场景无需触及底层 CRD 即可交付」；`validate service-blueprint --type spec` → valid。（—）
- [x] 5.5 已确认：§5.9（`CompositionRelease` 三义）与 §5.11（`Application` 无 capability 承载）两处待评审项均已登记，本 change 正文只写「既有工作负载对象」，未擅自定名或补 schema。（—）
