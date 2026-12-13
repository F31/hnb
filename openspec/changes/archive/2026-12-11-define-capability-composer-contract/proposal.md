# define-capability-composer-contract

- **Change ID**: `define-capability-composer-contract`（规划编号 C05 的规格部分，V5.3 交付名 `deliver-capability-composition`）
- **Tier**: T1（纯契约；Composer 为按需运行的规划器，不新增常驻控制面、不改内核）
- **影响平面**: Extension / Assembly 平面（能力组装与组合锁定）；跨平面引用 `runtime-target` 的能力快照与 `composition-operation` 的释放链
- **受影响 specs**:
  - `extension-runtime`（+ADDED `PACK-010` 能力求解与可重现最小满足集、`PACK-011` 组合锁定与运行期解耦、`PACK-012` 离线组装确定性与外部组件边界）
- **依赖 change**:
  - `define-minimal-pack-provider-contract`（C02a，已归档）——`PACK-001` 三对象分离与 `PACK-002` Release 最小清单已定；本 change 只消费这些声明，不重定义对象。
  - `harden-capability-pack-runtime`（C02，已归档）——`PACK-003` 六种执行形态与 `PACK-007` 常驻/峰值双口径预算是软目标排序的输入；`PACK-009` 信任域是强约束过滤的依据。
  - `harden-operation-handoff`（C04，已归档）/ `define-durable-intent-handoff`（C04a，已归档）——`OP-001`/`OP-002`/`OP-005` 定 `CompositionRelease`→`ExecutionPlan`→`Operation` 与补偿；本 change 只要求「锁定结果落成该对象并经 Operation 执行」。
  - `define-v5-architecture-decisions`（C01，已归档）——`KERNEL-002` Operation 唯一写入口是「Composer 不得直接写目标」的上游依据。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`TENANT-011` 配额语义与 `COMPUTE-001` 公共资源语言是容量过滤的单位口径。
- **未归档但属交付前置**: V5.3 change 表列 C05 依赖 `C02, C03, C04`，其中 **C03 `define-unified-compute-contracts` 尚未产出**。本 change 的**规格**不引用任何 C03 计划中的对象（增强规格视图、裸金属归位），求解的容量过滤只用已归档的 `TENANT-011` + `COMPUTE-001`，故规格可先行；**交付**仍应在 C03 归档之后启动，已在 design §10 与规划 §5 记录。
- **迁移影响**: 纯规格追加。`PACK-010~012` 在主规格与其余 change 零占用；`extension-runtime` 既有 9 条 Requirement 正文不改，Purpose 不覆盖。
- **回滚策略**: 纯规格变更。回滚即删除本 change；`extension-runtime` 回到 9 条。

## Why

**1. 求解若不强制「候选 + 拒绝原因」，实现会退化成黑箱推荐器。** 用户看到「无法组装」时无法区分三种情况：能力真的不存在、被安全策略挡住、还是授权没给。三者处置完全不同——第一种要换方案，第二种要改配置，第三种只是缺一个审批。而黑箱推荐器最坏的后果不是给错答案，是**给不出可复现的答案**：同一次输入换个时间跑出不同结果，事后无法解释为什么这样装。

**2. 「锁定后不依赖 Composer 在线」是反直觉约束，不写成规格就一定会被违反。** Composer 天然坐在提交链路上（要组装就得先求解），实现时顺手把它的可用性当成前置最省事，于是它一挂，整个平台的部署、调度、恢复全部停摆。V5.3 把这条列为 `HNB53-R11` 与验收项 `A53-10`，正是因为这是最容易犯、代价又最大的错。

**3. 隔离网络的用户最不能联网，却最容易被「联网求解 + 本地缓存兜底」糊弄。** 离线场景下的确定性有两层：结果要可复现（否则同一环境两次装出两个样），制品要可验证（否则离线就成了绕过签名与 SBOM 的后门）。这两条不写死，离线部署就会变成「先联网解一次，再拷过去」，而那个网络本来就不该通。

**4. 「AI 不能授权」需要在组装入口处堵住，而不是在 AI-Ops 里提醒。** C20 的只读诊断会自然产出「建议启用这些能力」的结论。若不在这里写明授权主体只有人员或既有确定性策略，那么「建议」在落地时变成「一键应用」只是时间问题。

## What Changes

### 一、`PACK-010` 能力求解与可重现最小满足集（ADDED，`extension-runtime`）

- 求解输入 SHALL 固定为三件：能力意图（Profile + `required`/`optional`/`constraints`）、**带固定标识**的 `CapabilitySnapshot`（含来源序列与新鲜度，引 `RT-003`/`RT-005`）、现有组件发现结果。SHALL NOT 使用无来源、无观测时间的即席清单。
- 约束 SHALL 分两级：强约束先过滤（版本区间、安全与信任域、授权、Owner、版本、容量、离线制品可用性），软目标再稳定排序（复用已存在 > 常驻成本 > 性能 > 维护成本）。常驻成本排序 SHALL 用 `PACK-007` 的双口径，SHALL NOT 另立预算模型。
- 输出 SHALL 为候选集并逐项标注满足情况与拒绝原因；SHALL NOT 只给单一结论、SHALL NOT 静默丢弃候选。
- 求解 SHALL 产出最小满足集：未被 `required`、未被选中 `optional`、且非传递依赖的能力 SHALL NOT 进入闭包。
- 求解 SHALL 为确定性算法；模型推理 MAY 解释差异，SHALL NOT 参与可行性判定与排序。
- 输入不足（快照过期、能力未上报、版本不可判定）SHALL 列为未知项并给保守候选或拒绝，SHALL NOT 以默认值当真。
- 与 `PACK-004` 分工：本要求管跨 Pack 组合求解，单次安装/升级预检归 `PACK-004`，二者不得互相替代。

