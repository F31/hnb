# define-model-estimation-benchmark-and-cache

- **Change ID**: `define-model-estimation-benchmark-and-cache`（规划编号 C16 的规格部分，V5.3 交付名 `deliver-model-benchmark-and-cache`）
- **Tier**: T1（三个可选增强能力的契约；不新增常驻组件、不改内核）
- **影响平面**: AI Extension Plane（Serving Pack 内部任务模块）；模型制品分发
- **受影响 specs**:
  - `model-serving`（+ADDED `SERV-009` 资源估算与实测校准、`SERV-010` 权重缓存与分发分层、`SERV-011` Benchmark 与性能知识）
- **依赖 change**:
  - `define-model-serving-contract`（C08，已归档）——`SERV-001~006` 已定服务对象、Provider 声明、变更策略、入口归属、弹性判据与可观测。本 change 补的是**服务创建之前**（估算）、**启动之前**（权重缓存）、**部署之后的选择**（Benchmark）三段，不改任何已有判据。
  - `define-checkpoint-and-cache-contract`（C14，已归档）——`AI-008` 已定**数据**缓存与分发 Runtime；本 change 的权重缓存是**另一类对象**，两者边界在正文中互斥声明。
  - `define-dataset-and-lineage-contracts`（C10，已归档）——`AI-007` 的不可变版本语义是缓存条目绑定校验和的前提。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`TENANT-011` 已定配额单位（`VRAM` MiB、`VGPU` 1–100、`GPU` 整卡），估算输出**必须**使用该单位。
- **迁移影响**: 纯规格追加。三个 ID 在主规格与其余 change 零占用；`model-serving` 既有 6 条 Requirement 正文不改。
- **回滚策略**: 纯规格变更。回滚即删除本 change；`model-serving` 回到 6 条。

## Why

C08 把服务对象与运行契约定死了，但**服务创建前后的三段**仍然空白，且这三段空白各有独立的失败形态：

**1. 估算没写"必须给假设"，于是会退化成"一个数字"。** V5.3 §6.12 给了 KV 字节数公式与四级校准，但公式里的每个输入都可能缺失：MLA/MoE 的实际显存行为取决于引擎实现，驱动的内存开销取决于固件，分页/预分配的余量取决于运行时参数。**给一个"需要 42 GB"的数字会让用户以为它是精确值**；给"下界 38 GB、上界 56 GB、假设 X/Y、未知 Z"才会让用户知道该在什么条件下质疑。更关键的是：**估算说装不下而实际能跑**时，用户会重试；**估算说能跑而实际装不下**时，用户会拿到一个 OOM 崩溃。两者不是对称代价。

**2. 权重缓存与数据缓存被当成同一件事，于是淘汰策略互相污染。** C14 的 `AI-008` 定的是数据集缓存：淘汰了可以回源，代价是延迟。**权重缓存被淘汰的代价不是延迟，是服务恢复时间**——一个 70B 模型的节点缓存被 LRU 清掉，下一次推理启动要重新拉几十 GB，"热启动 8 秒"变成"冷启动 6 分钟"。如果沿用数据缓存的"按 LRU 淘汰"，就会在最需要快速恢复的时刻（节点故障后重建）把权重清掉。反过来，如果给权重加"保护活引用"逻辑却不区分对象，数据集缓存会因长期训练作业而永不淘汰、撑满磁盘。

**3. Benchmark 很容易被做成第二个常驻控制面。** V5.3 §6.14 明写"可选任务型能力，复用现有证据目录及观测系统，**不另建常驻控制面**"。但 Benchmark 天然长得像一个服务：要提交任务、要跑负载、要收集结果、要出建议。若不明确"提交与取消走 `JOB-003`、运行态映射既有状态集"，实现时几乎必然新建一套 `BenchmarkController + BenchmarkService + BenchmarkResult`——这正是 `KERNEL-002` 与 `COMPUTE-001` 反复禁止的"为某一类工作负载另建平行体系"。

而且 `JOB-001` 的 `task` 枚举（`train`/`finetune`/`evaluate`/`batch`/`custom`）里**没有 `benchmark`**——最顺手的做法就是加一个。但枚举膨胀不可逆：每加一个类型，调度、配额、观测、报表的消费方都要多处理一条分支，而 `custom` + `runtimeConfig` 已经把参数通道留好了。

**4. 三处都涉及"用证据说话"，而证据的键最容易被省掉。** 估算的校准数据、Benchmark 的性能知识、权重缓存的命中判定，三者都必须绑定完整的版本键（模型摘要 × 设备/拓扑 × 驱动/固件 × 引擎版本 × 精度/并行 × 负载分布）。缺任一维度就"复用"，等于用 A 配置的数据给 B 配置下结论——而这类错误**不会报错**，只会让容量规划持续偏保守或偏激进。

本 change 定的是**这三段的判断依据**：估算什么时候可以下结论、性能数据什么时候可以复用、缓存什么时候算有效命中。

