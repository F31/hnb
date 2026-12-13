# Tasks: define-model-estimation-benchmark-and-cache

## 1. 规格产出

- [x] 1.1 `SERV-009` 资源估算与实测校准（ADDED，`model-serving`），6 个 Scenario（必须带假设与未知项、逐卡不得均分、估算不在线不阻塞已认证配置、仅下界超限才拒绝、陈旧证据标注时效、估算不得作弹性依据）。（SERV-009）
- [x] 1.2 `SERV-010` 权重缓存与分发分层（ADDED，`model-serving`），5 个 Scenario（摘要不匹配不得启动、被引用版本不被淘汰、命中不得突破硬约束、冷热启动分别记录、缓存层不可用降级回源）。（SERV-010）
- [x] 1.3 `SERV-011` Benchmark 与性能知识（ADDED，`model-serving`），7 个 Scenario（生产拒绝压测、未授权环境拒绝、不为 Benchmark 扩展枚举、近似配置标注差异、缺置信区间不作证据、不跨芯片外推、调优结果不直接改写运行中服务）。（SERV-011）
- [x] 1.4 `proposal.md` + `design.md`：D1~D10 取舍、风险表、待确认事项。（—）

## 2. 边界核对（人工签署）

- [ ] 2.1 **`SERV-010` ↔ `AI-008`**：确认对象不同——`AI-008` 绑定 `DatasetVersion`、本条绑定 `ModelArtifact`/`ModelRelease`；**淘汰语义相反**（数据可 LRU，权重须保护活引用），且两处正文各有一句互斥声明，未互相覆盖。（SERV-010、AI-008）
- [ ] 2.2 **`SERV-010` ↔ `CKPT-001`**：确认权重缓存与 checkpoint 不是同一类制品——checkpoint 有 `writing→validating→complete` 状态机与恢复兼容性判定，权重缓存只有摘要校验与命中状态，本条**未复用** `CKPT-*` 的状态机也未改写其语义。（SERV-010、CKPT-001）
- [ ] 2.3 **`SERV-010` ↔ `SERV-003`**：确认缓存条目绑定的摘要来自 `SERV-003` 的不可变 Release 引用，本条**不重定义** Release 不可变性，只要求在缓存侧比对。（SERV-010、SERV-003）
- [ ] 2.4 **`SERV-011` ↔ `JOB-001`**：确认本条要求"不扩展 `task` 枚举、用既有类型承载"，且 `JOB-001` 正文**未修改**——`custom` 是否足以承载压测参数属评审待确认项（design §11.1）。（SERV-011、JOB-001）
- [ ] 2.5 **`SERV-011` ↔ `JOB-003`**：确认 Benchmark 的提交/取消走短 Operation、运行态映射到既有五状态，**未新增**运行态枚举，也未另起提交路径。（SERV-011、JOB-003）
- [ ] 2.6 **`SERV-011` ↔ `SERV-005`/`SERV-006`**：确认"不以利用率判成功"与 `SERV-005` 的弹性判据一致；"生产仅被动观测"与 `SERV-006` 的观测项不重复定义。（SERV-011、SERV-005、SERV-006）
- [ ] 2.7 **`SERV-009` ↔ `TENANT-011`**：确认估算输出的单位与 `TENANT-011` 逐项一致（`VRAM` MiB、`GPU` 整卡、`VGPU` 1–100），本条**未引入**第二套单位或隐式换算。（SERV-009、TENANT-011）
- [ ] 2.8 **`SERV-009` ↔ `SERV-002`**：确认估算输入取自 Provider 声明（支持哪些模型/引擎/并行），本条**不重定义**能力声明；Provider 声明"不支持"时估算应直接拒绝而非算出数字。（SERV-009、SERV-002）
- [ ] 2.9 **`SERV-009` ↔ `SERV-005`**：确认"启动前预测不得单独作为弹性依据"与 `SERV-005`"禁止仅用利用率扩缩容"互补且不冲突——两者都在堵"单一信号决策"。（SERV-009、SERV-005）
- [ ] 2.10 **`SERV-009` ↔ `COMPUTE-001`**：确认估算产出的需求数值不属于"容量四口径"中的任何一口径——它是**预测**，不是物理/可分配/已分配/实际使用；不得写入容量视图。（SERV-009、COMPUTE-001）

## 3. 反查与既有实现对照

- [ ] 3.1 核实 `pkg/core` 与 `cmd/` 是否存在估算/Benchmark/权重缓存相关类型或字段（含 `Estimate`、`Benchmark`、`WeightCache`、`ModelCache` 命名），确认三条新增需求不覆盖既有概念。（SERV-010、SERV-011、SERV-009）
- [ ] 3.2 核实 `cmd/app-market/internal/seed/catalog.go` 是否已有估算/缓存类条目（Fluid、JuiceFS、GPUStack 等），确认契约与既有 catalog 不冲突。（SERV-010、SERV-009）
- [ ] 3.3 核实 `cmd/apiserver` 是否已有 `Quota.VRAM`/`Quota.GPU` 的读取路径，确认 `SERV-009` 的单位要求与 `pkg/core/target.go` 的 `Quota` 字段可对应。（SERV-009、TENANT-011）
- [ ] 3.4 核实既有 ModelService 相关代码是否已有 `task` 类型判断分支，确认 `SERV-011`"用既有类型承载"有可实施落点而非纯要求。（SERV-011、JOB-001）

## 4. 校验与回写

- [x] 4.1 运行 `npx -y @fission-ai/openspec@2.3.0 validate define-model-estimation-benchmark-and-cache --type change`。
- [x] 4.2 全库 ID 唯一性核查：`SERV-010`、`SERV-011`、`SERV-009` 主规格与其余 change 零命中。
- [x] 4.3 新错误码零冲突核查：`WEIGHT_CACHE_DIGEST_MISMATCH`、`BENCHMARK_ENV_NOT_AUTHORIZED`、`BENCHMARK_PROD_WRITE_DENIED`；不兼容与无权类错误**未与既有码近义重复**。（—）
- [x] 4.4 回写 `docs/HNB_Cloud_V5.3_OpenSpec_实施规划.md`：§3.1 补 `SERV-010`/`SERV-011` 两行（`SERV-009` 已有，改为已产出）、**新增 §5.7**（V5.3 §6.13/§6.14 有正文无需求编号）、§4.1 波次、§4.4 命名映射新增 C16 行、§6、附录登记 C16。（—）
- [x] 4.5 记录 `--all --strict` 读数；若仅有「正文 >500 字符」WARNING，按 §5.4 口径不阻塞归档。（—）

## 5. 归档前置与归档后

- [x] 5.1 确认 `model-serving` delta **不含** `## Purpose`（既有 capability，不得覆盖 C08 立的 Purpose）。（—）
- [x] 5.2 归档后确认 `SERV-009/010/011` 追加在 `SERV-006` 之后，检查是否已按 ID 升序（`ADDED` 追加到末尾，若顺序已正确则无需重排）。（—）
- [x] 5.3 归档后补 `model-serving` 的 Purpose 一句描述性修正：现 Purpose 只列"服务对象/Provider 声明/变更策略/入口归属/弹性/观测"，未含估算、Benchmark 与权重缓存。追加为**描述性文字**，不改变任何 Requirement 行为；改后运行 `validate model-serving --type spec` 确认无破坏。（—）
