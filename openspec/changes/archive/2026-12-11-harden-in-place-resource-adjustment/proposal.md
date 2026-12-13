# harden-in-place-resource-adjustment

- **Change ID**: `harden-in-place-resource-adjustment`（规划编号 C24）
- **Tier**: T1（纯契约；不新增组件、不改内核，只把「原地调整」的判据与证据写死）
- **影响平面**: 部署与运维平面（`profile-scaling` 的扩容契约）
- **受影响 specs**:
  - `profile-scaling`（+ADDED `PSCALE-004` 原地垂直调整的实证判据与回退）
- **依赖 change**:
  - `define-v5-architecture-decisions`（C01，已归档）——`KERNEL-002` 唯一写入口：调整必须经 Operation，不得由控制器或扩缩容脚本直写。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`TENANT-011` 的三级配额链与单位口径；原地调整**不产生新 Pod**，最容易成为绕过配额的缝隙。
  - `define-unified-compute-contracts`（C03，已归档）——`TENANT-010` 的「能力按版本与子特性协商、不得由版本号推导」是本条判定口径的上位依据。
- **本 change 的一处登记纠错（重要）**: 规划 §3.1 把 `PSCALE-004` 登记为 **MODIFIED**，实际 `openspec/specs/profile-scaling` **只有 `PSCALE-001`~`003`，`PSCALE-004` 从未落库**（V4.0 有原文在第 572 行，V5.3 需求表第 1332 行修订了它，但本库这一条是空的）。`MODIFIED` 要求 delta 标题与主规格逐字一致，此处不存在可比对的原块，故本 change 用 **ADDED**。这不是「新立需求」，是**把 V4.0 继承条首次落库**——语义上仍属 V5.3 说的「V4.0 文档内 Requirement：修订 37 条」之一。已记入规划 §5.12，并连带修正 §3.1 的变更类型。
- **迁移影响**: 纯规格追加。`PSCALE-004` 在 `openspec/specs` 与其余 change 零命中；`profile-scaling` 既有 3 条 Requirement 正文不改，Purpose 不覆盖（归档后仅做描述性补充，见 tasks 5.3）。
- **回滚策略**: 纯规格变更。回滚即删除本 change；`profile-scaling` 回到 3 条。

## Why

**1. 「版本够就能原地调」是本条最大的坑，而且坑在承诺侧。** V4.0 原文写的是「在目标 Kubernetes 版本支持 `InPlacePodVerticalScaling` 时，提供不重启容器的调整」，把**版本号当能力判据**。同版本下特性门控可以关着、节点可以不齐、运行时可以没实现、某些资源维度（尤其内存缩减）可以根本不支持。按版本号承诺「不重启」，用户拿到的是一个**在部分节点上必错**的承诺，而错误发生在扩容路径上——直接表现为业务中断或调度失败。

V5.3 第 1332 行正是为此改写：「**不仅按 Kubernetes 版本判断；同时验证特性门控、API、节点、容器运行时与实际不重启证据**」。这五个维度缺一不可，其中最难的是最后一项——**证据**。

**2. 「接口返回成功」不等于「容器没重启」。** 这是本条真正要钉死的地方。原地调整的读回路径有多个实现分支（特性门控在、CRI 支持但 Pod 条件未满足；或调整被接受但随后因其他原因重建）。若平台只看 API 返回码就标记成功，门户会显示「已原地扩容、未重启」，而实际容器已经重建——**证据与结论脱钩**，事后无法复盘，SLO 也会被这次「未记录的重启」击穿。

**3. 原地调整是绕过配额的天然缝隙。** 常规扩容要新建 Pod，配额校验在准入路径上必然触发；原地调整只改既有 Pod 的字段，容易被实现成「不走准入、只打 patch」。而它增加的正是真实的 CPU/内存占用。`TENANT-011` 的三级配额链若不覆盖这条路径，平台就多了一条不记账的扩容量。同理 `PSCALE-003` 的护栏（quorum、故障域共置、迁移中禁扩）也必须覆盖。

