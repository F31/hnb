# tasks — define-storage-ingress-and-quota-contracts

## 1. 产出

- [x] 1.1 建 change 目录与 delta 路径 `specs/workload-storage-control-plane/spec.md`。（—）
- [x] 1.2 写 `STO-007` 通用存储后端接入与可配置映射（6 Scenario）。（STO-007）
- [x] 1.3 写 `STO-008` 后端侧配额与 QoS 联动（6 Scenario）。（STO-008）
- [x] 1.4 写 `STO-009` 工作空间存储配额动态供给（V4.0 原文保留，2 Scenario，正文与 Traceability 一字未改）。（STO-009）
- [x] 1.5 写 `proposal.md`（四条失败形态 + 登记纠错说明）与 `design.md`（D1~D9）。（—）
- [x] 1.6 `validate define-storage-ingress-and-quota-contracts --type change` → valid（2 条长度 WARNING，按 §5.4 口径不阻塞）。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 `STO-007` ↔ `STO-001`：两维建模（接入机制 × 访问形态）是否与「驱动包/驱动安装/后端/Offering/Binding」分离模型相容？「一后端两形态」应落为「一个驱动安装 + 一个后端 + 两个 Offering」，不得各建一个后端。（STO-001、STO-007）
- [ ] 2.2 `STO-007` ↔ `STO-004`：文件形态无论走 CSI 还是原生协议，其供给与变更是否都经 ExecutionPlan/Operation？正文要求「共享同一受治理写操作链路」，需确认原生协议路径**也能**被纳入，而不是「允许旁路」。（STO-004、STO-007）
- [ ] 2.3 `STO-007` ↔ `STO-006`：对象形态只做指向、不重复条款；两条的 Scenario 视角（接入登记 vs 工作负载消费）不重复。核查是否存在同一约束两处定义。（STO-006、STO-007）
- [ ] 2.4 `STO-007` ↔ `RT-003`：能力校验必须消费 `CapabilitySnapshot`，且快照标识由 ExecutionPlan 固定（不得执行期静默换快照）。正文「以目标能力快照校验」与 `RT-003` 的第二段是否完全对齐。（RT-003、STO-007）
- [ ] 2.5 `STO-007` ↔ `TENANT-010`：能力判定不得由版本号推导；本条是否隐含了「CSI 版本 ≥ x 即可用」这类推导？正文未写版本，需确认实现不会自行补一条。（TENANT-010、STO-007）
- [ ] 2.6 `STO-008` ↔ `STO-003`：配额状态的三态（已强制 / 仅记账 / 拒绝）与容量的四态（Elastic / Unknown / NotReported / 实测）**不得混用**——配额生效状态不是容量来源。核查 Scenario「卷配额与目录配额并存」是否把两者分开。（STO-003、STO-008）
- [ ] 2.7 `STO-008` ↔ `TENANT-011`：配额的单位与三级链归 `TENANT-011`，本条只管「后端是否真的生效」。确认正文未引入新的单位或新的层级。（TENANT-011、STO-008）
- [ ] 2.8 `STO-008` ↔ `PSCALE-004`：两条都用「实证判据」思路，措辞与粒度须一致（三态/三码、拒绝把 unknown 记成功）；差异在于证据对象（容器身份 vs 后端配额读回）。核对是否有一处严一处松。（PSCALE-004、STO-008）
- [ ] 2.9 `STO-009` ↔ `TENANT-011`：「受租户配额上限约束」即三级链的逐级校验，`STO-009` 不重述。确认保留条未与该链冲突。（TENANT-011、STO-009）
- [ ] 2.10 `STO-009` ↔ `STO-003`：**用量不可知时缩容无判据**（design §D7）。确认该缺口已登记、且本 change 未在正文里偷偷补判据（保留条不得改）。（STO-003、STO-009）
- [ ] 2.11 `STO-009` ↔ `OP-002`：配额变更经 Operation 执行，归属与 fencing 语义归 Operation 层。确认正文只声明「经 Operation」而未重述其机制。（OP-002、STO-009）
- [ ] 2.12 编号治理：三条全 ADDED 的依据（主规格仅 001~006）已复核，且与 §5.12 的判据一致；归档后 `STO-001`~`009` 连续。（—）

