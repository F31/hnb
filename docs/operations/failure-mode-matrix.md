# 失败模式矩阵

机器可读版本是 [`failure-mode-matrix.yaml`](failure-mode-matrix.yaml)（`hnb.failure-modes/v1`，16 条）。本文是给值班人看的版本：哪坏了、能不能看见、该按哪份 runbook 做。

## 一句话结论

**恢复路径大多有文档，检测大多没有。** 16 条里有 12 条 `detection.level: gap`，2 条 `defined`、2 条 `stored` —— 也就是说这些故障目前只能靠人发现，而不是靠告警。这不是遗漏记录，是仓库的真实状态：第 7 章的 SLO/告警是 `proposed`，其中 `api-availability`、`provider-latency` 甚至因为采集信号不存在而 `blocked`。

`detection.level` 的定义：

| level | 含义 | 依据 |
| --- | --- | --- |
| `stored` | API 已经原样返回的持久化状态，人能在 Fleet 视图看到 | 有对应的列与 handler |
| `defined` | 本仓库**定义**了规则/SLO，但仓库内没有求值器在跑 | `deploy/monitoring/*.yaml` |
| `gap` | 没有任何观测。"没有告警"不等于"健康" | 无 |

`evidence.state` 只有两种：`functional-drill`（在功能集群跑过，`productionAuthorized=false`）与 `not-drilled`（本仓库没有该故障的演练记录）。

## 矩阵

| ID | 组件 | 故障 | 检测 | 恢复 |
| --- | --- | --- | --- | --- |
| FM-001 | apiserver | 单副本丢失 | gap | 删除 Pod，确认新副本 Ready 并核对 `/health`、`/ready` |
| FM-002 | apiserver | 启动失败（配置/重复路由/缺密钥） | gap | 读日志定位致命原因，修配置后重放；重复 mux pattern 会 panic，是刻意行为 |
| FM-003 | platform-api | 进程不可用 | gap | 重启；确认 outbox relay 重连、排队 operation 继续 |
| FM-004 | operation-worker | 停机超过有界窗口 | gap | 重启后排空积压，逐条核对重复命令只产生一次执行与一次完成 |
| FM-005 | nats | JetStream 不可用/节点丢失 | gap | 恢复 stream 或节点，确认 relay 补发 outbox 后再排空 |
| FM-006 | postgresql | 主库丢失 | gap | 提升副本、改 DSN、确认幂等键没有二次生效 |
| FM-007 | postgresql | 数据丢失需恢复 | defined（`restore-rto`，drill-only） | 恢复到干净库、核对标记行、重新指向平台 |
| FM-008 | kms | Provider 被停用/主密钥不可用 | gap | 重新激活 provider，确认密钥版本仍可解析，再重试失败操作 |
| FM-009 | tunnel-server | 隧道不可用 | stored（fleet 读模型） | 重启，确认 agent 重连，且 freshness 回到 FRESH |
| FM-010 | cluster-agent | 单目标 agent 离线 | stored（fleet 读模型） | 重启；会话过期则用新的作用域令牌重新注册 |
| FM-011 | providers | 步骤执行中崩溃 / 目标 API 不支持 | defined（`operation-success`） | 修凭据或版本后**重试步骤**，不要重建 operation |
| FM-012 | projection-controller | 控制器停机 | gap | 以单写者（Recreate）重启，观察 `status.drift` 真正消失 |
| FM-013 | backup-worker | 备份失败或未调度 | gap | 查 job 历史、修因、立即补一次备份并验证 dump 可打开 |
| FM-014 | monitoring | 监控栈不可用 | gap | 恢复后确认指标回到数值而不是 Unknown；不要回填空窗 |
| FM-015 | portal | 控制台不可用 / 提供旧构建 | gap | 重启并核对线上资产摘要与发布构建一致 |
| FM-016 | hnb-core-provider | 已发布域名证书过期 | gap | 续期 Secret、确认监听器重载，再查一次 inventory 诊断 |

## 三条容易被误读的边界

1. **FM-007 的 33 秒不是 RTO。** `20261114-rto-rpo-drill.md` 的记录是 `rtoSeconds 33 / rpoSeconds 24`，但同一份报告写明 `functionalTest=true`、`productionAuthorized=false`，且 RTO 是 CLI 开始到成功，**不含检测、决策**。它证明流程可执行，不证明生产 RTO。
2. **FM-004 的 300–600s 是窗口，不是已批准的上界。** `hnb-backlog-recovery.yaml` 的 `recoveryBound.drainSeconds` 仍是 `null`。
3. **FM-009/FM-010 的 `stored` 不等于"会告警"。** Fleet 读模型把 `UNKNOWN/DISCONNECTED/STALE` 原样透传，没有人看仪表盘就没人知道。但它是唯一不需要新增采集就能接出来的信号——**优先给这两条接线**。

## 接线优先级（如果要让这张表开始有价值）

1. `stored` → 告警：fleet `freshness_state != FRESH` 持续 N 分钟（FM-009/010），成本最低、覆盖面最大。
2. `defined` → 求值：`operation-success` 已有 SQL 口径，缺的是 evaluator（FM-011）。
3. `gap` 里最危险的两条：FM-013（备份静默失败会让 RPO 悄悄退化）与 FM-014（监控自身故障会移除所有检测）。

## 门禁

```bash
python3 scripts/validate_architecture_docs.py      # 组件/runbook/检测引用必须存在
cd scripts && python3 -m unittest test_validate_architecture_docs
```
