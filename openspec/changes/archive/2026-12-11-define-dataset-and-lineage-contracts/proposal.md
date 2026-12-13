# define-dataset-and-lineage-contracts

- **Change ID**: `define-dataset-and-lineage-contracts`（规划编号 C10；V5.3 交付原名 `deliver-dataset-and-lineage-contracts`）
- **Tier**: T1（数据资产对象与血缘契约；不新增常驻组件）
- **影响平面**: AI Extension Plane 的数据资产部分
- **受影响 specs**: `data-asset-governance`（**新建 capability**，ADDED `AI-007`、`AI-011`）
- **依赖 change**:
  - `define-ai-workload-contract`（C09，已归档）——`JOB-001` 规定 `datasetRefs` 默认可选。本 change 不重复该语义，只规定**引用时必须固定版本**。
  - `define-model-serving-contract`（C08，已归档）——`AI-010` 定义了 `ModelArtifact`/`ModelRelease`。本 change 的 `AI-011` 以它们为血缘终点，不重新定义对象。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`COMPUTE-001` 统一租户与归属；Dataset 的租户/项目归属沿用。
- **迁移影响**: 纯规格新增。`AI-007`/`AI-011` 编号全库零占用。
- **回滚策略**: 纯规格变更。回滚即删除本 change 与新建的 `data-asset-governance` capability。

## Why

V5.3 §5.1 的反向核对：**「数据集资产」一栏是「空白」，`dataset` 在代码中 0 命中，`AI-002` 只有 `ModelArtifact`**。这不是"缺一个上传入口"，是缺**三个判定**：

**1. "这份数据是哪一版"无法回答。** 没有不可变版本与校验和，作业引用的 `datasetRefs` 只能是一个名字。名字不变而内容变了，昨天跑出的指标今天就复现不了——而训练结果的可复现性完全建立在这个前提上。规格里连"版本不可变"这句话都没有。

**2. 删除数据集会静默打断在跑的训练。** V5.3 §6.4 第 5 条要求"删除前检查运行中作业、模型血缘与保留策略"，但这只是方案正文的一句话，没有对应的 Requirement、没有拒绝码、没有"不得级联删除"。实现时最容易写成"删掉元数据，作业下次读取时自己失败"。

**3. 血缘完全空白，模型出了问题是查不出源头的。** V5.3 只在 §9.4 用一句 `AI-011` 带过。没有血缘，"这个模型是用哪版数据、哪个镜像、哪次作业训出来的"只能靠人记；出问题时无法界定影响范围（同一版数据训出的其他模型是否也要下架）。

三处都是"规格层面没人回答"，而不是"实现没做"。本 change 只补规格。

## What Changes

### 一、`AI-007` Dataset 与不可变版本（ADDED）

对象拆分：`Dataset`（逻辑数据集）/ `DatasetVersion`（不可变版本）。版本携带：来源 URI、格式、大小、对象数、**校验和**、存储后端与区域/故障域、加密与凭证引用、访问控制、数据分级、保留策略、质量与合规标签；可选 Schema 与样本统计。

四条硬约束：

1. **版本不可变**——内容变化产生新版本，不得原地改已发布版本的校验和或来源；
2. **引用必须固定版本与校验和**——不得以数据集名称或"最新版本"作为运行依据（`DATASET_VERSION_REQUIRED`）；
3. **Dataset ≠ PVC**——可引用块/文件/对象存储，平台不必是数据唯一副本持有者；外部受管数据集只登记元数据，须标注实际控制方；
4. **删除前检查引用**——运行中作业、模型血缘、保留策略任一存在即拒绝（`DATASET_VERSION_IN_USE`），**不得级联删除引用方**。

凭证走 `SecretReference` 或工作负载身份，**不进入** AIJob 明文、Dataset 元数据与血缘事件。

### 二、`AI-011` 血缘记录与开放交换（ADDED）

内部 `LineageRecord` 为**事实源**，覆盖 `DatasetVersion` → `AIJob` → 镜像/代码 → `Runtime` → `ModelArtifact` → `ModelRelease` 的产生与消费关系。

三条硬约束：

1. **开放交换是可选出口，不是事实源**——OpenLineage 等协议失败 **不得**影响内部记录；失败须记为可重试的投递失败；
2. **正查与反查都要有**——"谁产出了它"和"它被谁消费"同等重要，后者是界定影响范围的唯一手段；
3. **血缘不随对象删除而消失**——上游删除后保留标识与删除标记，**不得**因清理而丢失可追溯性。

## Capabilities

### New Capabilities

- `data-asset-governance`：新建。Purpose 明确"只管数据资产与血缘，不管卷生命周期、不管缓存 Runtime、不管模型发布"。

### Modified Capabilities

无。`ai-extension` 的 `AI-001`~`AI-005`、`AI-010` 均不改。

> **对规划 §3.1 的偏差（已记入 §5）**：规划把 `AI-007`/`AI-011` 归入 `ai-extension`。本 change 改为新建 `data-asset-governance`，理由见 design D1。

## Impact

- **用户价值**：训练结果可复现（版本+校验和固定）；删数据不会打挂在跑的训练；模型出问题能反查源头与影响范围。
- **非目标**：
  1. 不定义缓存与分发（`AI-008`，属 C14）——但本 capability 预留为其归属；
  2. 不定义 checkpoint 语义（属 C14）；
  3. 不定义卷生命周期与 StorageClass（`STO-001~006` 已有）；
  4. 不定义数据上传/传输实现（是 Provider 与实现选型）；
  5. 不定义训练产出登记（`AI-009`，属 C11）；
  6. 不定义模型发布（`AI-010` 已有）；
  7. 不引入具体缓存或血缘产品（Fluid/Alluxio/JuiceFS/OpenLineage 均为可替换实现）；
  8. 不改代码、镜像与 `deploy/`。
- **兼容性**：纯新增。`JOB-001` 的"Dataset 默认可选"不受影响——本 change 规定的是**引用时**必须固定版本，不是**必须引用**。
- **风险**：强制固定版本会提高提交门槛（用户不能再写 `dataset: my-data`）。这是必要的：可漂移引用会让"复现实验"变成不可能。缓解方式是模板预设版本，而不是放宽引用。
- **资源预算**：0 常驻增量。血缘记录写放大需关注——每次作业产出/消费都产生记录，属事务量而非高频遥测，与 `READ-001` 的"高频不入投影"不冲突。
- **可观测要求**：版本校验和、被引用关系、删除拒绝原因与引用方清单、血缘正查/反查、交换投递失败与重试状态必须可查。
- **退出判据**：
  1. `openspec validate --all` 通过，`AI-007`/`AI-011` 无孤儿引用；
  2. `AI-007` 与 `JOB-001` 不冲突——前者管"引用时的版本固定"，后者管"是否必须引用"；
  3. `AI-011` 的对象集合与 `AI-010` 的四对象一致，不新增模型对象；
  4. C14 可直接在 `data-asset-governance` 上补 `AI-008`，无需建第二个数据 capability。
