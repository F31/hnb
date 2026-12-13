# Tasks: define-capability-composer-contract

## 1. 规格产出

- [x] 1.1 `PACK-010` 能力求解与可重现最小满足集（ADDED，`extension-runtime`），6 个 Scenario（强约束先过滤软目标后排序、被拒候选必须带原因、同输入可重现、不装入未被要求的能力、无解不产生部分组合、快照过期须列为未知项）。（PACK-010）
- [x] 1.2 `PACK-011` 组合锁定与运行期解耦（ADDED，`extension-runtime`），6 个 Scenario（Composer 停止后已锁定组合仍可运行、AI 不能授权、不静默替换已运行 Provider、未启用 Pack 不被隐式拉起、失败不留半安装、锁定记录可追溯）。（PACK-011）
- [x] 1.3 `PACK-012` 离线组装确定性与外部组件边界（ADDED，`extension-runtime`），6 个 Scenario（离线缺制品拒绝并列 digest、离线不放宽强约束、同输入同结果、制品集变化使旧结果失效、external 不被误删、模式不是成熟度等级）。（PACK-012）
- [x] 1.4 `proposal.md` + `design.md`：D1~D12 取舍、风险表、待确认事项 5 项。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`PACK-010` ↔ `PACK-004`**：确认分工写死在正文——`PACK-004` 管单次安装/升级前置预检，`PACK-010` 管跨 Pack 组合求解，且明写「不得互相替代」；求解结果不豁免预检。（PACK-010、PACK-004）
- [ ] 2.2 **`PACK-010` ↔ `PACK-007`**：确认常驻成本排序**复用** `PACK-007` 的常驻/峰值双口径，本条**未另立**预算模型；`PACK-007` 正文未修改。（PACK-010、PACK-007）
- [ ] 2.3 **`PACK-010` ↔ `RT-003`/`RT-005`**：确认求解输入用的是**带标识**的 `CapabilitySnapshot`（含来源序列与新鲜度），本条**未重定义**快照结构与观测契约，只要求「使用被固定的标识」。（PACK-010、RT-003、RT-005）
- [ ] 2.4 **`PACK-010` ↔ `PACK-001`/`PACK-002`**：确认求解消费的 `provides`/`requires`/版本区间全部来自既有声明，本条**未列出第二套 Pack 字段**（避免 `AI-002`/`AI-010` 式的双处定义）。（PACK-010、PACK-001、PACK-002）
- [ ] 2.5 **`PACK-010` ↔ `KERNEL-019`**：确认「权威目标、作用域与新鲜度校验」的判定归内核，本条只在求解侧要求标注未知项与保守候选，**未改写**内核校验口径。（PACK-010、KERNEL-019）
- [ ] 2.6 **`PACK-010` ↔ `TENANT-011`/`COMPUTE-001`**：确认容量过滤使用既有配额单位与公共资源语言，本条**未引入**第二套资源单位或容量四口径之外的新口径。（PACK-010、TENANT-011、COMPUTE-001）
- [ ] 2.7 **`PACK-011` ↔ `OP-001`/`OP-002`**：确认 `CompositionRelease` 的对象结构、`ExecutionPlan` 生成与 DAG 语义全部归 `OP-*`，本条**只要求**「锁定结果落成该对象并固定 digest/版本/快照标识/闭包/变更计划」，未重定义 schema。（PACK-011、OP-001、OP-002）
- [ ] 2.8 **`PACK-011` ↔ `KERNEL-002`**：确认「组合变更经 Operation 执行、Composer 不得直接写目标」与唯一写入口一致，本条**未开**第二条写路径。（PACK-011、KERNEL-002）
- [ ] 2.9 **`PACK-011` ↔ `OP-005`**：确认失败补偿语义**引用**而非重写；「补偿结果不可判定标人工」是否已由 `OP-005` 覆盖需评审确认（若已覆盖则本条为重复陈述，应删或改为引用）。（PACK-011、OP-005）
- [ ] 2.10 **`PACK-011` ↔ `PACK-005`**：确认「组合卸载」与 `Disable` 三阶段不是同一动作——前者按组合闭包移除，后者是单 Pack 的停用与数据保护；本条**未复用**`PACK-005` 的三阶段，也未放宽其数据保护。（PACK-011、PACK-005）
- [ ] 2.11 **`PACK-012` ↔ `PROV-011`**：确认 external 的治理模式映射成立（`Observe`/`Govern` 属 external，`Adopt`/`Manage` 属平台持有），本条**未改写**治理模式取值，只要求标注与一致。（PACK-012、PROV-011）
- [ ] 2.12 **`PACK-012` ↔ `PACK-003`**：确认「外部连接器」形态与 external 标注是同一概念；`AssemblyMode`（何时组装）与执行形态（跑在哪里）**两个维度已分开表述**，未混为一级分类。（PACK-012、PACK-003）
- [ ] 2.13 **`PACK-012` ↔ `PACK-002`**：确认「是否提供离线制品」字段确由 `PACK-002` 的 Release 最小清单承载，离线求解的可用性判定**有字段可依**，非新造字段。（PACK-012、PACK-002）

