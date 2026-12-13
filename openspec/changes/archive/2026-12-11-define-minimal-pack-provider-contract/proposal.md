# define-minimal-pack-provider-contract

- **Change ID**: `define-minimal-pack-provider-contract`（规划编号 C02a）
- **Tier**: T1（最小公共契约：能力包三对象、Provider 所有权、Read Model 工程约束；不引入任何具体 Provider 实现）
- **影响平面**: 平台内核平面（能力契约与执行状态）、运行治理平面（扩展运行时）、观测平面（投影契约）
- **受影响 specs**: `provider-conformance`（ADDED `PROV-011`）、`extension-runtime`（**新建**，ADDED `PACK-001`/`002`/`004`/`005`/`006`）、`read-model-contracts`（**新建**，ADDED `READ-001`）
- **依赖 change**: `define-v5-architecture-decisions`（C01）。C01 把 `KERNEL-002` 从"Operation 唯一写入口"放宽为"受治理管理执行链"，并新增 `KERNEL-023` 内核负清单。本 change 的三项契约**都是 C01 放宽后的封口条件**：没有 `PROV-011` 的所有权注册，C01 的放宽就退化为"控制器随便写"；没有 `PACK-001~006`，`KERNEL-023` 的负清单无法落地为可安装单元；没有 `READ-001`，被排除出 Operation 的运行态没有任何合法的投影约束。
- **迁移影响**: 无代码与数据迁移。本 change 只定义契约，不要求任何现有 Provider 立即改造；既有 Provider 在未注册所有权前仍按旁路处理（与 C01 一致），不产生行为回退。
- **回滚策略**: 纯规格变更。回滚即还原三份 spec delta 与两份新 capability 目录，不写入任何 RuntimeTarget，无数据面影响。

## Why

C01 已经把执行边界改对，但它**只解除了禁止，没有建立替代秩序**。放宽之后有三个空洞，任何一个不补，C01 的放宽都会被滥用：

1. **谁有资格写？** C01 说"所有权必须注册"，但注册在哪个字段、包含什么、冲突怎么处理、旧 Owner 怎么退出——全部未定义。`PROV-001` 只规定了 Manifest 的字段清单（名称、版本、权限、健康检查等），没有所有权语义。缺这一条，`KERNEL-002` 里"未注册即旁路"无法被判定，因为"注册"没有判定标准。

2. **扩展以什么形态存在？** `KERNEL-023` 的负清单说了"什么不许进内核"，但没说"不许进内核的东西怎么装、怎么升级、怎么停、坏了会怎样"。当前仓库的扩展单元是 `deploy/component-units.yaml` 的单一扁平结构（`kind` + `tier` + `helm`），无法表达"逻辑身份 / 不可变版本 / 目标安装实例"的分离，也无法表达"Disable 不等于 Uninstall"。V5.3 §3.4–§3.6 要求的三对象与生命周期，仓库里没有任何承载。

3. **运行态的事实源在哪里？** C01 明确"作业运行、自动重试、调度绑定不产生 Operation"。这些状态必须有地方投影。但仓库现有 spec 里**没有任何 Read Model 工程约束**——`READ` 前缀 0 引用、0 定义，也没有 read-model/projection 领域。结果是：C01 把运行态排除出 Operation 之后，它变成"无主状态"，Portal 会各页面自行拼装，断连时继续显示"健康"。

这三项是 V5.3 §11.2 的 R1 最小公共契约，也是后续 20 余个 change 的共同前置：C02（运行形态）、C05（Composer）、C08（模型服务）、C09（AIJob）、C06（设备治理）都要声明所有权与投影契约，全部依赖本 change 的三份契约。

## What Changes

### 一、`PROV-011` 所有权注册与交接（`provider-conformance`，ADDED）

把 V5.3 §4.2 的四种模式（Observe/Govern/Adopt/Manage）与 §4.3 的交接协议，落成一条可验收要求：

- 每个声明式对象与共享字段 SHALL 有且仅有一个 Owner；
- Provider SHALL 在 Manifest 中注册：拥有的对象类型与字段范围、权限、冲突策略、投影契约、fencing 能力等级；
- 同一受管字段双写 SHALL 返回 `OWNER_CONFLICT`，SHALL NOT 抢夺；
- 未注册所有权的写入 SHALL 按旁路处理并记录证据；
- 接管（Adopt）SHALL 在目标侧具备强制 fencing 或可靠撤权能力，否则 SHALL 拒绝（`OWNER_FENCING_UNSUPPORTED`）。

