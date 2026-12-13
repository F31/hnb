# define-model-serving-contract

- **Change ID**: `define-model-serving-contract`（规划编号 C08）
- **Tier**: T1（AI 平面模型域的对象边界与推理服务契约；不新增常驻组件）
- **影响平面**: AI Extension Plane（模型资产与推理）
- **受影响 specs**:
  - `ai-extension`：MODIFIED `AI-002`、ADDED `AI-010`
  - `model-serving`：**新建 capability**，ADDED `SERV-001`~`SERV-006`
- **依赖 change**:
  - `define-v5-architecture-decisions`（C01，已归档）——四类执行路径与三条封口条件；本 change 的 ModelService 走「声明式提交 = 短 Operation + Provider 控制器 reconcile」，不新开写入口。
  - `define-durable-intent-handoff`（C04a，已归档）——`OP-010` 三维状态分离。本 change 的 `JOB-003`/ModelService 创建直接复用，不重复定义。
  - `define-minimal-workload-resource-contract`（C03a，已归档）——`COMPUTE-001` 要求容器、批任务、AIJob 与 ModelService 复用统一租户/配额/审计；本 change 不得为推理单独造一套资源归属。
- **迁移影响**: 纯规格増补。既有 `AI-002` 的对象清单**不删减**，只补版本固定与边界声明；`AI-010` 与 `SERV-*` 为新增约束，无存量对象需要改写。
- **回滚策略**: 纯规格变更。回滚即还原 delta（含删除新建的 `model-serving` capability）。

## Why

V5.3 §5.1 的反向核对给出了一个硬读数：`AI-002` 已含 `ModelArtifact`/`ModelService`，但**「数据集资产」一栏仍是空白**，而模型侧的实际缺陷不是"对象不够多"，是**对象之间的职责没切开**。三处会在实施时立刻撞上：

**1. `AI-002` 一个 Requirement 装了八件事。** `ModelArtifact`、`ModelService`、`ModelEndpoint`、`AIProvider`、`PromptTemplate`、`GuardrailPolicy`、`EvaluationSuite`、`AIUsageRecord` 全在同一句里，每个都只有"要有"三个字。这导致一个具体后果：**"训练产出"到"对外服务"之间没有必经环节**。按现文本，一个刚训练完的 `ModelArtifact` 和一个经过评估、审批、签名的生产模型，在规格上地位相同——因为没人规定中间必须有东西。

**2. `AI-002` 与 V5.3 拟新增的 `AI-010` 语义重叠。** 规划 §5.3 已把这条列为「`AI-002` 与 `AI-010` 语义重叠未处理 → 模型域 spec 漂移，C08 与 C16 返工」。如果只 ADDED `AI-010` 而不 MODIFIED `AI-002`，同一批对象会有两处互相竞争的定义，后续 `SERV-003`（引用不可变 Release）与 C16（资源估算）会各自挑一个引用，漂移是必然的。

**3. 推理被隐含绑定在训练之后。** `AI-002` 把 `ModelService` 和 `ModelArtifact` 平铺在同一个清单里，没有说明"服务能引用什么"。实践中最容易落成的实现是"服务必须挂在某个训练作业下"，于是**已有外部模型无法直接上线**——而这是客户最常见的第一步（先把现成模型服务起来，再谈训练）。

本 change 的定位：把 `AI-002` 收窄为**对象目录与引用契约**，把发布治理交给 `AI-010`，把推理服务契约独立到 `model-serving`。三者边界互斥，不重叠。

## What Changes

### 一、`AI-002` 收窄为对象目录与引用契约（MODIFIED）

保留原有八个对象，补三条约束：

1. 每个对象 SHALL 有稳定 ID、租户归属、来源与版本引用；
2. 运行引用 SHALL 用不可变版本或内容摘要，**SHALL NOT 用可漂移标签**（`latest`）作为运行依据；已运行实例加载的物 SHALL NOT 因源对象变更而改变；
3. 本 Requirement **只定义目录、归属与引用**，SHALL NOT 定义"从登记到获得流量"的治理流程——该流程归 `AI-010`，二者不得互相包含。

标题与原有 Scenario 逐字保留（OpenSpec `MODIFIED` 要求），只在正文补约束并追加 Scenario。

### 二、`AI-010` 模型资产四对象分离与发布治理（ADDED）

`ModelArtifact` / `ModelEvaluation` / `ModelRelease` / `ModelService` 四对象，引用方向单向：

```
ModelArtifact ──► ModelEvaluation ──► ModelRelease ──► ModelService
   （产物）          （评测证据）        （可发布版本）      （运行实例）
```

