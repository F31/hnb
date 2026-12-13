# Tasks: define-unified-compute-contracts

## 1. 规格产出

- [x] 1.1 `TENANT-009` 默认拒绝的系统例外与可审计放行（ADDED，`identity-tenancy`），6 个 Scenario（探针不被误伤、无归属放行不得登记、例外不得跨租户、隐性放行须被检出、变更经 Operation 留痕、例外对运维可见）。（TENANT-009）
- [x] 1.2 `TENANT-010` 目标能力按版本与子特性协商（ADDED，`identity-tenancy`），6 个 Scenario（版本够但门控关、未上报按不可用、降级须报告、节点能力不一致、升级后重新协商、同版本不同结果）。（TENANT-010）
- [x] 1.3 `proposal.md` + `design.md`：D1~D7 取舍、C03 范围收缩结论、13 行引用映射表、待确认 4 项。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`TENANT-009` ↔ `TENANT-006`**：确认默认拒绝基线与系统例外是**两层**而非替代——`TENANT-006` 管租户间访问、`TENANT-009` 管平台自身必需流量，且正文写死「例外 SHALL NOT 覆盖租户间隔离」。（TENANT-009、TENANT-006）
- [ ] 2.2 **`TENANT-009` ↔ `KERNEL-018`**：确认例外不构成第二套授权机制——它只放行系统流量，不授予任何租户动作权限；`KERNEL-018` 的双层授权未修改。（TENANT-009、KERNEL-018）
- [ ] 2.3 **`TENANT-009` ↔ `PROV-011`/`PACK-009`**：确认「经认证的 Provider 回调」属宿主信任域与所有权范畴，本条的例外清单**不重定义**信任域分级；清单外放行须被检出并与 Conformance 联动。（TENANT-009、PROV-011、PACK-009）
- [ ] 2.4 **`TENANT-010` ↔ `RT-003`/`RT-005`**：确认能力来源是**实测快照**，本条**未重定义**快照结构、新鲜度窗口或观察者序列，只要求「不得以版本号替代快照」。（TENANT-010、RT-003、RT-005）
- [ ] 2.5 **`TENANT-010` ↔ `TENANT-008`**：确认降级路径的目标是 `TENANT-008` 的 SecretReference 解析链路，本条未改写凭据格式与加密要求。（TENANT-010、TENANT-008）
- [ ] 2.6 **`TENANT-010` ↔ `PACK-002`**：确认降级路径由谁声明尚未定（design §8.2），若定为 Provider Manifest 声明则需与 `PACK-002` 的 Release 最小清单字段对齐。（TENANT-010、PACK-002）
- [ ] 2.7 **`COMPUTE-002`/`003` 不设 ↔ `RT-001`**：确认 `RT-001` 正文已完整承载 `HNB53-R01`（三类范围限定、新增须架构决议）与 `HNB53-R02`（裸金属经既有供给层、不建平行事实源与第二套节点账本），**无遗漏内容**再单设编号的必要。（RT-001）
- [ ] 2.8 **C03 范围收缩 ↔ `TENANT-011`/`COMPUTE-004`/`COMPUTE-005`**：确认「增强资源规格与配额视图」的残余内容已被这四处覆盖，收缩后**无未落位要求**。（TENANT-011、COMPUTE-004、COMPUTE-005）

## 3. 退役编号引用清理（归档后执行，纯元数据）

> `TENANT-001~004` 在 `openspec/specs` 零定义（属退役编号，被 `TENANT-005~008` 取代）。以下 13 行 / 14 个键需改引到真实存在的条款。**不改任何正文，只改 Traceability 行。**

- [x] 3.1 `identity-tenancy` 内 4 行（退役号自指，补真实上游）：`TENANT-005` `TENANT-001`→`COMPUTE-001, KERNEL-018`；`TENANT-006` `TENANT-002`→`KERNEL-018, TENANT-009`；`TENANT-007` `TENANT-003`→`KERNEL-018, PAG-002`；`TENANT-008` `TENANT-004`→`KERNEL-002, PAG-005`。（—）
- [x] 3.2 `alert-notification` 4 行：`ALERT-001` `TENANT-001`→`TENANT-005`；`ALERT-002` `TENANT-003`→`TENANT-007`；`ALERT-004` `TENANT-002, TENANT-003`→`TENANT-006, TENANT-007`；`ALERT-005` `TENANT-003`→`TENANT-007`。（—）
- [x] 3.3 `platform-kernel` 4 行：`PAG-002` `TENANT-003`→`TENANT-007`；`PAG-004` `TENANT-002`→`TENANT-006`；`PAG-005` `TENANT-002`→`TENANT-006`；`KERNEL-019` `TENANT-002`→`TENANT-006`。（—）
- [x] 3.4 `portal-experience` 1 行：`UX-004` `TENANT-002`→`TENANT-006`。（—）
- [x] 3.5 验证：`grep -rn "TENANT-00[1-4]" openspec/specs/` **零命中**（实测）；9 个新引 ID 均已确认在 `openspec/specs` 有定义（各 1 处）。（—）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-unified-compute-contracts --type change`。
- [x] 4.2 ID 唯一性核查：`TENANT-009`、`TENANT-010` 在 `openspec/specs` 与活跃 change 零命中（`identity-tenancy` 现有 005~008、011）。
- [x] 4.3 编号来源双向核查：查 spec/change 占用 + 查规划 §5.3 的「并入 C03 或另立」登记，确认本轮采用「并入 C03」。（—）
- [x] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 `COMPUTE-003` 行标注「已由 `RT-001` 承载，不再单设」、`TENANT-009/010` 行改为 C03 已产出；§4.1 W3 波次、§4.4 命名映射新增 C03 行、§5.3 更新三处归属结论、§5.10 新增范围收缩与引用清理、§6 与附录登记 C03。（—）
- [x] 4.5 记录 `--all` 与 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [x] 5.1 确认 `identity-tenancy` delta **不含** `## Purpose`（既有 capability，不得在 delta 中覆盖既有 Purpose）。（—）
- [x] 5.2 归档后确认 `TENANT-009`/`010` 追加在 `TENANT-011` 之后（实际落库顺序 005~008 → `P1-ING-001~006` → 011 → 009 → 010）。已按 ID 升序移回：现为 `P1-ING` 块之后 009 → 010 → 011。移动为纯位置调整，以**排序后字符串多重集**断言文本守恒。（—）
- [x] 5.3 已补：Purpose 追加「默认拒绝基线下的系统例外与可审计放行」「目标能力按版本与子特性协商（而非按版本号推导）」两句描述性文字，未改任何 Requirement 正文；`validate identity-tenancy --type spec` → valid（仅 3 条长度 WARNING）。（—）
- [x] 5.4 已执行 §3 的 13 行清理（4 个 capability / 14 个键），并跑通 §3.5 验证。（—）
