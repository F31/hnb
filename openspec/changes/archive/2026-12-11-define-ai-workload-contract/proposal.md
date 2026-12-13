# define-ai-workload-contract

- **Change ID**: `define-ai-workload-contract`（规划编号 C09）
- **Tier**: T1（训练类作业的对象与 Provider 契约；不新增常驻组件）
- **影响平面**: AI Extension Plane（训练作业）
- **受影响 specs**: `ai-workload`（**新建 capability**，ADDED `JOB-001`、`JOB-002`、`JOB-003`、`JOB-005`）
- **依赖 change**:
  - `define-durable-intent-handoff`（C04a，已归档）——`OP-010` 三维状态、`OP-011` 请求级幂等、`OP-012` 防复活。`JOB-003` 直接复用，不另立状态模型。
  - `harden-capability-pack-runtime`（C02，已归档）——`PACK-007` 的"声明不完整不得参与形态相关决策"原则，本 change 在 TrainingProvider 上按同一逻辑收紧为"声明不完整不得接受依赖该维度的作业"。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`COMPUTE-001` 要求 AIJob 复用统一租户/配额/审计。
  - `define-model-serving-contract`（C08，同批）——`AI-010` 规定训练产出登记 `ModelArtifact` 不自动发布。本 change 的 `JOB-005` 只做观测，不定义登记路径（属 C11）。
- **迁移影响**: 纯规格新增，无代码迁移。`ai-workload` 为全新 capability，`JOB-*` 编号在主规格零占用。
- **回滚策略**: 纯规格变更。回滚即删除本 change 与新建的 `ai-workload` capability。

## Why

V5.3 §5.1 的反向核对给出一个刺眼的读数：**作业模型一栏是「空白」，`JobSet`/`PyTorchJob`/`Kubeflow`/`Ray`/`MPI` 在代码中全 0 命中**。这不是"少一个 CRD"的问题——三处结构缺口会直接卡住训练闭环：

**1. 没有平台作业对象，训练就只能是"用户自己写 YAML 提交原生 CR"。** 一旦如此，租户、配额、审批、审计、成本归属全部绕过平台主流转路径，`COMPUTE-001` 的"通智统一归属"直接失效。而且用户会被绑死在某个框架的 API 上——换框架等于重写全部作业定义。

**2. 现状把"提交"和"运行"混在一起。** 若提交直接是同步调用原生 API，Provider 一旦不可用，用户得到的是一次失败；重试就可能创建出两个作业。`OP-010` 已经给出三维状态（意图/交接/运行）的解法，但作业域没有引用它——所以这条通用能力在训练场景等于没落地。

**3. 可观测口径缺一个关键量：有效训练产出。** 加速器利用率 95% 的作业可能一步都没推进（数据 IO 抖动、通信等待、频繁重启）。只报利用率，运维会把"看起来很忙"当成"训练正常"，而实际的 goodput 可能已经掉了一半。

本 change 的定位：定死**平台作业对象长什么样、Provider 要声明什么、提交与运行态如何分离、作业该报什么**。不定义失败分类与 checkpoint 恢复细则——那部分（`JOB-004`）依赖 Dataset 与 checkpoint 存储语义，归 C11/C14。

## What Changes

### 一、`JOB-001` AIJob 作业对象与任务类型（ADDED）

- `task` 取值：`train` / `finetune` / `evaluate` / `batch` / `custom`；
- **不与 Kubernetes `batch/v1 Job` 混淆**，也不要求平台对象暴露单一框架的 CR 结构；框架专有字段经版本化 `runtimeConfig` 或 Runtime 模板传递；
- **Dataset 引用默认可选**，由租户策略或行业模板决定是否强制；未设 `datasetRequired=true` 时 `datasetRefs: []` 必须被接受；
- 资源默认**整卡独占**，加速器数量须标作用域（每副本/总计），**不强制**填算力百分比。

### 二、`JOB-002` TrainingProvider 能力声明与适配边界（ADDED）

Provider 须声明十二项（task/API 版本、Runtime 与框架版本、单多机与角色模板、弹性与暂停、状态映射与终态判定、失败分类与恢复、重试与退避、checkpoint 归属、日志/指标/Profiler 来源、目标 CRD 版本与 GC、不支持原因码）。

