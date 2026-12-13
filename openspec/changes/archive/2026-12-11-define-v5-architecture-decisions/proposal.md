# define-v5-architecture-decisions

- **Change ID**: `define-v5-architecture-decisions`
- **Tier**: T0（内核执行边界与运行目标分类；不引入任何常驻组件、中间件或数据库）
- **影响平面**: 平台内核平面（执行边界）、运行治理平面（运行目标分类）；不改变四平面业务契约
- **受影响 specs**: `platform-kernel`（MODIFIED `KERNEL-002`、`P1-WRITE-004`；ADDED `KERNEL-023`）、`runtime-target`（MODIFIED `RT-001`）
- **依赖 change**: 无。本 change 是 V5.3 后续全部 change 的前置门禁
- **迁移影响**: 无代码与数据迁移。语义变化为**放宽**而非收紧：既有经 Operation 的管理动作行为不变；既有控制器此前被 `KERNEL-002`/`P1-WRITE-004` 现文本判定为"旁路写入"，本 change 后转为允许，但必须先按 `PROV-001` 注册所有权、权限、冲突策略与投影契约才可启用
- **回滚策略**: 纯规格与 ADR 变更，回滚即还原 spec delta 与 ADR 台账；不写入任何 RuntimeTarget，无数据面回滚

## Why

V5.3 的核心架构决议（`HNB53-D02`/`D03`）要求"受治理管理动作经 Operation，声明式对象由 Owner 控制器持续 Reconcile"。这与当前 T0 主规格**直接冲突**，冲突不是措辞问题而是语义对立：

- `KERNEL-002` 现文本：「任何门户、Copilot、Provider 或 Controller SHALL NOT 绕过该状态机直接改变 RuntimeTarget」。按字面，TrainingProvider 协调 TrainJob、HPA 扩缩、kube-scheduler 绑定、checkpoint 周期任务全部违规。
- `P1-WRITE-004` 现文本：「No public route, Marketplace event consumer, agent, Console action, CLI, AI extension, or Provider SHALL write a RuntimeTarget outside that chain」。同样把 Provider 的持续协调列为禁止。

后果是：**V5.3 §6 AIJob 全生命周期、§7.1 调度责任链、§4.7 目标侧自治三项设计，在现有基线下不可实施**——不是实现难度问题，而是规格上被禁止。若不先修订这两条 T0 要求，后续 `deliver-aijob-contract-and-read-model`、`deliver-scheduling-responsibility-chain` 等 change 的 delta 会与主规格互斥，`openspec validate --all --strict` 之后仍然语义矛盾。

同时 V5.3 §9 的规格修订清单存在三处缺口，本 change 一并处理其中两处：

1. **`P1-WRITE-004` 未列入修订清单**（V5.3 §9.1 只列 `KERNEL-002`）。只改 `KERNEL-002` 无法解除冲突。
2. **`RT-001` 已定义三类运行目标**，V5.3 §9.2 却另建临时键 `HNB53-R01` 表达"本期仅三类、不新增认证"。查册结果：`RT-001` 原文已覆盖"三类容器执行目标"，缺的只是"本期不新增"的范围约束，应作为 `RT-001` 的 MODIFIED 增量，而不是新 Requirement。

第三处缺口（`AI-002` 与 `AI-010` 语义重叠、AI-Ops 无 ID 命名空间）不属于内核边界，留给对应 change 处理，本 proposal 的 Non-Goals 明确记录，避免遗漏。

## What Changes