**4. 「做不到就说做不到」比「尽力尝试」更安全。** 不支持时的正确行为是**明确回退**到 `PSCALE-002` 的滚动重启路径并标注原因码，而不是静默失败、也不是硬试一次然后留下半个状态。回退本身不是失败——它是有代价（重启）但结果确定的选择；把它藏起来才是失败。

## What Changes

### `PSCALE-004` 原地垂直调整的实证判据与回退（ADDED，`profile-scaling`）

- 支持性 SHALL 以**实测协商结果**为准，SHALL NOT 仅以 Kubernetes 版本号判定；判定至少覆盖五个维度：特性门控状态、API 与调整子资源可用性、节点侧支持条件、容器运行时/CRI 支持、调整后的**不重启证据**（容器 ID 或启动时间未变）。
- 不支持时 SHALL 回退到 `PSCALE-002` 的「改 requests/limits + 滚动重启」路径，标注 `INPLACE_UNSUPPORTED`；SHALL NOT 静默失败。
- 未取得不重启证据时 SHALL 记 `unknown` 并回退，SHALL NOT 记成功；接口报成功但读回发现容器已重建，SHALL 判 `INPLACE_NOT_PROVEN`。
- 缩减方向或特定维度不受支持时 SHALL 在**预检阶段**拒绝并给出 `INPLACE_DECREASE_UNSUPPORTED`，SHALL NOT 先下发再报错。
- 调整 SHALL 经 Operation 执行（`KERNEL-002`），SHALL 受 `TENANT-011` 配额与 `PSCALE-003` 护栏约束，SHALL NOT 以「未新建 Pod」为由跳过。
- 多容器工作负载 SHALL 逐容器报告；混合结果记部分成功并保留 `INPLACE_NOT_PROVEN`，SHALL NOT 整批宣称成功。

## Capabilities

| capability | 变更类型 | 需求 |
|---|---|---|
| `profile-scaling` | ADDED | `PSCALE-004` |

`profile-scaling` 的 Purpose（「按需扩容契约：水平、垂直与存储扩容，及其护栏与观测基线」）**已覆盖**本条——原地调整是垂直扩容的一种执行形态，Purpose 无需改写；但归档后宜补一句「含原地调整的实证判据」以便检索，属描述性文字（tasks 5.3）。

## Impact

**非目标（本 change 明确不定义）**

1. 不定义特性门控的具体名称、版本基线或节点条件字段（实现与目标认证决定，写死会立即过期）；
2. 不定义滚动重启路径本身（归 `PSCALE-002`）；
3. 不定义配额数值与三级链结构（归 `TENANT-011`）；
4. 不定义护栏阈值（quorum、共置上限，归 `PSCALE-003`）；
5. 不定义节点级纵向缩容与设备重配置（归 `ACCEL-006` 与 C06）。

**安全风险与缓解**

- 风险：以「原地」为名绕过配额造成超卖。缓解：正文写明配额与护栏照常校验，且明确 `TENANT-011` 为准。
- 风险：把未证实的调整宣称成功，导致 SLO 与审计失真。缓解：`INPLACE_NOT_PROVEN` + 证据要求（容器 ID/启动时间），并禁止 `unknown` 记成功。
- 风险：缩减先执行再报错，留下不可回退的资源缺口。缓解：预检阶段拒绝 + `INPLACE_DECREASE_UNSUPPORTED`。
- 风险：多容器混合结果被整批标记，掩盖部分失败。缓解：逐容器报告 + 部分成功语义。

**资源预算**：规格层零运行时开销。实现时判定依赖既有能力快照（`RT-003`），证据读回依赖既有 Pod 读回路径，无新增常驻组件。

**退出判据**

1. `PSCALE-004` 在 `openspec/specs` 与其余 change 零占用（已核：`profile-scaling` 仅 001~003）；
2. 与 `PSCALE-002`/`PSCALE-003`、`TENANT-010`/`TENANT-011`、`KERNEL-002`、`RT-003` 零语义冲突；
3. `validate <change> --type change` 通过；
4. 归档后 `profile-scaling` 由 3 条变 4 条，`PSCALE` 编号 001~004 连续。