**Trainer V2（TrainJob）为优先参考适配**，JobSet/MPI/KubeRay 经 Provider 接入。AIJob 是统一入口，**不要求抹平原生 API 的高级能力**：超声明范围即明确拒绝 + 原因码，**不得静默降级**。

与 `PACK-007` 的差别：`PACK-007` 说"声明不完整不拒绝安装，但不得参与形态决策"；本条说"声明缺某维度，就不得接受依赖该维度的作业"。**装得上 ≠ 能接活。**

### 三、`JOB-003` 提交与运行态分离（ADDED）

- 提交/取消/删除走**短 Operation**，按 `OP-010` 报告交接与运行；
- Operation 成功**仅**表示意图已持久接受，**不**表示容量已预留、已接管或 Ready；
- `Queued`/`Running`/`Recovering`/`Succeeded`/`Failed` 与自动重试归**控制器 + Read Model**，不由中心状态机推进；
- 断连或落后时报 `unknown`/`stale`（对齐 `READ-001`），**不得继续显示 `Running`**；
- 同步强交接仅用于显式关键动作，默认异步。

### 四、`JOB-005` 作业可观测与 goodput（ADDED）

排队/启动/单步/吞吐/loss/通信与 IO/checkpoint/恢复次数/**goodput**。goodput 以有效训练产出相对墙钟时间计算，**不得**用硬件利用率替代。高频指标入时序，Read Model 只存摘要。

## Capabilities

### New Capabilities

- `ai-workload`：新建。Purpose 明确"只管作业对象、Provider 契约、提交/运行分离与观测"，不含 Dataset、模型登记与调度。

### Modified Capabilities

无。

## Impact

- **用户价值**：换框架不必重写作业定义；Provider 宕机不再变成"提交失败 + 可能重复创建"；"训练正常吗"有了 goodput 这个可判定的答案。
- **非目标**：
  1. 不定义 `JOB-004`（失败分类与 checkpoint 恢复）——依赖 Dataset 与 checkpoint 存储，归 C11/C14；
  2. 不定义 Dataset 对象与血缘（`AI-007`/`AI-011`，属 C10）；
  3. 不定义训练产出登记路径（`AI-009`，属 C11）；
  4. 不定义调度与队列实现（`SCHED-*`，属 C06/C07）；
  5. 不定义 Serving（`SERV-*`，属 C08）；
  6. 不锁定任何框架实现（Trainer V2 只是"优先参考适配"，不是规格要求）；
  7. 不改代码、镜像与 `deploy/`。
- **兼容性**：纯新增。`ai-workload` 与 `ai-extension` 分立——前者是作业与运行，后者是模型与网关。二者通过 `AI-009`/`AI-010` 的产物登记衔接，不在本 change 打通。
- **风险**：`JOB-001` 允许 `datasetRefs: []` 会被误解为"数据不重要"。实际语义是"**不默认强制，但可策略强制**"——行业模板可设 `datasetRequired=true`。若把所有场景都设成强制，纯算法验证与小样本调试会被挡住（V5.3 已把这个坑记为"删除全局数据集强制"）。
- **资源预算**：0 常驻增量。`JOB-005` 的 goodput 计算依赖 step 级指标，采集频率需按作业规模分级，否则大规模作业的指标量会压垮时序库——该分级属实现选型，本 change 只要求"可算"。
- **可观测要求**：作业三维状态、handoff 时长与阻塞原因、Provider 声明与实际适配差异、goodput 与其瓶颈候选必须可查。
- **退出判据**：
  1. `openspec validate --all` 通过，`JOB-001/002/003/005` 无孤儿引用；
  2. `JOB-003` 与 `OP-010` 无状态模型重复——前者只做映射，不新增状态；
  3. `JOB-004` 的缺席不造成悬空：任何引用"失败分类/checkpoint 恢复"之处均标注归属 C11/C14；
  4. C11 可在本 change 之上直接补 `JOB-004` 与 `AI-009`，无需改动 `JOB-001~003` 正文。
