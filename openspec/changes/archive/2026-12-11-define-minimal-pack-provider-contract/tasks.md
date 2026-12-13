# Tasks: define-minimal-pack-provider-contract

> 本 change 为纯规格变更，无代码、无数据库迁移、无部署物料。凡不适用的验证项在 §5 逐条说明理由，不省略。

## 1. 契约边界核对（先做，否则后面评审会反复）

- [ ] 1.1 `PROV-011` 与 `PROV-001` 逐字段比对：确认 `ownership` 段只新增「对象类型 / 字段范围 / 模式 / 冲突策略 / fencing 等级 / 投影契约」，不重复 `PROV-001` 已有的名称、版本、权限、健康检查等字段。产出对照表存档。（PROV-011、PROV-001）
- [ ] 1.2 `PACK-005` 与 `PROV-009` 边界确认：前者管「停用三阶段」，后者管「卸载拒绝与依赖检查」，确认无重叠表述，且二者对「残留 finalizer / CRD / 数据」的处理措辞一致。（PACK-005、PROV-009）
- [ ] 1.3 `READ-001` 与 `OBS-001`/`OBS-002` 边界确认：确认投影约束（幂等、背压、stale）与观测契约（指标、告警、SLO）不互相定义对方职责。（READ-001、OBS-001、OBS-002）
- [ ] 1.4 `PACK-006` 与 `PROV-002` 边界确认：`PROV-002` 是「Provider 进程与故障隔离」，`PACK-006` 是「扩展故障不得影响内核身份/审计/无关 Pack」，确认前者是实现机制、后者是结果保证，不重复。（PACK-006、PROV-002）

## 2. 规格评审

- [ ] 2.1 `PROV-011` 评审：确认「所有权必须静态声明、运行时自注册一律拒绝」可被判定；确认 `OWNER_CONFLICT` 与 `OWNER_FENCING_UNSUPPORTED` 两个原因码语义互斥且覆盖全部拒绝路径；确认四种模式按「目标 + 对象范围」声明而非按 Provider 声明。（PROV-011）
- [ ] 2.2 `PACK-001` 评审：确认 `installState` 与 `enableState` 的分离在 Scenario 中被验证，且「已安装不等于已启用」有独立断言。（PACK-001）
- [ ] 2.3 `PACK-002` 评审：确认签名与 SBOM 为硬性拒绝项而非警告；确认「不可回滚迁移需显式确认」可执行；确认最小清单与 V5.3 §3.5 的 YAML 示例逐项对应。（PACK-002）
- [ ] 2.4 `PACK-004` 评审：确认「预检失败不留半启用状态」包含「不创建 PackInstallation 记录」这一强断言，而不只是「不部署控制器」。（PACK-004）
- [ ] 2.5 `PACK-005` 评审：确认 Disable 三阶段与 Uninstall 的措辞严格区分，且「Disable 不驱逐运行中负载、不删数据」有独立 Scenario。（PACK-005）
- [ ] 2.6 `PACK-006` 评审：确认「扩展全故障时审计与授权仍可用」可被独立验证，不依赖任何扩展在场。（PACK-006）
- [ ] 2.7 `READ-001` 评审：确认 stale/unknown 的触发条件（generation 落后 / 超时效 / 断连）三者都被覆盖；确认「高频遥测不入投影」有独立 Scenario。（READ-001）
- [ ] 2.8 术语一致性：全库统一使用「受管字段」「Owner」「fencing」「stale」「PackInstallation」「Disable/Uninstall」；确认与 C01 引入的「受治理管理动作」「声明式提交」「持续协调」不冲突。（全部）

## 3. 校验与对齐

- [ ] 3.1 运行 `openspec validate --all --strict`，确认三份 delta 结构合规、无孤儿引用、无 ID 重复。（全部）
- [ ] 3.2 跨 change 引用核对：`PROV-011`、`PACK-*`、`READ-001` 对 `KERNEL-023` 的引用依赖 C01 归档；确认 C01 归档后引用可解析，或在 C01 未归档期间标注为「待归档后生效」。（KERNEL-023）
- [ ] 3.3 下游可用性验证：以 C02（运行形态）、C09（AIJob）的草案 delta 为样本，确认它们能直接引用本 change 的三份契约，无需重复定义所有权或投影约束。（PROV-011、PACK-001、READ-001）
- [ ] 3.4 与 `deploy/component-units.yaml` 的映射说明：确认 proposal/design 中「现有条目 → 三对象」的映射方向明确，且不要求本 change 改造该文件。（PACK-001）

## 4. 归档前置

- [ ] 4.1 评审记录归档：字段对照表（1.1）、边界确认记录（1.2~1.4）、评审结论与异议处理存入 `evidence/`。（全部）
- [ ] 4.2 归档：`openspec archive define-minimal-pack-provider-contract`，`PROV-011` 合并进 `openspec/specs/provider-conformance/spec.md`，并创建 `openspec/specs/extension-runtime/spec.md` 与 `openspec/specs/read-model-contracts/spec.md`。（全部）

## 5. 不适用的验证项

| 项 | 结论 | 理由 |
|---|---|---|
| Schema/API 变更 | N/A | 不新增 API 端点；`ownership` 是 Manifest 字段扩展，Schema 版本号策略由 C02 决定 |
| 数据库迁移 | N/A | 不新增表、列或索引 |
| 实现代码 | N/A | 无运行时组件；本 change 只定义契约 |
| 单元测试 | N/A | 无被测代码。评审以规格文本比对与 Scenario 覆盖检查代替 |
| 集成测试 | N/A | 同上 |
| 契约测试 | N/A | 本 change 定义契约本身，不产生可执行的 Provider/Agent 契约测试 |
| E2E | N/A | 无可执行路径 |
| 部署物料 | N/A | 不改 `deploy/`；`component-units.yaml` 的改造属 C02 实现任务 |
| 回滚验证 | N/A | 回滚即还原 delta 与两个新 capability 目录；还原后重跑 3.1 即视为回滚验证 |
| 性能预算 | N/A | 0 常驻增量；`READ-001` 的背压条款反而降低目标侧风险 |
| 灾备 | N/A | 不引入持久化数据；`PACK-005` 明确 Disable 不删数据 |