## 3. 代码反查（只读，不改）

- [ ] 3.1 核实 `pkg/core` 与 `cmd/` 是否存在存储接入形态相关类型或字段（含 `StorageBackend`、`AccessMode`、`Protocol`、`CSI`、`NFS`、`S3` 命名），确认两维建模不覆盖既有概念。（STO-007）
- [ ] 3.2 核实 `cmd/` 中是否已有配额生效状态字段（含 `Enforced`、`Observed`、`QuotaStatus`、`Accounting`），确认 `STORAGE_QUOTA_NOT_ENFORCED` 的三态不与既有字段语义冲突。（STO-008）
- [ ] 3.3 核实 `cmd/apiserver/internal/application/deliveryplan/planner.go` 是否已对存储容量/配额做计划期计算（V4.0 第 1030 行的实测记录提到此处），确认 `STO-007` 的计划期拒绝与之对齐。（STO-007、STO-004）
- [ ] 3.4 核实 `workload-storage-control-plane` 的既有实现（若在 `cmd/` 下存在）是否已有声明式 StorageClass 模板结构，确认 `STO-007` 的「模板可配置」不是要求从零新建。（STO-007）

## 4. 回写规划文档

- [ ] 4.1 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md` §3.1 三行：`STO-007`/`008` 改「ADDED（原标 MODIFIED，见 §5.12）+ 已产出待评审」、`STO-009` 改「ADDED + 已产出待评审」。（—）
- [ ] 4.2 §4.1 W3 波次表：C23 标为已产出待评审；§4.4 命名映射新增 C23 行（规格 change 名与交付名不对齐的问题见 §5.13）。（—）
- [ ] 4.3 §5.3 表格中 `STO-007/008/009` 一行更新为「已归 C23 ✅ 已产出」。（—）
- [ ] 4.4 **新增 §5.13**：① §5.12 判据首次制度性落地（三条按 ADDED 走通）；② C23 交付名 `deliver-storage-data-services` 与规格内容不对齐（零条数据服务需求）；③ `STO-009` 保留条的用量不可知缺口。（—）
- [ ] 4.5 §6 已完成清单登记 C23；附录新增 C23 段；记录 `--all` 与 `--all --strict` 读数。（—）

## 5. 归档后

- [x] 5.1 已确认：delta 只有 `## ADDED Requirements`，**无 `## Purpose`**，未覆盖既有 Purpose。（—）
- [x] 5.2 已确认：落库顺序 `STO-001`→`002`→`003`→`004`→`005`→`006`→`007`→`008`→`009`，**连续无跳号、无需重排**。（—）
- [x] 5.3 已补：Purpose 追加「存储接入按「接入机制（CSI / 原生协议客户端）× 访问形态（块 / 文件 / 对象）」两维建模，不以访问形态推定接入机制；配额与 QoS 是否强制须以后端生效证据判定，「仅记账」与「已强制」不得混同」一句**描述性**文字；原「驱动/后端/服务/映射/容量健康/受治理操作」覆盖描述保留，未改任何 Requirement 行为。`validate workload-storage-control-plane --type spec` → valid。（—）
- [x] 5.4 **已在合并后的主规格上重跑同一 diff**：`STO-009` 块与 V4.0 第 1079~1093 行**451 字符完全相同**（IDENTICAL）。保留条验证通过。（STO-009）
- [x] 5.5 已核对：`PSCALE-004` 三码（`INPLACE_UNSUPPORTED` 回退 / `unknown`+`INPLACE_NOT_PROVEN` 未证明 / `INPLACE_DECREASE_UNSUPPORTED` 预检拒绝）与 `STO-008` 三态（已强制有证据 / 仅记账无隔离 / 拒绝或标注不可执行）**结构同构、处置语义一致**。一处措辞差异已如实记录：`STO-008` 把「后端不支持强制」与「证据尚未出现」合并为「仅记账」单一状态，而 `PSCALE-004` 分列两码——因两者用户处置相同（都需人工查后端），合并可接受，故**不阻塞归档**；若后续要求在状态中携带成因，应作为新需求另立而非改本条。（STO-008、PSCALE-004）