## What Changes

### 一、`SERV-009` 资源估算与实测校准（ADDED，`model-serving`）

- 估算 SHALL 输出**候选 + 上下界 + 假设 + 未知项 + 拒绝原因**，SHALL NOT 只输出单一数值。缺失输入 SHALL 显式列为未知项，SHALL NOT 以默认值填充后当作已知。
- 估算输出 SHALL 使用 `TENANT-011` 的单位（`VRAM` MiB、`GPU` 整卡、`VGPU` 1–100），SHALL NOT 引入第二套资源单位。
- 逐设备需求 SHALL 按引擎的分片实现（TP/PP/DP/EP）分别计算，SHALL NOT 用"总需求 ÷ 卡数"推定任何一张卡的需求（PP 首段含 embedding、末段含 lm_head 与采样，各段峰值本不相同）。
- 估算 SHALL NOT 作为部署的硬门，仅当**下界**已超出物理上限时 MAY 拒绝并给出理由；估算不可用时 SHALL 允许已认证配置按手动提交，SHALL NOT 因 Estimator 未就绪阻塞部署。
- 估算结果 SHALL 标注四级校准来源（基础理论 / Runtime 专用 / 历史证据 / 实际启动与 Benchmark）与证据时效；跨配置复用历史证据 SHALL 标注差异，SHALL NOT 将无版本键的旧数据当作有效证据。
- 估算 SHALL NOT 替代运行时信号：启动前预测 SHALL NOT 用于弹性决策（`SERV-005` 已禁止仅用利用率扩缩容，此处补齐"预测也不能单独作为依据"）。

### 二、`SERV-010` 权重缓存与分发分层（ADDED，`model-serving`）

- 模型制品源 → 集群权重缓存 → 节点本地缓存 SHALL 可按需组合，各层 SHALL 暴露容量、命中、淘汰、回源与摘要校验状态。
- 缓存条目 SHALL 绑定 `ModelArtifact`/`ModelRelease` 的**不可变摘要**；摘要不匹配 SHALL 视为未命中并回源，返回 `WEIGHT_CACHE_DIGEST_MISMATCH`，SHALL NOT 用缓存内容启动服务。
- 权重缓存 SHALL NOT 与 `AI-008` 的数据缓存合并为同一对象或同一淘汰策略：数据缓存可 LRU 淘汰（代价是回源延迟），权重缓存**SHALL 保护当前有运行实例或待启动实例引用的版本不被自动淘汰**。
- 缓存命中 SHALL 仅作**软放置目标**：SHALL NOT 为提升命中而突破故障域、资源硬约束或租户隔离（"用正确性换性能"不被允许）。
- 运行时 KV Cache SHALL NOT 被视为权重缓存的下一层；跨请求共享 KV SHALL 默认关闭，仅在引擎版本、租户隔离、网络与路由、数据清除四项验证通过后启用。
- 冷启动与热启动 SHALL 分别记录为可区分证据（热 = 命中且未回源；冷 = 完整回源且摘要校验通过），SHALL NOT 用单一"启动耗时"混淆两者。
- 预热 SHALL 属管理动作并 MAY 经 Operation 执行；逐块拉取与淘汰 SHALL NOT 进入 Operation（与 `KERNEL-002`/`P1-WRITE-004` 的四类路径一致）。

### 三、`SERV-011` Benchmark 与性能知识（ADDED，`model-serving`）

- Benchmark SHALL 是**任务型能力**：提交与取消 SHALL 走 `JOB-003` 的短 Operation，运行态 SHALL 映射到其既有五状态，SHALL NOT 新增常驻控制器、第二套状态枚举或第二条提交路径。它 SHALL 用 `JOB-001` 已声明的任务类型承载（`custom` 即预留扩展位），SHALL NOT 为它扩展 `task` 枚举或新增专用作业对象。
- Benchmark SHALL 仅在**明确授权的测试环境/目标**执行，未授权返回 `BENCHMARK_ENV_NOT_AUTHORIZED`；**生产服务 SHALL 仅做被动观测与建议**，对其发起主动压测或直接应用调优参数 SHALL 被拒绝（`BENCHMARK_PROD_WRITE_DENIED`）。
- 结果 SHALL 记录：请求分布与输入输出长度、并发、模型/芯片/驱动/引擎/配置 digest、TTFT/TPOT/P99、吞吐、功耗、成本、失败率与置信区间。**缺失置信区间或失败率的结果 SHALL NOT 被当作可复用证据。**
- 成功判据 SHALL 是"满足 SLO 的有效吞吐与成本"，SHALL NOT 以单一 GPU 利用率判定（与 `SERV-005`/`JOB-005` 一致：利用率高而有效产出不增是常见盲区）。
- 性能知识 SHALL 以完整键索引（模型摘要 × 设备/拓扑 × 驱动/固件 × 引擎版本 × 精度/并行 × 负载分布 × 参数）；任一维度缺失或不同 SHALL NOT 直接复用，SHALL 标注差异并触发重验；**SHALL NOT 跨芯片无依据外推**。
- 调优输出 SHALL 为建议/候选配置；应用到正式服务 SHALL 经人员授权并经 Operation 执行，SHALL NOT 由 Benchmark 任务自行改写运行中服务。

