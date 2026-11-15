# S4 / S0 收口：0.1.8 支持矩阵（2026-11-12）

- 结论：**基础闭环（S0–S4 最小路径）在 0.1.8 候选上可发布**；生产 HA、外部
  backing、离线/air-gap、目标真机自动 re-enrollment 仍为 partial/blocked。
- 最终干净环境：自动化全新 kind 安装 run `ce125e3bb8ab100a1945ca6afb2907aa`
  **succeeded**；19/19 Running；admin 登录 200；平台库 136 表/107 迁移；
  无宿主 5432；apiserver 恢复 1/1。
- 物料：lock `sha256:51a58419…`、chart `e04ffea9…`、CLI `7d00b73d…`、
  apiserver `0677fc38…`、worker `8d94ffb4…`（manifest）。
- Provider：manifest `sha256:e169c096…`，conformance **production_ready**，
  有效期至 **2026-11-16T01:38:35Z**。

## 1. 已验证（0.1.8 基础闭环）

| 范围 | 结果 | 证据 |
|---|---|---|
| S0 | 范围/契约/可测量基线；1.4 预算仍 pending | `product-loop-baseline.md`、本报告 §4 |
| S1 | 服务身份、单次 enrollment、会话轮换、generation 修复 | `20261017-service-identity-lifecycle.md`、`20261017-identity-drill.md`、`20261112-*` |
| S2 | import→Agent→观测→FRESH/STALE→重连 | `20261112-s2-0.1.2-independent-target.md`、`20261112-s2-disconnect-reconnect.md` |
| S2 3.5 | 跨租户/迟到响应隔离（0.1.7） | `20261112-s2-3.5-cross-tenant-0.1.7.md` |
| S3 | deploy/upgrade/失败回滚/delete、外部读写、卷探针、Gateway/HTTPRoute、provider Service | `20261112-s3-0.1.2-*.md`、`20261112-s3-app-action-service-route.md` |
| S3 回写 | binding 创建 API、Operation 回写 status/UID/水位、readiness→Ready | `20261112-binding-create-writeback.md`、`20261112-s4-candidate-0.1.8-binding.md` |
| S4 安装 | 0.1.8 原地 + 自动化全新干净安装、19/19、admin、conformance | `20261112-s4-candidate-0.1.8-binding.md`、`20261112-s4-candidate-0.1.8-clean-install.md`、`20261112-installer-automation.md` |
| S4 工具链 | 自动 PG 转发/DSN、暂停 apiserver、空 users 基线清理、Harbor/secrets 脚本 | `20261112-installer-automation.md` |
| Agent | 轮换 secret 的自动 re-enrollment + observer generation 重启（仅单测；未入 0.1.8 镜像/lock） | `20261112-agent-auto-reenrollment.md` |

## 2. Partial / 未验证

- **生产 HA**：in-cluster-ha 三控制节点、故障切换、恢复未在 0.1.8 重跑。
- **外部 backing**：external PostgreSQL/NATS 未验证。
- **离线/air-gap**：未验证。
- **目标真机自动 re-enrollment**：目标集群已在干净安装前删除，仅单测；需下一独立目标。
- **S2 3.5 / S3 真机路径**：0.1.8 全新环境未重新创建目标和租户 B；已有 0.1.7 证据。
- **Portal UI**：UI 旅程未在 0.1.8 重新验收。
- **Binding 升级语义**：upgrade/rollback 尚未更新 releaseVersion/新 revision。
- **Conformance**：2026-11-16 到期前需重签；provider digest 未变。
- **早期中间版本 stuck Operations**：历史环境遗留，未清理。

## 3. Blocked（不推导通过）

- 离线包/依赖闭包（原 change 的 bootstrap/离线项）。
- S5–S7（运营、真实扩展/HA、GitOps）按范围延期，未勾选。

## 4. S0 收口

- 1.1–1.3 的范围、契约、可测量基线已完成；1.4 的
  PRODUCTION-BUDGETS/RECOVERY/CAPACITY/A14 仍待批准，保持未完成。
- 本报告与 `docs/deployment/supported-capability-matrix.md` 作为 S4 5.10
  的支持矩阵发布；HA/离线分别标注，不将未验证项计为通过。
