# S2 / Agent 自动 re-enrollment 真机（独立目标，2026-11-12）

- 状态：**passed（受控 lab）**。操作员轮换 enrollment secret 后，Agent 在真实
  断连/重连中自动 exchange 新会话并重启 observer，无需重新创建目标或手工
  写入会话；secret 未轮换时保持 fail-closed。
- 环境：平台 `hnb-s4-clean`（0.1.8，kind v1.36.1）；独立目标
  `hnb-s4-target`（kind v1.36.4）；目标 ID
  `39cafce5-ed0b-52c2-bc2f-19257b48da37`。
- 关联：`20261112-agent-auto-reenrollment.md`、`20261112-s2-disconnect-reconnect.md`。

## 1. 物料

| 物料 | 身份 |
|---|---|
| cluster-agent 0.1.4（首个含 `ForceReenroll` 的验证镜像） | `sha256:4efaff96ed9658c9824cc6abd6c7882240ec678d731c9c1e6883a29965888370` |
| cluster-agent 0.1.5（修复启动期 observer generation 阻断） | `sha256:07e67801c4e5d2b8a1bfe6b764257011f1cfb78653f59e3cb1276d4dabbe32d8` |
| 独立目标 kubeconfig Secret | `local-aes/default/hnb-s4-target-reenroll-kubeconfig@1` |
| import Operation | `87025839-479e-42b8-a95d-9ed006d2ec38` succeeded |

## 2. 启动期修复（0.1.5）

0.1.4 在“旧 session 已撤销、observer state 中已有更高 generation”的启动路径
会先以默认 generation 1 启动 observer，命中
`observer state generation N is newer than session generation 1` 后
`log.Fatalf`，在 re-enrollment 之前就崩溃。

0.1.5 改为：

- session 未就绪时**不启动 observer**，先进入 tunnel 连接/重连流程；
- 在 `ForceReenroll` 成功或拿到有效 session generation 后再启动/重建 observer；
- 保留 `observer state` 的 source-reset 语义。

`go test ./cmd/cluster-agent/... ./pkg/iam/...` 通过。

## 3. 时间线

| 步骤 | 结果 |
|---|---|
| 0.1.3/0.1.4 初始独立目标 | Agent exchange gen1，目标 `FRESH`、`available=true`、gen1 |
| 创建 gen2 enrollment，更新目标 Secret | 目标侧 sidecar 将新 secret 原子写入私有文件；Agent 不重启 |
| 撤销 gen1 session，重建 tunnel-server 连接 | Agent 断连后重连，命中 `ForceReenroll`；日志 `re-enrolled session generation 2`；observer 以 gen2 重启 |
| 0.1.5 + 新 enrollment | Agent 启动时 `using session generation 3 for observations`，目标 gen3 `FRESH` |
| 更新 gen4 secret，撤销 gen3，丢弃 tunnel 连接 | **in-process**：日志 `re-enrolled session generation 4; reconnecting`；agent Pod restartCount **0** |
| 读模型 | gen4、revision 从 gen3 的 5 重置为 **1**（source-reset），`FRESH`/`available=true`，nodeCount=1 |
| 撤销 gen4，secret 不轮换，再次断连 | gen4 token 到期后日志 `session not ready ... service credential rejected`，随后 `durable identity revoked or rejected; re-enrollment required`；无新 generation |
| 新 enrollment + 重启 Agent | 自动 exchange gen5；日志 `using session generation 5`；目标 gen5 `FRESH`、revision 1 |
| 目标唯一性 | `resources/clusters` 仍只有 1 个 `hnb-s4-target-reenroll`，未重复创建 |

关键日志：

```
[agent] re-enrolled session generation 4; reconnecting
[agent] connected to tunnel server as 39cafce5-...
[agent] session not ready; waiting for a valid session before observations: service credential rejected
[agent] durable identity revoked or rejected; re-enrollment required
[agent] using session generation 5 for observations
```

## 4. 结论

- 单次 enrollment 仍只消费一次；轮换后的 secret 由 Agent 在撤销/拒绝路径自动
  exchange，生成更高 generation 的会话并持久化。
- observer 以 session generation 重启，读模型 source-reset 正确，旧 generation
  不能继续覆盖新观测。
- 未轮换 secret 时 fail-closed，没有静默复用已消费凭据。
- 目标未重复创建，重连后原 target ID 继续使用。

## 5. 限制与发现

1. **撤销传播缺口**：apiserver 的 `RevokeSessions` 调用的是 apiserver 进程内
   `TunnelServer.Revoke`，而 Agent 连接实际由独立 `tunnel-server` Deployment
   持有；0.1.8 分体部署下撤销不会立即关闭已建立的 WebSocket。本次通过重建
   tunnel-server 连接触发重连路径，证明 re-enrollment；`2.7` 中“撤销立即关闭
   精确连接”的结论在分体部署上不成立，需后续修复。
2. **observer token 不随 session 撤销失效**：撤销后到 session/observer token
   到期前，目标仍短暂保持 `FRESH`；本次 fail-closed 证据出现在 token 到期后。
3. **目标侧 secret 轮换依赖 lab sidecar**：产品 Chart 目前是 initContainer
   一次性 staging，运行中轮换 Secret 需要重启 Pod；本次 sidecar 是 lab 验证
   装置，不代表产品已自动同步。
4. 操作员仍必须轮换 enrollment secret；没有可续期 enrollment grant。
5. cluster-agent 0.1.5 尚未进入 release lock/候选包；需在 5.1/5.8 重新生成
   lock 并重跑候选。
