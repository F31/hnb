# define-storage-ingress-and-quota-contracts

- **Change ID**: `define-storage-ingress-and-quota-contracts`（规划编号 C23）
- **Tier**: T1（纯契约；不新增组件、不改内核，只把存储后端接入形态与配额生效判据写死）
- **影响平面**: 存储与资源平面（`workload-storage-control-plane` 的接入与配额契约）
- **受影响 specs**:
  - `workload-storage-control-plane`（+ADDED `STO-007` 通用存储后端接入与可配置映射）
  - `workload-storage-control-plane`（+ADDED `STO-008` 后端侧配额与 QoS 联动）
  - `workload-storage-control-plane`（+ADDED `STO-009` 工作空间存储配额动态供给，V4.0 原文保留）
- **依赖 change**:
  - `define-v5-architecture-decisions`（C01，已归档）——`STO-001` 的分离模型（驱动包/驱动安装/后端/Offering/Binding）是接入形态建模的底座；`STO-004` 的唯一写入口决定了「新增一条接入路径」不得自带写旁路。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`TENANT-011` 的三级配额链与 `Storage` 单位（MiB）；`STO-009` 的租户上限约束以它为准。
  - `define-unified-compute-contracts`（C03，已归档）——`TENANT-010` 的「能力按版本与子特性协商、不得由版本号推导」是本 change 判定能力的上位口径。
  - `harden-in-place-resource-adjustment`（C24，已归档）——`PSCALE-004` 的「实证判据」与本 change `STO-008` 的「生效证据」同一主题，措辞与粒度须保持一致。
- **本 change 的一处登记纠错（重要）**: 规划 §3.1 把 `STO-007`/`STO-008` 登记为 **MODIFIED**、把 `STO-009` 登记为 **保留**，但 `openspec/specs/workload-storage-control-plane` **只有 `STO-001`~`006`，这三条从未落库**（V4.0 第 1045/1062/1079 行有原文，V5.3 第 1328/1329 行修订了前两条，第 1193 行把 `STO-009` 列入「保留不动」）。`MODIFIED` 要求 delta 标题与主规格逐字一致，无原块时归档直接报 `header not found`，故三条全部用 **ADDED**。这不是「新立需求」——它属 §5.12 已记录的系统性登记错误，本 change 是**该判据的首次制度性落地**（C24 只改了 `PSCALE-004` 一行，C23 的三行按 §5.12 兑现）。
- **迁移影响**: 纯规格追加。`STO-007`/`008`/`009` 在 `openspec/specs` 与活跃 change 零命中（仅出现在 C24 归档件的「C23 须改 ADDED」声明里，属预留）。`workload-storage-control-plane` 既有 6 条 Requirement 正文一字不改；Purpose 不覆盖（归档后仅做描述性补充，见 tasks 5.3）。
- **回滚策略**: 纯规格变更。回滚即删除本 change；`workload-storage-control-plane` 回到 6 条。

## Why

**1. 「CSI 已接入」被当成「配额已解决」，是这类项目最常见的误判。** V4.0 自己写了这条边界（第 1042 行）：CSI 只负责卷的生命周期（创建/扩容/删除/挂载），**不负责目录级配额**。但当多个团队共享同一个文件系统时，容量约束只能靠阵列 REST API 设置目录配额或 NFS quota 达成。若平台把「这个后端已经接了 CSI」当作「配额已生效」，结果是：门户显示配额已设置，用户照样能写爆，而且**超卖发生在共享卷里，事后无法按租户切分**。

**2. V4.0 的需求正文把「接入机制」与「访问形态」写成了同一个列表。** 原文是「块（CSI）、文件（NFS/SMB/Lustre）、对象（S3）三类后端接入模式」——读起来像三个对等选项，隐含了一个错误对应：**块走 CSI，文件走原生协议，对象走 S3 API**。但文件系统同样可以（且越来越多）通过 CSI 驱动接入。这个混写在实现上的后果不是"少支持一种"，而是**多出一条旁路**：文件形态被实现成原生挂载后，它不经过 `STO-004` 的 ExecutionPlan 与 Operation，也不进入 `STO-003` 的容量与健康上报——那条路径上的供给**脱离治理**，而它恰恰是最容易失控的一条（共享文件系统、容量大、租户多）。

V5.3 第 1328 行的修订「修正为块/文件均可通过 CSI；对象、目录配额与阵列数据服务采用相应扩展接口」正是纠这一点。所以本条的修订不是"把枚举值改一改"，而是**把单一枚举拆成两个正交维度**：接入机制（CSI / 原生协议客户端 / 后端扩展接口）× 访问形态（块 / 文件 / 对象）。

**3. 「已提交配额请求」不等于「已强制生效」。** V4.0 只要求"接口不可用时标注仅记账"，但真实世界里更常见的是**接口能调通、返回接受、实际没生效**（异步配额任务失败、阵列侧策略覆盖、配额对象未 observed）。V5.3 第 1329 行补的正是这句：「强制配额必须有后端生效证据；不可用时仅记账并明确展示」。若平台以返回码判定，看板会全绿——**结论与事实脱钩**，且这类偏差在验收时无法用"我们配了"来辩护。

这条与本批 `PSCALE-004`（不重启须有身份连续性证据）、`TENANT-010`（能力须实测协商而非版本推导）是同一主题：**不得把意图、请求或版本声明当作事实**。

