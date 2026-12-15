# Temporal/Cadence 评估决策记录（任务 8.6）

> 状态：**decision-recorded-not-triggered**。本文是决策记录，不是基准测试、
> 不是 Temporal/Cadence 原型，也没有替换 Operation Engine。机器可读契约见
> `docs/operations/temporal-cadence-evaluation.yaml`。

## 1. 决策

**当前不采用 Temporal/Cadence**（`do-not-adopt`），Operation Engine 保持
`operation-worker` + outbox + NATS 现状，未新增任何外部工作流引擎依赖、未做原型、
未做引擎对比基准。原因：8.6 要求"仅当阈值被突破时才评估"，而所有阈值都必须用
生产级测量来判定；当前 **supported capacity envelope 未发布**（8.3 未闭环）、
backlog 恢复演练未批准（8.5 未闭环），没有任何证据能证明阈值被突破。在没有测量
的情况下引入外部工作流引擎是一次无依据的重写，而不是容量决策。

## 2. 阈值定义

阈值是**评估触发器**，不是性能声明，全部锚定既有预算文档
（`docs/performance-budgets.md`、`deploy/monitoring/hnb-slos.yaml`）：

| 维度 | 预算 | 触发条件 |
| --- | --- | --- |
| 并发 | 1000 targets / 10000 operations / 100 并发提交；submit p95 < 500ms、listOperations p95 < 200ms、submit 吞吐 > 100 req/s | 在 8.4 优化之后仍持续突破预算 |
| 持续时长 | Operation step p95 < 30s；backlog 恢复窗口 300–600s | 在 8.4 优化之后仍突破预算 |
| 补偿复杂度 | 补偿机制已存在（`compensation_records`、`StatusCompensating`），但未做步骤数/嵌套/人工介入评审 | 未评估；须先完成补偿复杂度评审才能作为触发依据 |

只有 `PRODUCTION_EVIDENCE` 级别的测量才能判定阈值被突破；`lab`、`functional`、
`MEASURED`-only、`NOT_RUN`、`INVALID` 报告以及 `Unknown` 信号、缺失样本都不能满足
触发条件，也不会被当作"达标"。

## 3. 当前状态与复评条件

- `triggered: false`，`triggerReason: no-published-capacity-envelope`；
- 未评估任何引擎、未写迁移方案、未做引擎间基准对比；
- 出现以下任一情况必须复评：容量信封发布且显示预算被突破、backlog 恢复演练批准
  且突破窗口、补偿复杂度评审完成且超出预算。

## 4. 边界与门禁

本记录不关闭 8.6 之外的任务，也不代表容量目标已达成；HARD-008 仍为 `blocked`，
平台 `productionAuthorized=false`。`scripts/validate_temporal_evaluation.py` 锁定：
阈值与既有预算一致、decision 为 not-triggered/do-not-adopt、设计文档 Open Question 6
已链接到本记录、任务复选框保持未勾、登记册仍为 blocked；任何宣称已触发、已采用、
已测容量或已替换引擎的改动都会使门禁失败。