- **`KERNEL-002` 语义重构**：从"Operation 唯一写入口"改为"受治理管理动作的唯一执行链"。明确四类路径：受治理管理动作走 Operation；声明式对象由 Owner 控制器持续 Reconcile；作业提交用短 Operation 可靠接受意图后异步交接；数据面流量不穿透中心。
- **`P1-WRITE-004` 同步收窄**：把"任何 Provider 不得写 RuntimeTarget"改为"任何 Provider 不得在链外接收受治理管理命令"；允许 Provider 在意图交接后协调其自有原生资源，前提是所有权已注册。
- **`KERNEL-023` 新增**：内核最小职责与负清单。四类公共职责（Identity & Policy、Capability Contract、Execution & State、Event & Audit）为内核必含；GPU 设备插件、具体调度器、推理引擎、CNI/CSI 实现、成本/血缘工具、AI Copilot 等默认不得进入内核二进制或必启依赖；例外须提交资源预算与退出方案。
- **`RT-001` 增加范围约束**：本期仅实施与认证 `KubernetesTarget`/`ContainerEngineTarget`/`EdgeRuntimeTarget`；新增运行时类型或更换管理底座须独立架构决议与认证矩阵，不得由普通 change 绕过；同时明确该约束是**本期范围**而非架构永久禁止，且不预建虚拟化专用接口。
- **建立 ADR 与 ID 台账**（非规格产物）：把 V5.3 §0.3 的 14 条临时决议键（`HNB53-D01`~`D14`）登记为正式 ADR 记录；出具 ID 查册报告，锁定 `KERNEL-023` 可用、`KERNEL-006~015` 为历史空档不可回填、`COMPUTE-002/003` 从未注册因而可安全分配。

## Capabilities

### New Capabilities

无新增 capability 目录。`KERNEL-023` 归入既有 `platform-kernel`。

### Modified Capabilities

- `platform-kernel`：`KERNEL-002` 由"唯一写入口"改为"受治理管理执行链"，新增四类路径的边界与排除项；`P1-WRITE-004` 由"任何 Provider 不得写目标"收窄为"不得在链外接收受治理管理命令"，并为交接后的持续协调设定所有权注册前置；新增 `KERNEL-023` 内核负清单。
- `runtime-target`：`RT-001` 增加"本期认证类型封闭 + 新增须独立 ADR + 不预建虚拟化接口"的范围约束，保留既有三类分类与 Read Model 过滤语义不变。

## Impact

- **用户价值**：解除 AI 训练/推理/调度设计在规格层的阻塞；同时把"哪些写入必须经平台"讲清楚，避免用户误以为装了 HNB 就丧失原生 kubectl/GitOps 能力。
- **非目标**：不实现任何运行时组件；不新增 Pack/Provider；不改变 Operation 状态机（`OP-003`）；不引入 Composer、Resource Fabric、设备治理；不处理 `AI-002`/`AI-010` 重叠与 AI-Ops ID 命名空间（分别留给 `deliver-model-release-and-serving` 与 `deliver-readonly-intelligent-operations`）。
- **兼容性**：`KERNEL-002` 收窄后，此前被判定为违规的控制器协调转为合规，属**放宽**，不破坏既有合规实现；`RT-001` 仅增加范围约束，三类分类与 `targetKind` 过滤语义不变。既有 change（`production-platform-hardening` 等）不受影响。
- **安全风险**：放宽 `KERNEL-002` 可能被误用为"控制器可任意写"。本 change 以三条硬约束封口——Owner 必须注册（`PROV-001`）、同一受管字段唯一写者、目标侧授权/审计不可绕过（`TENANT-005`、`SEC-001`）。未注册所有权的控制器仍视为旁路。
- **资源预算**：0。不新增常驻进程、不新增中间件、不新增数据库表。
- **可观测要求**：不新增指标。但要求后续 change 在投影中记录 `admissionOwner`/`placementOwner`/`ownerEpoch`（由 `SCHED-004`、`PROV-011` 承担），本 change 只确立"必须可归属"这一原则。
- **退出判据**：
  1. `openspec validate --all --strict` 通过，`platform-kernel` 与 `runtime-target` 无孤儿引用；
  2. `KERNEL-002`、`P1-WRITE-004`、`RT-001` 的新文本经评审确认不再禁止 Owner 控制器持续 Reconcile；
  3. ADR 台账 14 条临时决议键全部登记，每条含决策、替代方案、影响范围与生效条件；
  4. ID 查册报告出具，明确 `KERNEL-023` 无冲突、`KERNEL-006~015` 不可回填、`COMPUTE-002/003` 可分配；
  5. 后续 change（C02a 起）的 delta 与修订后主规格不再互斥。
