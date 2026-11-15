# 独立目标 import / Agent / FRESH（0.1.10 kind 目标，2026-11-13）

- 状态：**passed（lab，S2 import/Agent/FRESH）**。平台为三云主机 HNB 0.1.10
  LiteHA；目标为独立 kind 集群 `hnb-s4-target`（v1.36.4、1 node），不是平台
  同集群。
- 目标接入：在 WSL 侧以 `ssh -R 16445:127.0.0.1:44955` 把 kind API 暴露给云
  主机 localhost；云主机 `socat TCP4-LISTEN:16446` 转发；目标 kubeconfig
  `server=https://10.60.131.187:16446`、`insecure-skip-tls-verify=true`，经
  `POST /api/v1/secrets:register` 注册为 `local-aes/default/hnb-s4-target-cloud@1`。
- Provider：重新登记 lifecycle manifest（identity digest
  `sha256:e169c096…`）和签名 conformance（evidenceRef
  `sha256:e87b6189…`，`production_ready`），修复 HA 恢复后
  `provider_manifests` 为空导致的 `PROVIDER_ROUTE_NOT_FOUND`。
- Import：`ImportRuntimeTarget` operation
  `efb1a9c2-61c7-4b74-8162-129a43e0fb9c` **succeeded**；目标 ID
  `987b4c16-db68-556e-980d-725480be3660`，`displayName=kind-s4-target-cloud`。
- Agent：cloud enrollment `745e97db-1c77-4f70-bd77-3991092cfeb6`；目标侧
  cluster-agent 0.1.5 使用 cloud identity manifest，exchange 经公网
  `http://117.50.198.124`、ingest 经 `/v1/observations`；会话 generation 1。
- 读模型：`RUNNING / ACTIVE / HEALTHY / CONNECTED / FRESH`，`runtimeVersion=v1.36.4`、
  `nodeCount=1`、`cpuTotal=24C`、`memoryTotal=15GiB`、`observationGeneration=1`、
  `observationRevision=1`。
- 边界：目标 kubeconfig 的 API 通路依赖 WSL→云的 lab reverse SSH/socat；目标
  agent 的 tunnel 仍在重连（观察上报已 FRESH，tunnel EOF 需另修）；kind 目标
  不是生产独立集群，未做 S3 全旅程。