## 3. 反查与既有实现对照

- [ ] 3.1 核实 `pkg/` 与 `cmd/` 是否存在组合求解相关类型或字段（含 `Composer`、`Assembly`、`CapabilityIntent`、`Composition`、`Solve` 命名），确认三条新增需求不覆盖既有概念。（PACK-010、PACK-011、PACK-012）
- [ ] 3.2 核实 `cmd/app-market` 与 `cmd/apiserver` 中 `CompositionRelease` 的既有结构：`MKT-002`/`MKT-004` 将其列为**市场发布单元**，`OP-001` 将其视为**执行链输入**，本 change 又用它承载**组装产物**——三者是否同一对象类型、字段是否兼容，需给出结论（design §12.6 已列为待确认）。（PACK-011、MKT-002、OP-001）
- [ ] 3.3 核实 `cmd/app-market/internal/seed/catalog.go` 是否已有 Composer/组装类条目（如 GPUStack、Kueue 相关 seed），确认 `PACK-012` 的 external 标注与既有 catalog 不冲突。（PACK-012）
- [ ] 3.4 核实既有 `CapabilitySnapshot` 投影路径（`RT-003`/`RT-008`）可供求解读取，确认 `PACK-010`「使用被固定的快照标识」有可实施落点。（PACK-010、RT-003）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-capability-composer-contract --type change`。
- [x] 4.2 全库 ID 唯一性核查：`PACK-010`、`PACK-011`、`PACK-012` 在 `openspec/specs` 与活跃 change 零命中（仅出现在 C02a/C02 归档件的「不定义」预留声明中）。
- [x] 4.3 编号来源双向核查：既查 spec/change 占用，**也查规划 §3.1 的预留归属**（`extension-runtime` 行明写 `PACK-010~012` 属 C05）。此项来自 C16 占用 `SERV-007/008` 的教训，已写入 design §1。
- [x] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 `extension-runtime` 行改为已产出、§4.1 W3 波次、§4.4 命名映射新增 C05 行、§5 新增 C03 缺口条目（W3 表与关键路径均跳过 C03）、§6 与附录登记 C05。（—）
- [x] 4.5 记录 `--all` 与 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [x] 5.1 确认 `extension-runtime` delta **不含** `## Purpose`（既有 capability，不得在 delta 中覆盖既有 Purpose）。（—）
- [x] 5.2 已确认：`PACK-010`/`011`/`012` 追加在 `PACK-009` 之后，落库顺序即 010 → 011 → 012，**无需重排**。（—）
- [x] 5.3 已改写：Purpose 定义范围并入「组合阶段——跨 Pack 可重现最小满足集求解、组合锁定与运行期解耦、离线组装确定性与外部组件边界」；负清单换为 `provider-conformance`、`read-model-contracts`、`app-market`。`validate extension-runtime --type spec` → valid。（—）
- [x] 5.4 已核对：`PACK-001`~`012` 全部存在（12 条），**无跳号**。落库物理顺序为 001/002/004/005/006/003/007/008/009/010/011/012（003 在 C02a 时就排在 006 之后，属历史位置，非跳号）。（—）
