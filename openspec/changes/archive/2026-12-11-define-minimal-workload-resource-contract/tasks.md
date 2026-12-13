# Tasks: define-minimal-workload-resource-contract

> 本 change 为纯规格变更，无代码、无数据库迁移。但凡涉及**现有数据语义**的验证项（§2）不得省略——单位与零值语义若与实际数据不符，会造成静默数据损坏。

## 1. 现状核对（规格必须建立在实测之上）

- [x] 1.1 配额链实现核对：确认三级链的实际代码路径与语义。
  - 2026-12-11 实测：`pkg/core/target.go` 的 `TenantClusterAllocation{Quota, NamespacePrefix, IsolationEnabled}`、`Workspace.Quota`、`core.Quota{CPU,Memory,Storage,VGPU,VRAM,GPU}`；`cmd/apiserver/internal/application/tenant/service.go` 的 `UpsertTenantClusterAllocation`（拒负值）、`UpdateWorkspaceQuota`（工作空间总和比对租户额度）、`NamespaceQuotaFitsAllocation`（命名空间校验）、`BindWorkspaceCluster`（跨租户绑定拒绝）。链路完整。
- [x] 1.2 主规格缺口核对：确认 `identity-tenancy` 无任何配额 Requirement。
  - 实测 `grep -E '^### Requirement: .*(配额|Quota)' openspec/specs/*/spec.md` 结果为空；主规格仅 `TENANT-005~008` + `P1-ING-001~006`。
- [x] 1.3 零值语义核对：确认 `0` 在代码中的实际含义。
  - 实测 `if tenantQuota.CPU > 0 && sumCPU > tenantQuota.CPU` —— `0` 跳过校验，即「不限额」；`UpdateWorkspaceQuota` 用 `w.Quota != (core.Quota{})` 判定工作空间是否设过配额。
- [x] 1.4 编号查册：确认 `COMPUTE-001`、`TENANT-011` 可用，`TENANT-001~004` 不可回填。
  - `COMPUTE` 全库 0 引用 0 定义；`TENANT` 主规格最大 008，`TENANT-009/010` 已由 V5.3 分配（C03），故取 011；`TENANT-001~004` 在 `openspec/specs` 与 `docs` 均无定义，仅归档 change 有 Traceability 裸引用，判定为退役编号。
- [ ] 1.5 **现有数据单位取证**：抽样检查数据库与 API 实际写入的配额值，判断其真实单位（例如某租户 `Memory` 若为 65536 则可能是 MiB，若为 64 则可能是 GiB）。产出现状单位判定报告。
  - 该项是 §2.2 迁移决策的前置，未完成不得进入评审。

## 2. 规格评审

- [ ] 2.1 `COMPUTE-001` 评审：确认「共享语义而非共享对象」表述无歧义；确认容量四口径与「不维护可写容量副账」可被判定；确认不与 `AI-002`、`STO-001` 的对象定义重复。（COMPUTE-001）
- [ ] 2.2 `TENANT-011` 单位条款评审：基于 1.5 的取证结果，确认单位映射（CPU 毫核 / Memory MiB / Storage MiB / GPU 整卡 / VGPU 百分比 / VRAM MiB）与现有数据一致；若不一致，确认换算证据与 schema 版本标记方案，且**不得静默按新单位解读旧数据**。（TENANT-011）
- [ ] 2.3 `TENANT-011` 零值条款评审：确认 `0 = 不限额` 与现有实现一致，且「不允许」有独立表达方式；确认该条款不会锁死未设配额的租户。（TENANT-011）
- [ ] 2.4 `TENANT-011` 与 `TENANT-005/006` 边界确认：前者管配额数值与单位，后者管上下文传播与跨租户访问控制，确认无重叠。（TENANT-011、TENANT-005、TENANT-006）
- [ ] 2.5 `TENANT-011` 与 `KERNEL-002` 一致性：确认「配额变更属受治理管理动作」与 C01 的四类路径划分一致，不把配额查询也要求走 Operation。（TENANT-011、KERNEL-002）
- [ ] 2.6 `COMPUTE-001` 与 `ACCEL-001` 一致性：确认 `VGPU`/`VRAM` 的单位定义与 `ACCEL-001` 已定条款完全一致（百分比 / MiB），不出现两套单位。（COMPUTE-001）

## 3. 校验与对齐

- [ ] 3.1 运行 `openspec validate --all --strict`，确认两份 delta 结构合规、无孤儿引用。（COMPUTE-001、TENANT-011）
- [ ] 3.2 下游可用性验证：以 C03（`COMPUTE-003` 裸金属供给）、C17（`COMPUTE-004/005`）、C07（`SCHED-*`）的草案为样本，确认可直接引用 `COMPUTE-001` 的公共语义。（COMPUTE-001）
- [ ] 3.3 与 V5.3 §5.1 逐项比对：确认七类公共语义全部被 `COMPUTE-001` 覆盖，无遗漏。（COMPUTE-001）

## 4. 归档前置

- [ ] 4.1 评审记录归档：现状核对报告（1.1~1.5）、单位取证报告、评审结论存入 `evidence/`。（COMPUTE-001、TENANT-011）
- [ ] 4.2 归档：`openspec archive define-minimal-workload-resource-contract`，`TENANT-011` 合并进 `openspec/specs/identity-tenancy/spec.md`，创建 `openspec/specs/unified-compute/spec.md`。（COMPUTE-001、TENANT-011）

## 5. 不适用的验证项

| 项 | 结论 | 理由 |
|---|---|---|
| Schema/API 变更 | N/A | 本 change 不改 `core.Quota` 结构；单位声明属 API 文档与校验层要求，实现由后续 change 承担 |
| 数据库迁移 | N/A | 本 change 只要求「若单位不一致须提供换算证据」，不执行迁移 |
| 实现代码 | N/A | 无运行时组件 |
| 单元测试 | N/A | 无被测代码。评审以现状核对与 Scenario 覆盖检查代替 |
| 集成测试 | N/A | 同上 |
| 契约测试 | N/A | 不产生 Provider/Agent 契约 |
| E2E | N/A | 无可执行路径 |
| 部署物料 | N/A | 不改 `deploy/` |
| 回滚验证 | N/A | 回滚即还原 delta 与新 capability 目录 |
| 性能预算 | N/A | 0 常驻增量 |
| 灾备 | N/A | 不引入持久化数据 |