**4. 「保留不动」的条目最容易没人验证。** V5.3 把 `STO-009` 列入「V4.0 文档内 Requirement：保留不动」三条之一（另两条 `COST-001`、`BLUE-006`）。但"不修订"不等于"仍然成立"：`STO-009` 要求「缩容 SHALL 校验实际用量」，而实际用量在 `STO-003` 里**允许是 `Unknown`/`NotReported`**（云盘只报配额的场景）。用量不可知时，这条要求无法执行。本 change 的处理是：**正文与 Scenario 一字不改**（保留条的意义就在这里），把缺口登记为待确认项，交实现与后续变更定夺——而不是悄悄在保留条上打补丁。

## What Changes

### `STO-007` 通用存储后端接入与可配置映射（ADDED，`workload-storage-control-plane`）

- 接入 SHALL 以**两个独立维度**建模：接入机制（CSI 驱动 / 原生协议客户端 / 后端扩展接口）与访问形态（块 / 文件 / 对象）；SHALL NOT 用单一枚举把两者混为一谈。
- **文件形态 MAY 通过 CSI 接入**，平台 SHALL NOT 因形态为文件而假定必须使用原生挂载。
- 每类接入的连接参数、StorageClass 模板（存储池、协议、QoS、冗余策略）与容量档位 SHALL 可配置，SHALL NOT 硬编码厂商名或阵列型号，SHALL NOT 要求为每个新阵列发版。
- 接入前 SHALL 以目标能力快照校验驱动与特性可用性；不通过时 SHALL 在**计划阶段**拒绝并列出缺失项（`CAPABILITY_MISSING`），SHALL NOT 创建半成品 PVC。
- 对象形态 SHALL 遵循 `STO-006` 边界，SHALL NOT 被表示为 StorageClass/PV/PVC。
- 模板变更 SHALL 只作用于此后新供给的卷，SHALL NOT 就地改写存量 PVC。

### `STO-008` 后端侧配额与 QoS 联动（ADDED，`workload-storage-control-plane`）

- SHALL 区分**卷配额**（CSI 卷容量，PVC 层生效）与**后端侧配额**（目录/阵列卷配额，须走后端接口）两种语义；把「CSI 已接入」当「配额已解决」SHALL 视为违反。
- SHALL NOT 把「已提交配额请求」表述为「已强制生效」；强制生效 SHALL 有后端生效证据（读回值、observed 状态或等效凭据）。
- 证据缺失或未在观察窗口内出现时 SHALL 标注「仅记账，无强制隔离」，SHALL NOT 标记已强制。
- 「仅记账」SHALL 在看板与审计中如实反映，SHALL NOT 计入任何声称配额已强制的报表或验收结论。
- QoS 约束 SHALL 仅在后端声明支持时启用，SHALL NOT 伪造限速结果或把未生效档位显示为已生效。

### `STO-009` 工作空间存储配额动态供给（ADDED，V4.0 原文保留）

- 正文与 2 个 Scenario **一字未改**，`Traceability` 亦未动（`STO-002`、`OP-002` 在本库均有定义，无需元数据修正）。
- 缺口登记（不改正文）：实际用量为 `Unknown`/`NotReported` 时「缩容校验实际用量」无判据，见 design §7。

## Capabilities

| capability | 变更类型 | 需求 |
|---|---|---|
| `workload-storage-control-plane` | ADDED | `STO-007`、`STO-008`、`STO-009` |

`workload-storage-control-plane` 的 Purpose（「驱动、后端系统、服务规格、StorageClass 映射、容量健康和受治理操作」）**未含**「接入形态的两维建模」与「配额生效证据」——归档后须补一句描述性文字（tasks 5.3），不改任何 Requirement 行为。

## Impact

**非目标（本 change 明确不定义）**

1. 不定义 CSI 驱动的实现、版本或厂商清单（`provider-conformance` 与目标认证决定）；
2. 不定义对象存储的桶服务契约（归 `STO-006` 与 `artifact-storage`）；
3. 不定义阵列侧配额接口的协议与字段（各厂商扩展接口，写死即过期）；
4. 不定义配额数值、单位与三级链结构（归 `TENANT-011`）；
5. **不定义存储数据服务**（快照、克隆、复制、双活、EC、自动分层）——V5.3 修订句里提到「阵列数据服务采用相应扩展接口」，但需求表**没有任何编号承载它**，本 change 不擅自补造（见 design §6）。

**安全风险与缓解**

- 风险：文件形态被实现成原生挂载旁路，脱离 Operation 与容量上报。缓解：正文把「接入机制 × 访问形态」拆成两维，并写明文件 MAY 走 CSI；Scenario 要求两条路径共享同一受治理链路。
- 风险：以「接口返回成功」宣称配额已强制，造成超卖且不可追溯。缓解：证据要求 + `STORAGE_QUOTA_NOT_ENFORCED` 语义 + 禁止仅记账进入强制类报表。
- 风险：「仅记账」被静默计入已强制统计。缓解：单列 Scenario 约束验收报表。
- 风险：模板变更就地改写存量卷。缓解：单列 Scenario 约束存量不受影响。

**资源预算**：规格层零运行时开销。实现依赖既有 `CapabilitySnapshot`（`RT-003`）与 `STO-004` 的 Operation 链路，无新增常驻组件。

**退出判据**

1. `STO-007`/`008`/`009` 在 `openspec/specs` 与其余 change 零占用（已核：该 capability 仅 001~006）；
2. 与 `STO-001`~`006`、`TENANT-010`/`TENANT-011`、`PSCALE-004`、`OP-002` 零语义冲突；
3. `validate <change> --type change` 通过；
4. 归档后 `workload-storage-control-plane` 由 6 条变 9 条，`STO` 编号 001~009 连续。
