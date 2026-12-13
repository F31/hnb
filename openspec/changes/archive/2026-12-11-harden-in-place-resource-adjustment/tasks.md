# Tasks: harden-in-place-resource-adjustment

## 1. 规格产出

- [x] 1.1 `PSCALE-004` 原地垂直调整的实证判据与回退（ADDED，`profile-scaling`），6 个 Scenario（版本满足但门控关、实测支持并留证、接口成功但容器已重启、缩减方向不受支持、不得绕过配额与护栏、多容器混合结果）。（PSCALE-004）
- [x] 1.2 `proposal.md` + `design.md`：D1 登记纠错（MODIFIED→ADDED）、D2 系统性错误对照表（含 C23 三行）、D3 为何不写版本号、D4 证据为何不能用 `restartCount`、D5 三码语义、D6 配额缝隙、D7 多容器、D8 与 `TENANT-010` 分工、D9 待确认 4 项。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`PSCALE-004` ↔ `PSCALE-002`**：确认回退路径**就是** `PSCALE-002` 的「改 requests/limits + 滚动重启」，本条**未重定义**滚动重启、未新增第二条垂直扩容路径；`PSCALE-002` 正文未改。（PSCALE-004、PSCALE-002）
- [ ] 2.2 **`PSCALE-004` ↔ `PSCALE-003`**：确认护栏校验照常适用，本条只要求「不得因原地而跳过」，**未改写** quorum/共置/迁移中禁扩的阈值与判据。（PSCALE-004、PSCALE-003）
- [ ] 2.3 **`PSCALE-004` ↔ `TENANT-010`**：确认分工成立（design §8）——`TENANT-010` 定能力协商通用口径，本条只应用它并补「不重启证据」；本条**未重定义**快照结构、新鲜度或协商粒度。（PSCALE-004、TENANT-010）
- [ ] 2.4 **`PSCALE-004` ↔ `TENANT-011`**：确认配额校验"照常适用"引用的是 `TENANT-011` 的三级链与单位口径，本条**未新增**配额维度、未允许超配。（PSCALE-004、TENANT-011）
- [ ] 2.5 **`PSCALE-004` ↔ `KERNEL-002`**：确认「经 Operation 执行」与唯一写入口一致，本条**未开** patch 直写路径，也未给控制器例外。（PSCALE-004、KERNEL-002）
- [ ] 2.6 **`PSCALE-004` ↔ `RT-003`**：确认协商结果的来源是能力快照，本条**未定义**快照字段或观察契约；若实现拿不到快照，应按「未知」处理而非默认支持。（PSCALE-004、RT-003）
- [ ] 2.7 **`PSCALE-004` ↔ `ACCEL-006`（未产出）**：确认本条**不涉及**设备级纵向缩容、GPU 重配置与回收；这些归 C06 的 `ACCEL-006`，本条只讲 CPU/内存 requests/limits。（PSCALE-004、ACCEL-006）
- [ ] 2.8 **编号连续性与登记纠错**：确认 `PSCALE` 编号在归档后为 001~004 连续；确认规划 §3.1 该行已由 MODIFIED 改为 ADDED、§5.12 已记录系统性错误与 C23 三行待改。（PSCALE-004）

## 3. 反查与既有实现对照

- [ ] 3.1 核实代码中是否已有原地调整路径：`grep -rn "InPlace\|in-place\|resizePolicy\|InPlacePodVerticalScaling" pkg/ cmd/`，确认本轮不覆盖既有概念、也确认当前是否只有滚动重启一条路径。（PSCALE-004）
- [ ] 3.2 核实 `PSCALE-002` 的实现落点（垂直扩容改 requests 后是否必然滚动重启），确认「回退」有可执行落点而非纸面路径。（PSCALE-004、PSCALE-002）
- [ ] 3.3 核实能力快照（`RT-003`）是否已采集节点级 resize 支持与特性门控状态；若未采集，登记为实现前置而非规格缺口。（PSCALE-004、RT-003）
- [ ] 3.4 核实现有垂直扩容是否已做配额校验（是否走准入或显式校验），为 2.4 的「不得绕过」提供现状证据。（PSCALE-004、TENANT-011）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate harden-in-place-resource-adjustment --type change`。
- [x] 4.2 ID 唯一性核查：`PSCALE-004` 在 `openspec/specs` 与活跃 change 零命中（`profile-scaling` 仅 001~003）。（—）
- [x] 4.3 变更类型核查：确认 `MODIFIED` 不可用（主规格无原块，硬写会 `header not found`），改用 ADDED，并在 proposal 与 design §1 说明理由。（—）
- [x] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 `PSCALE-004` 行改为 **ADDED** + 已产出待评审、§4.1 W3 波次、§4.4 命名映射新增 C24 行、**新增 §5.12**（登记坐标系混用 + C23 三行待改）、§6 与附录登记 C24。（—）
- [x] 4.5 记录 `--all` 与 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [x] 5.1 确认 delta **不含** `## Purpose`（`profile-scaling` 为既有 capability，不得在 delta 中覆盖既有 Purpose）。（—）
- [x] 5.2 已确认：`PSCALE-004` 追加在 `PSCALE-003` 之后，`PSCALE-001`~`004` 连续无跳号，**无需重排**。（—）
- [x] 5.3 已评估并补：原 Purpose 的「垂直（requests/limits）」在语义上已覆盖本条，但为便于检索追加了「垂直扩容包含原地调整形态，须以实证判据区分"已生效"与"未生效"」一句**描述性文字**，未改任何 Requirement 行为；`validate profile-scaling --type spec` → valid。（—）
- [x] 5.4 已核对：`profile-scaling` 归档后 4 条 / 12 Scenario，其中 `001`~`003` 的 6 个 Scenario 未被触碰（与归档前一致）。（—）