四条硬约束：

- 登记 `ModelArtifact` **不**使其可发布、**不**使其获得流量；
- 重跑评测产生**新** `ModelEvaluation`，不覆盖历史；
- 生产发布 SHALL 经显式策略或审批，**SHALL NOT** 由"训练完成"或"评测通过"自动触发；
- `ModelService` 只引用 `ModelRelease`，**SHALL NOT** 直接引用 `ModelArtifact`。

撤回语义单独定死：撤回阻止**新建**引用，**SHALL NOT** 静默停掉已运行服务——已运行实例的处置必须显式声明。这一条防的是"撤回按钮变成生产事故"。

### 三、`SERV-001`~`SERV-006` 独立推理服务契约（ADDED，新建 `model-serving`）

| ID | 约束要点 |
|---|---|
| `SERV-001` | 独立 ModelService，可从已发布模型直接创建，**不以存在训练作业为前置** |
| `SERV-002` | ServingProvider SHALL 声明格式/Runtime/单多机/弹性/升级/流量能力；超出声明 SHALL 明确拒绝，**不得静默降级** |
| `SERV-003` | 不可变 Release、运行时版本、资源、最小可用、灰度、回滚、下线；变更走新代次，**不原地改模型引用** |
| `SERV-004` | 推理入口**复用** Gateway 认证/限流/审计，不建平行链路；模型感知路由为可选 |
| `SERV-005` | 弹性判据用请求/并发/队列/TTFT/TPOT/KV Cache/加速器组合，**不得仅用 CPU/GPU 利用率**；缩容先 drain |
| `SERV-006` | TTFT/TPOT/吞吐/队列/错误/加载/Token/成本可观测，验证长请求 drain 与实例故障恢复 |

## Capabilities

### New Capabilities

- `model-serving`：新建。Purpose 明确"只管服务运行契约，不管模型制作与发布审批"。

### Modified Capabilities

- `ai-extension`：MODIFIED `AI-002`（标题与既有 Scenario 保留）、ADDED `AI-010`。`AI-001`、`AI-003`~`AI-005` 文本不改。

## Impact

- **用户价值**：已有外部模型可直接上线，不必先造一个训练作业；训练完成不再等于可服务；撤回不会顺手把线上服务打挂。
- **非目标**：
  1. 不定义 `Dataset` 版本与血缘（`AI-007`、`AI-011`，属 C10）；
  2. 不定义缓存与分发（`AI-008`，属 C14）；
  3. 不定义训练产出登记的写入路径（`AI-009`，属 C11）；
  4. 不定义 RuntimeProfile 与三种选择模式（`SERV-007`/`008`，属 C08b）；
  5. 不定义推理资源估算与实测校准（`SERV-009`，属 C16）；
  6. 不引入具体 ServingProvider 实现选型（KServe 等只是可选 Provider，不进 Requirement 正文）；
  7. 不改任何代码、镜像与 `deploy/`。
- **兼容性**：`AI-002` 是**收窄**而非删除——八个对象全部保留，但"仅列出"不再等于"已定义"。已有引用 `AI-002` 的上游（`AI-RUN-01~03`、`AI-GOV-01`）仍然有效。
- **风险**：`AI-010` 的"发布须显式审批"会提高上线门槛。这是有意的：`AI-009` 明确"训练产出登记不自动批准"，若 `AI-010` 允许自动发布，两条会直接矛盾。对小团队场景，显式审批可由策略声明为"自动通过但留记录"，仍保留签名与撤回能力——**门槛可配置，记录不可省**。
- **资源预算**：0 常驻增量。`SERV-005` 的弹性信号若全部采集，会新增指标抓取；`SERV-006` 要求高频指标进时序系统而非 Read Model（对齐 `READ-001`），不增加内核事务库压力。
- **可观测要求**：四对象状态与引用关系、发布审批与签名、撤回与已运行实例的处置项、TTFT/TPOT/队列/KV Cache 必须可查。
- **退出判据**：
  1. `openspec validate --all` 通过，`AI-002`/`AI-010`/`SERV-001~006` 无孤儿引用；
  2. `AI-002` 与 `AI-010` 边界互斥——前者不含治理流程，后者不重列对象清单；
  3. C08b 可直接在 `SERV-002` 的声明字段上扩展 RuntimeProfile，无需改动本 change 的 Requirement 正文；
  4. `SERV-004` 与 `AI-003` 分层清晰：`AI-003` 约束 AI Gateway 数据面能力，`SERV-004` 约束推理入口必须归它治理。
