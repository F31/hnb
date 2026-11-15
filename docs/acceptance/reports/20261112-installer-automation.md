# 安装器自动化（0.1.8，2026-11-12）

- 状态：**partial**。四项手工前置已有代码/脚本自动化，升级路径实机验证；
  尚未用自动化重跑一次全新干净安装。

## 1. 改动

| 手工步骤 | 自动化 |
|---|---|
| 宿主 `postgresql` 解析 + 5432 转发 | `quick_install.go` 的 `prepareMigrationAccess` 自动 `kubectl port-forward svc/<host>`，解析随机本地端口并重写各平面 DSN；不再需要 `/etc/hosts` |
| apiserver 自迁移基线竞态 | `pauseSelfMigratingWorkloads` 在迁移前把 `deployment/apiserver` 缩容到 0 并在迁移后恢复原副本、等待 rollout |
| 空 schema 被 apiserver 先建 `users` | `resetFreshUnmanagedSchema` 仅在 **ledger=0 且 `users` 表为空** 时清理该基线；有 ledger 或用户数据的 schema 不触碰 |
| 后置 `hnb-conformance-trust` / `hnb-agent-token` | `prepare-secrets.sh` 从 lab 物料创建两个 Secret（`trust.json`/`keys.json`、`agent-token`） |
| 节点 Harbor 解析 | `scripts/lab/prepare-kind-registry.sh`：把 Harbor nginx 接入 `kind` 网络，按容器 IP 写 `https://<ip>:8443` 的 `hosts.toml` |

## 2. 验证

- 单测：DSN 主机重写、`Forwarding from` 端口解析、fresh-schema 守卫；
  `go test ./cmd/hnbctl/internal/cli/...` 通过。
- 升级安装 run `28f9ad958c9c4c15e22e82034c5c5023` **succeeded**；
  四阶段全绿；安装期间**无宿主 5432**（自动转发），结束后 apiserver 恢复为 **1/1**。
- Harbor 辅助脚本：重写 `hosts.toml` 后删除 platform-api Pod，重新拉取并 **1/1 Running**。
- 重生成锁：`sha256:d971a496…`，CLI digest `sha256:8100d4d3…`（与实测二进制一致）。

## 3. 限制

- 尚未用自动化完整重跑全新集群（此前干净安装使用手工步骤）。
- Harbor 辅助脚本是 kind 实验室专用，Harbor/节点重启后需重跑（IP 可能变化）。
- `hnb-agent-token` 仍是 lab 占位/旧令牌；有效令牌需安装后 onboarding，静态 TTL 24h。
- 迁移期间 apiserver 会短暂缩容到 0。