**命名决策**：V5.3 原文用 `PROV-OWN-001`，本 change 改为 **`PROV-011`**。理由见 §5.2：既有 `PROV-001`~`010` 同属 Provider 契约域，`PROV-OWN-001` 与 `PROV-001` 视觉上极易被读作笔误；且它本质是 `PROV-001` Manifest 的字段扩展，属同一语义家族。

### 二、`extension-runtime` 新建 capability（`PACK-001`/`002`/`004`/`005`/`006`）

把 V5.3 §3.4–§3.6 的三对象分离、Release 清单、预检、Disable 三阶段、故障隔离落成五条要求。**不含 `PACK-003`（混合运行形态）与 `PACK-007~009`（预算/休眠/对账）**——那些属 C02，见 §3 的编号分配说明。

### 三、`read-model-contracts` 新建 capability（`READ-001`）

把 V5.3 §4.5 的七条工程约束收敛为一条可验收要求：幂等、至少一次投递与重放、背压、`lastObservedGeneration`/`observedAt`/`source`/`lag` 标识、stale/unknown 显式返回、高频遥测不入投影、Portal 不穿透查询。

## Capabilities

### New Capabilities

- **`extension-runtime`**：能力包的三对象模型（CapabilityPack / PackRelease / PackInstallation）、Release 最小清单、安装升级预检、Disable 三阶段语义、故障隔离边界。这是 `KERNEL-023` 负清单的落地载体——内核不许装的东西，都必须以 Pack 形态存在并受本契约约束。
- **`read-model-contracts`**：投影的工程约束。不与任何具体领域耦合，只规定"任何投影都必须满足什么"。

### Modified Capabilities

- **`provider-conformance`**：新增 `PROV-011`。`PROV-001`~`010` 的文本**不改**——`PROV-001` 仍是 Manifest 字段清单，`PROV-011` 是其上的所有权语义层。二者是叠加关系，不是替代关系。

## Impact

- **用户价值**：三项契约使"装了扩展不炸内核""状态断连时诚实显示 stale""控制器写入可追溯归属"从承诺变成可验收项。对智算场景尤其关键——GPU 设备分配、训练作业运行态、推理服务弹性，全部依赖这三项。
- **非目标**：
  1. 不实现任何具体 Provider（Kueue/HAMi/KServe/Volcano 均不在此）；
  2. 不定义 Composer 求解（`PACK-010~012`，C05）；
  3. 不定义混合运行形态与资源预算（`PACK-003`/`007~009`，C02）；
  4. 不定义交接的完整状态机与 fencing 分级细则（`OP-010~013`，C04a）——本 change 只要求 Provider 注册其 fencing 能力等级，不定义三档的具体判定算法；
  5. 不改造 `deploy/component-units.yaml`（属实现任务，本 change 只定契约）。
- **兼容性**：纯新增，无 MODIFIED 主规格条目。既有 `PROV-001~010` 不变；既有 `component-units.yaml` 结构不被否定，只是被"未来须映射为 PackInstallation"的契约覆盖。
- **安全风险**：`PROV-011` 是 C01 放宽的**唯一封口条件**，若写得过松（例如允许 Provider 自证所有权），会退化为"谁都能写"。本 change 以三条硬约束封口：所有权必须在 Manifest 静态声明（不接受运行时自注册）、同一字段唯一 Owner、Adopt 必须有目标侧强制能力。另有一条：`PACK-002` 要求 Release 必须带签名与 SBOM，且 `PACK-006` 要求扩展故障不得影响审计——这两条把"扩展被攻破"的最坏影响限制在自身范围。
- **资源预算**：0 常驻增量。本 change 不新增进程、中间件或数据库表；`READ-001` 只约束投影行为，不要求新建存储。
- **可观测要求**：`READ-001` 要求投影必须暴露 `lag` 与 `stale`，这是本 change 唯一新增的可观测契约。具体指标名与阈值由各领域 change 定义。
- **退出判据**：
  1. `openspec validate --all --strict` 通过，`PROV-011`、`PACK-001/002/004/005/006`、`READ-001` 无孤儿引用；
  2. `PROV-011` 的所有权注册字段与 `PROV-001` Manifest 不重复定义（评审需逐字段比对）；
  3. `PACK-005` 的 Disable 三阶段与既有 `PROV-009`（Uninstall 拒绝与依赖检查）不冲突，且明确"Disable ≠ Uninstall"；
  4. `READ-001` 的 stale/unknown 语义与 `OBS-001`/`OBS-002` 的观测契约不矛盾；
  5. 后续 change（C02/C05/C08/C09）的 delta 可直接引用这三份契约，无需重复定义所有权或投影约束。
