# S2 断连/重连（0.1.2 独立目标，2026-11-12 追加）

- 状态：**partial**。180s 断连未触发 STALE（低于 300s 阈值）；旧 session 重启被拒，需新 enrollment；
  新 enrollment 后恢复 FRESH。自动 re-enrollment/session renewal 未复现。
- 环境：目标 `hnb-s4-target`；关联 `20261112-s2-0.1.2-independent-target.md`。

## 时间线

| 步骤 | 结果 |
|---|---|
| 初始 | FRESH，generation 1，revision 257 |
| `hnb-cluster-agent` scale=0，60s/120s/180s/240s | FRESH，revision 257 |
| 停机 300s | **STALE**，revision 257 |
| 停机 360s / 420s | STALE，revision 257 |
| scale=1，使用 PVC 中旧 session（首次测试） | 日志：`durable identity revoked or rejected; re-enrollment required`；未自动恢复连接 |
| 新建 enrollment `b4671e4b…`（首次）/ `enrollment3`（二次），更新 Secret 后 scale=1 | Agent 重新连接；FRESH，generation 1，revision 258 |

## 结论

- **STALE 转换成立**：停机 300s 后读模型从 FRESH 转 STALE，revision 冻结在 257；旧 ACTIVE/HEALTHY/CONNECTED 保留。
- 新 enrollment 后恢复 FRESH（revision 258），目标未被重复创建。
- 旧 session 过期后 Agent 不会自动获得新 enrollment；跨长断连的自动 session renewal/re-enrollment 未证明。
- observer generation 保持 1，20261018 的 generation 5 + source-reset 路径未复现。

## 待补证

1. Agent 自动 re-enrollment/session renewal（无人工介入）。
2. generation 提升与 PVC state source-reset。
3. 重连路径上的目标不重复创建已通过，但迟到/乱序观测的隔离需并入 3.5。

## generation/source-reset 修复（2026-11-12）

- 根因：Agent 使用静态 `OBSERVER_GENERATION=1`；平台 `agent_sessions` 已随 enrollment 提升到 1/2/3，
  但观测仍按 generation 1 标注。
- 修复：
  - `pkg/iam/agent_session_source.go` 暴露 `Generation()`，`set()` 记录 credential generation；
  - `cmd/cluster-agent/main.go` 启动时先加载/交换 session，observer 使用 session generation；
  - 新镜像 `harbor.hnb.local/hnb/cluster-agent:0.1.3`（digest `sha256:ff5593fd…`）。
- 验证：新 Pod 日志 `using session generation 3 for observations`；读模型
  **FRESH、observation_generation=3、observation_revision=2**（source-reset），目标未重复。
- 仍待补证：长停机后的自动 re-enrollment（当前仍需新 enrollment）；新 enrollment generation 4
  尚未消费，留待会话过期后验证。
