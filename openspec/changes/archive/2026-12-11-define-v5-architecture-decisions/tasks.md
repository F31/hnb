# Tasks: define-v5-architecture-decisions

> 本 change 为纯规格与台账变更，无代码、无数据库迁移、无部署物料。凡不适用的验证项在 §5 逐条说明理由，不省略。

## 1. 查册与 ADR 台账

- [x] 1.1 ID 查册：核对 V5.3 §9 拟用的全部新 ID 与仓库实际占用，判定历史空档是否可回填。（KERNEL-023、RT-001）
  - 2026-12-11 实测 `openspec/specs/*/spec.md`：KERNEL 已用 001–005、016–022（最大 022），`KERNEL-006~015` 在 `openspec` 与 `docs` 全库从未出现，判定为历史退役空档、不可回填，故采用 `KERNEL-023`。`COMPUTE-001~003`、`HCI-001/002`、`SERV-001~006`、`PACK-001~006`、`READ-001`、`JOB-001~005`、`FABRIC-001~004`、`AI-006~011`、`SCHED-001~009`、`ACCEL-001~006` 全库 0 引用 0 定义，可分配。`PUPG` 主规格最大 004（005/006 在 `in-cluster-ha-backings` delta 内），故 V5.3 的 `PUPG-007` 成立；`TENANT` 最大 008、`SEC` 最大 005、`PSCALE` 最大 003、`STO` 最大 006、`AI` 最大 005，与 V5.3 拟用编号一致。
- [ ] 1.2 ADR 台账：将 V5.3 §0.3 的 14 条临时决议键（`HNB53-D01`~`D14`）逐条登记为正式 ADR，含决策、替代方案、影响范围、生效条件与关联 Requirement。（KERNEL-002、KERNEL-023）
- [ ] 1.3 冲突登记：把本 change 发现但不在范围内的两处语义冲突登记为待办并指派 change——`AI-002` 与 `AI-010` 的对象模型重叠（→ `deliver-model-release-and-serving`）、AI-Ops 无 ID 命名空间（→ `deliver-readonly-intelligent-operations`）。（KERNEL-023）

## 2. 规格修订

- [ ] 2.1 `KERNEL-002` 修订评审：确认新文本覆盖四类路径、明确排除项、并以"所有权已注册"作为放宽前提；确认不削弱既有 Operation 审计链。（KERNEL-002）
- [ ] 2.2 `P1-WRITE-004` 同步修订评审：确认与 `KERNEL-002` 措辞互证，且未把"Provider 协调"整体豁免为无约束行为。（KERNEL-002）
- [ ] 2.3 `KERNEL-023` 新增评审：确认四类公共职责与负清单条目覆盖 V5.3 §3.2/§3.3，且四项证明要求可被评审执行。（KERNEL-023）
- [ ] 2.4 `RT-001` 范围增量评审：确认三类分类与 `targetKind` 过滤语义未被改动，新增段落仅约束"本期认证范围"并明确非永久禁止。（RT-001）
- [ ] 2.5 语言与术语一致性：`KERNEL-002`、`KERNEL-023`、`RT-001` 保持中文，`P1-WRITE-004` 保持英文原文语种；术语"受治理管理动作""声明式提交""持续协调""数据面"在全库统一。（KERNEL-002、KERNEL-023）

## 3. 校验与对齐

- [ ] 3.1 运行 `openspec validate --all --strict`，确认无孤儿引用、无 ID 冲突、delta 结构合规。（KERNEL-002、KERNEL-023、RT-001）
- [ ] 3.2 后续 change 互斥性验证：以 `deliver-aijob-contract-and-read-model` 与 `deliver-scheduling-responsibility-chain` 的草案 delta 为样本，确认其不再与修订后的主规格对立。（KERNEL-002）
- [ ] 3.3 文档勘误：在 V5.3 §9.1 补入 `P1-WRITE-004`、在 §9.2 把 `HNB53-R01` 标注为"已由 `RT-001` 增量承载"，避免方案与规格继续分叉。（RT-001）

## 4. 归档前置

- [ ] 4.1 评审记录归档：ADR 台账、查册报告、评审结论与异议处理记录存入 `evidence/`。（KERNEL-002、KERNEL-023、RT-001）
- [ ] 4.2 归档：`openspec archive define-v5-architecture-decisions`，delta 合并进 `openspec/specs/platform-kernel/spec.md` 与 `openspec/specs/runtime-target/spec.md`。（KERNEL-002、KERNEL-023、RT-001）

## 5. 不适用的验证项

| 项 | 结论 | 理由 |
|---|---|---|
| Schema/API 变更 | N/A | 不新增或修改任何 API 契约；`OP-003` 十态集合不变 |
| 数据库迁移 | N/A | 不新增表、列或索引 |
| 实现代码 | N/A | 无运行时组件；本 change 只改主规格与台账 |
| 单元测试 | N/A | 无被测代码。评审以规格文本比对与查册脚本结果代替 |
| 集成测试 | N/A | 同上 |
| 契约测试 | N/A | 不产生 Provider/Agent 契约 |
| E2E | N/A | 无可执行路径 |
| 部署物料 | N/A | 不改 `deploy/` |
| 回滚验证 | N/A | 回滚即还原 spec delta 与 ADR 记录，不涉及运行目标写入；还原后重跑 3.1 即视为回滚验证 |
| 性能预算 | N/A | 0 常驻增量 |
| 灾备 | N/A | 不引入持久化数据 |