## Capabilities

### New Capabilities

无。三个 Requirement 均追加到既有 `model-serving`。

### Modified Capabilities

- `model-serving`：+ADDED `SERV-009`、`SERV-010`、`SERV-011`。既有 `SERV-001~006` 正文**不改**，Purpose 不覆盖。

**编号为何是 009/010/011 而不是 007/008**：规划 §3.1 已把 `SERV-007`、`SERV-008` 预留给 C08b（RuntimeProfile 与三种选择模式），本 change **不得占用**。改号后顺序恰好与生命周期一致（估算 → 缓存 → Benchmark），比强行挤进 007/008 更自然。

**权重缓存为何不落 `data-asset-governance`**（与 C14 的 `AI-008` 同处一个思考位置）：

1. 对象不同：`AI-008` 绑定 `DatasetVersion`，本条绑定 `ModelArtifact`/`ModelRelease`；
2. **淘汰语义相反**：数据缓存淘汰的代价是延迟，权重缓存淘汰的代价是服务恢复时间（RTO）；
3. 若两者共用淘汰策略，要么数据集缓存因长期训练作业永不淘汰撑满磁盘，要么权重在节点故障后重建时被清掉、热启动退化为冷启动。

## Impact

- **用户价值**：估算从"一个数字"变成"带假设的区间 + 未知项"，用户知道何时该质疑；Benchmark 不再被做成第二个控制面，且生产环境不会被"顺手压测"；权重缓存的淘汰第一次有了对象类型区分，节点重建不再退化为冷启动。
- **非目标**：
  1. 不定义 ServingProvider 能力声明（`SERV-002` 已有）；
  2. 不定义弹性与缩容判据（`SERV-005` 已有）；
  3. 不定义数据缓存与分发（`AI-008` 已有）；
  4. 不定义 checkpoint 与恢复（`CKPT-001/002`、`JOB-004` 已有）；
  5. 不定义引擎选型与认证流程（C08b `certify-multi-engine-runtime-profiles` 承接）；
  6. 不规定缓存/估算/Benchmark 的具体产品（Fluid、GPUStack、vLLM bench 等均为可替换实现）；
  7. 不改代码、镜像与 `deploy/`。
- **兼容性**：三个 ID 零占用；`model-serving` 既有 Requirement 正文不改；错误码 6 个全新、零冲突。
- **风险**：
  1. **估算可能被实现成"硬门"**——最省事的做法是"估算不通过就不让部署"，但估算有误差，这会误杀可部署配置。故要求只有下界超物理上限才可拒绝，且 Estimator 不在线时允许手动提交。
  2. **"保护活引用"可能被实现成"永不淘汰"**——引用计数若不随实例销毁回收，磁盘只增不减。故要求覆盖"运行实例与待启动实例"，不含历史实例。
  3. **"用既有任务类型承载"可能被执行成"扩一个 `benchmark` 类型"**——这是最顺手也最坏的做法：`JOB-001` 的枚举会因一次压测需求而被改动，且开先例（后续"数据剖析""评测集扫描"都会要求加类型）。故正文写死"用既有类型 + `runtimeConfig` 传参"，并在 tasks 2.4 设核对项。
  4. **性能知识的键可能被省成"模型 + 卡"**——最省事的索引是两维。缺维度会让跨驱动/跨引擎的陈旧数据被当作有效证据。故要求任一维度缺失即标注差异并触发重验。
  5. **跨芯片外推**是国产 NPU 场景下最常见的错误——"按 FLOPs 或显存带宽比例折算"看似合理，实际算子实现差异可达数倍。故明文禁止。
- **资源预算**：0 常驻增量。估算与 Benchmark 均为任务型/按需调用（V5.3 §6.12/§6.14 明写"不另建常驻控制面"）；权重缓存由 Provider 提供，本 change 只定契约。
- **可观测要求**：估算的假设/未知项/校准来源与时效；Benchmark 的置信区间、失败率与环境授权引用；权重缓存的分层命中、回源流量、淘汰原因与被保护版本清单必须可查。**"哪个版本因被引用而未被淘汰"须能直接查到**，否则保护逻辑无法验证。
- **退出判据**：
  1. `openspec validate --all` 通过，`SERV-009`/`SERV-010`/`SERV-011` 无孤儿引用；
  2. 三条 Requirement 与 `SERV-005`（弹性）、`AI-008`（数据缓存）各有一处显式边界句，互不覆盖；
  3. 估算输出单位与 `TENANT-011` 逐项一致；
  4. Benchmark 的提交/取消路径可在 `JOB-003` 找到落点，本 change 不新增状态枚举、不扩展 `JOB-001` 的 `task` 枚举。