### 二、`PACK-011` 组合锁定与运行期解耦（ADDED，`extension-runtime`）

- 求解结果经授权后 SHALL 锁定为 `CompositionRelease`，固定 digest、各 Release 版本、快照标识、依赖闭包与变更计划；对象结构与执行语义归 `OP-001`/`OP-002`，本要求 SHALL NOT 重定义。
- 授权 SHALL 由人员或既有确定性策略给出；**AI SHALL NOT 授权组合变更**。
- 组合变更 SHALL 经 Operation 执行（`KERNEL-002`）；Composer SHALL NOT 直接写目标、SHALL NOT 建第二条写路径。
- 锁定后常规提交、调度、恢复 SHALL NOT 依赖 Composer 在线；Composer 停止时已锁定组合 SHALL 仍可提交、运行、恢复。
- SHALL NOT 因环境变化静默替换已运行 Provider 或改写已锁定组合；漂移只报告差异并生成候选。
- 未被要求的 Pack SHALL NOT 被隐式拉起；未被启用的能力 SHALL NOT 因一次组装而安装或启用。
- 执行失败 SHALL 按 `OP-005` 补偿并回到组合前状态；补偿结果不可判定时 SHALL 标记需人工介入，SHALL NOT 报成功。
- 锁定记录 SHALL 保存求解输入摘要与拒绝项，使选择理由事后可审计。

### 三、`PACK-012` 离线组装确定性与外部组件边界（ADDED，`extension-runtime`）

- 离线约束生效时 SHALL 只用本地制品与本地缓存 Release；缺失 SHALL 拒绝并列出缺失 Pack 与 digest，SHALL NOT 联网回源、SHALL NOT 静默降级为在线求解。
- 离线 SHALL NOT 放宽任何强约束：安全、授权、Owner、版本、容量照常过滤；SHALL NOT 因无法联网而跳过签名与 SBOM 校验。
- 同意图 + 同快照标识 + 同离线制品集 SHALL 产出同一结果与同一 digest；制品集变化 SHALL 使既有结果失效并要求重解。
- 外部已管理组件（`PACK-003` 的外部连接器形态）SHALL 标注 external，治理模式与 `PROV-011` 一致；组装与卸载 SHALL NOT 删除或接管 external 组件。
- `AssemblyMode`（`DeployOnDemand`/`ActivateOnDemand`/`AdaptiveAssembly`）SHALL 在锁定记录登记，SHALL NOT 被当作成熟度等级；模式定「何时组装」，`PACK-003` 的执行形态定「跑在哪里」。
- 隔离环境 Composer 不可用且已有锁定组合时，业务按 `PACK-011` 继续运行；需重新组装时 SHALL 明示求解不可用及影响范围。

## Capabilities

| capability | 变更类型 | 需求 |
|---|---|---|
| `extension-runtime` | ADDED | `PACK-010`、`PACK-011`、`PACK-012` |

不改任何既有 Requirement 正文。**但 Purpose 必须改写**：现 Purpose 含「本 capability 不定义能力组装与依赖求解（`PACK-010~012`，属 Composer）」——该句在 C02a 归档时是准确的（预留声明），本 change 归档后即变成**错误陈述**（本 capability 已定义这三条）。归档后须把该句从「不定义」改为「定义」，并把负清单换成仍属他处的对象（`provider-conformance`、`read-model-contracts`、`app-market`）。已登记 tasks 5.3，理由见 design §2 末段。

> 这是本轮的一处自查修正：初稿曾写「该句仍成立、无需改写 Purpose」——错在把「编号被补齐」与「负清单仍准确」当成一回事。负清单声明的是**本 capability 不做什么**，一旦做了就必须改，否则 Purpose 与正文自相矛盾。

## Impact

**非目标（本 change 明确不定义）**

1. 不定义 `CompositionRelease` / `ExecutionPlan` 的结构与 DAG 语义（归 `OP-001`/`OP-002`）；
2. 不定义单次安装/升级的前置预检（归 `PACK-004`）；
3. 不定义场景 Profile 的目录与门户展示（V5.3 §3.10，产品层）；
4. 不定义求解算法实现（图算法、排序实现留实现选择）；
5. 不定义 AI-Ops 的诊断与建议流程（归 C20 `AIOP-002~006`）；
6. 不定义能力目录与市场发布模型（归 `app-market`）。

**安全风险与缓解**

- 风险：意图被篡改可诱导安装高危 Pack。缓解：安全与信任域属强约束过滤，`PACK-009` 宿主准入仍独立生效；锁定须人员或确定性策略授权。
- 风险：离线场景成为校验绕道。缓解：`PACK-012` 明写离线不得跳过签名与 SBOM。
- 风险：external 组件被组合卸载误删。缓解：`PACK-012` 禁止删除或接管 external，与 `PROV-011` 治理模式对齐。

**资源预算**：规格层零运行时开销。实现时求解是**按需 CPU 计算**，无常驻进程、无独立数据库；`A53-10` 的验收正是「Composer 停止后已锁定组合仍可运行」。

**退出判据**

1. `PACK-010~012` 在 `openspec/specs` 与其余 change 零占用（已核）；
2. 与 `PACK-001`~`009`、`OP-001`~`014`、`RT-003`/`RT-005`、`KERNEL-002`/`KERNEL-019`、`PROV-011`、`TENANT-011`、`COMPUTE-001` 零语义冲突；
3. `validate <change> --type change` 通过；
4. 归档后 `extension-runtime` 由 9 条变 12 条，`PACK` 编号在 001~012 连续无跳号。
