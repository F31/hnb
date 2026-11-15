# Agent 自动 re-enrollment（0.1.8，2026-11-12）

- 状态：**partial → passed（真机，0.1.5）**。机制与单测完成；后续在独立目标完成真机自动 re-enrollment，见 `20261112-s2-agent-reenrollment-live.md`。

## 1. 行为

- enrollment secret 仍是**单次使用**；不会静默复用已消费凭据。
- 会话被撤销/拒绝时，cluster-agent 调用
  `AgentSessionTokenSource.ForceReenroll`：
  - 重新读取 `AGENT_ENROLLMENT_SECRET_FILE`；
  - 仅当文件已被操作员**轮换**（内容变化）时交换新会话；
  - 成功后持久化会话、更新 observer token、重启 renewal loop；
  - 若文件未变/缺失，保持 fail-closed，日志要求 re-enrollment。
- 新会话 generation 变化时，agent 停止并重启 observer producer
  （`startObserver`），以新 generation 继续上报；旧 reporter 退出后再启动，避免状态文件竞争。
- `run` 的 version 守卫防止旧会话的 renewal 覆盖刚重新入网的会话。

## 2. 验证

- `TestAgentSessionTokenSourceForceReenrollWithRotatedSecret`：
  - 轮换 secret → 新凭据、generation 递增、exchange 恰好一次；
  - 同一 secret 再次调用 → 返回 false（不重放）。
- 既有 rotation/fail-closed/persistence/observer token 测试继续通过；
  `go test ./pkg/iam/... ./cmd/cluster-agent/...` 通过。

## 3. 边界

- 需要操作员在断连前/时轮换 enrollment secret 文件；无长期 bootstrap 凭据。
- 未实现可续期 enrollment grant；单次凭据安全语义保持不变。
- 0.1.8 目标集群已在干净安装前删除；该验证已在下一个独立目标完成（0.1.5，gen3→gen4 in-process），
  见 `20261112-s2-agent-reenrollment-live.md`。
- 代码尚未构建进 0.1.8 的 cluster-agent 镜像/lock；当前候选运行 agent 0.1.3。
