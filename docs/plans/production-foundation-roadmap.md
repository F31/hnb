# 生产容器集群底座推进计划

- Date: 2026-11-27
- Scope owner: platform / foundation
- Status: planning
- Production authorized: false

## 1. 决策与范围

本阶段优先把容器集群底座做扎实，再回到应用全生命周期增强。

在生产可用之前，应用侧只保留已验证的 Deploy/Upgrade/Rollback/Delete，不继续扩展
Autoscaling、GitOps、CI/CD、灰度/蓝绿；这些进入 P1，不阻塞基础生产认证。

### 1.1 拓扑决策

必须先做一个明确决定：

- **Production-HA-6（推荐认证路径）**：3 control-plane + 3 worker，3 个 zone。
- **Fused-3（3 台融合）**：每台 control-plane + worker + etcd；只允许在完成以下条件后
  作为生产 profile：
  - 修改 `preflight-liteha.sh` 对 worker 的计数规则，增加融合节点识别；
  - 3 台位于 3 个 failure domain；同 zone 只能作为 pilot；
  - 明确 system-reserved/PriorityClass/PDB；
  - 证明单节点故障时 etcd/PG/NATS/核心组件仍满足 quorum 和可用性；
  - 有独立验收报告，不沿用现有 LiteHA 结论。

在拓扑决定完成前，不启动“生产认证”工作。

### 1.2 P0 / P1 边界

P0（本计划范围）：

- 集群管理
- 节点管理
- 监控运维
- 备份恢复
- Harbor + 应用市场统一制品仓库
- 安装/升级/回滚、安全、RBAC、审计、发布物料
- 生产证据与支持文档

P1（本阶段不做）：

- HPA/VPA/KEDA
- GitOps/CI-CD
- 金丝雀/蓝绿/流量治理
- 服务网格
- Edge 真机执行/离线缓存
- AI/数据服务
- 大规模应用模板生态

## 2. 工作流与任务

### FND-00 生产基线（P0，1–2 迭代）

- [ ] FND-00.1 确定 Production-HA-6 或 Fused-3，并写入支持矩阵。
  - 2026-11-27 code slice：Fused-3 preflight、`hnb.io/workload-host=true` 检查、taint/zone 检查和离线 topology 测试已加；Fused3 evidence 仍 blocked，等待真实 3 AZ/节点故障/资源竞争验收。
  - 2026-11-27 code slice：新增 HA3N preflight（`HNB_TOPOLOGY=ha3n`、`HNB_MIN_WORKERS=N`），同时统计 dedicated worker 与额外 workload-host 融合节点；真实 N=2/3 加节点/故障/zone E2E 未执行。
- [ ] FND-00.2 固定 Kubernetes/OS/containerd/kubelet 版本矩阵。
- [ ] FND-00.3 固定 Release Lock、镜像 digest、Chart digest、迁移 baseline。
- [ ] FND-00.4 建立 3 节点或 6 节点验收环境，含 3 AZ/LB/DNS/NTP/对象存储。
- [ ] FND-00.5 建立生产验收模板和失败证据模板。
- [ ] FND-00.6 冻结“生产可用”定义：哪些故障必须容忍、RTO/RPO、告警时限。

退出条件：

- 拓扑、支持矩阵、环境、验收模板全部签字/记录；
- 不再用 lab 结论替代生产证据。

---

### FND-CL 集群管理（P0）

- [ ] FND-CL.1 目标集群 create/import/self-target 全链路真实环境通过。
- [ ] FND-CL.2 target enrollment、agent 重连、credential 轮换、retire 全链路通过。
- [ ] FND-CL.3 target 健康/版本/capability snapshot/观测水位可见且可诊断。
- [ ] FND-CL.4 provider manifest 与 action conformance 自动注册，覆盖 deploy/service/httproute/storage/network。
- [ ] FND-CL.5 cluster detail、node summary、版本、证书、事件、Operation 历史完整。
- [ ] FND-CL.6 tenant/RBAC/namespace 边界、审计、配额在集群视图闭环。
- [ ] FND-CL.7 target 断连、STALE、credential 失效、provider 不可用可恢复。
- [ ] FND-CL.8 集群升级/回滚的 maintenance window 和失败恢复流程。

退出条件：

- 新建、导入、升级、退役至少各 1 次真实 E2E；
- 单节点故障后 target 仍 FRESH；
- 凭据轮换不影响 Operation；
- provider 缺 action/过期 conformance 会 fail closed。

---

### FND-NODE 节点管理（P0）

- [ ] FND-NODE.1 node inventory：CPU/内存/disk/NIC/Pod count/容量/污点/标签。
- [ ] FND-NODE.2 cordon/uncordon/drain 真实 PDB、DaemonSet、hostPath、emptyDir 场景。
- [ ] FND-NODE.3 add/remove/replace worker 真实执行，含 SSH/SreviceAccount 边界。
- [ ] FND-NODE.4 node OS/containerd/kubelet 版本检查与维护模式。
- [ ] FND-NODE.5 control-plane/worker rolling upgrade，含 etcd snapshot 和失败回滚。
- [ ] FND-NODE.6 节点 NotReady/磁盘压力/网络异常/证书异常告警。
- [ ] FND-NODE.7 节点替换后 PVC/工作负载/agent/provider 状态恢复。

退出条件：

- 真实 3 节点环境完成 add → drain → remove → replace；
- 滚动升级中断后可恢复；
- 节点故障不导致平台控制面不可用；
- 关键工作负载有 PDB 保护。

---

### FND-OBS 监控运维（P0）

- [ ] FND-OBS.1 部署 HA Prometheus + 3 Alertmanager + Grafana + Loki + node-exporter + KSM。
- [ ] FND-OBS.2 Prometheus 抓取 cluster-agent、HNB、PG、NATS、Harbor、Gateway；远端存储/保留策略。
- [ ] FND-OBS.3 HNB alert-manager 与 Prometheus Alertmanager/Webhook 对接。
- [ ] FND-OBS.4 默认告警：Node、PG、NATS、Harbor、CNI、PVC、磁盘、证书、outbox、Operation、Provider binding。
- [ ] FND-OBS.5 Dashboard：集群、节点、存储、网络、Harbor、SLO、容量、告警。
- [ ] FND-OBS.6 外部 blackbox probe：Portal、API、Harbor、Gateway、DNS、TLS。
- [ ] FND-OBS.7 日志检索、保留、脱敏、容量。
- [ ] FND-OBS.8 60 秒 critical 告警演练和 72 小时 soak。
- [ ] FND-OBS.9 collect/support bundle 安全传递、保留、到期销毁。

退出条件：

- critical 故障 60 秒内进入告警中心并完成通知；
- 72 小时无不可解释断点；
- 日志/指标/告警在节点故障后仍可用；
- 支持包不泄漏 Secret/私钥/客户数据。

---

### FND-BAK 备份恢复（P0）

- [ ] FND-BAK.1 etcd 定时快照、校验、恢复。
- [ ] FND-BAK.2 platform/market/artifact 三平面 PG 备份、PITR、恢复。
- [ ] FND-BAK.3 NATS JetStream stream/consumer 备份与恢复。
- [ ] FND-BAK.4 Harbor PostgreSQL/Redis/S3/registry metadata 备份与恢复。
- [ ] FND-BAK.5 平台 Secret、master key、release lock、配置、审计的备份与恢复。
- [ ] FND-BAK.6 应用 PVC/CSI 快照/文件级备份与恢复。
- [ ] FND-BAK.7 备份加密、保留、完整性、失败告警、定期恢复验证。
- [ ] FND-BAK.8 单节点故障、PG 主故障、NATS 节点故障、Harbor 故障演练。
- [ ] FND-BAK.9 干净节点恢复、离线恢复、RTO/RPO 记录。

退出条件：

- 管理面 etcd、三平面 PG、NATS、Harbor、PVC 均可恢复；
- RTO/RPO 达到冻结指标；
- 恢复后 tenant/secret/audit/operation 身份一致；
- 至少一次干净环境全量恢复。

---

### FND-HAR Harbor 统一制品仓库（P0）

- [ ] FND-HAR.1 Harbor 生产拓扑：外部 PG/Redis/S3，TLS，≥2 ready endpoint。
- [ ] FND-HAR.2 Tenant/Workspace → Harbor Project 映射、RBAC、Robot、配额、隔离。
- [ ] FND-HAR.3 统一存储：container image、软件包、Helm OCI、OCI artifact。
- [ ] FND-HAR.4 扫描、SBOM、签名、漏洞策略、镜像准入。
- [ ] FND-HAR.5 Replication、Retention、GC、Pull cache、air-gap 同步。
- [ ] FND-HAR.6 Harbor 备份/恢复/故障切换/证书/机器人轮换。
- [ ] FND-HAR.7 审计、配额、容量、失败告警。
- [ ] FND-HAR.8 Harbor 单点不可用时的拉取策略和离线降级。

退出条件：

- 2 个 Harbor endpoint 或外置 HA；
- tenant 不能跨 project 读写；
- Helm OCI 与镜像均可按 digest 拉取；
- Harbor 故障不影响已运行工作负载；
- 备份可恢复。

---

### FND-MKT 应用市场（P0）

- [ ] FND-MKT.1 统一 Product/Release/Artifact/Version/Digest 模型。
- [ ] FND-MKT.2 Image/软件包/Helm OCI/Chart 的统一发布和校验。
- [ ] FND-MKT.3 Release publish/promote/deprecate/yank，版本不可变。
- [ ] FND-MKT.4 依赖、values schema、README、license、SBOM、签名。
- [ ] FND-MKT.5 Install/Upgrade/Uninstall 走 Operation/Provider 或 extension-worker。
- [ ] FND-MKT.6 Tenant catalog、配额、审批、审计。
- [ ] FND-MKT.7 Market UI：浏览、版本、安装、升级、卸载、状态、失败原因。
- [ ] FND-MKT.8 Harbor project/robot 与 Market release 绑定。
- [ ] FND-MKT.9 离线导入、air-gap 同步、包完整性校验。

退出条件：

- 一个镜像应用和一个 Helm 应用完成 publish → install → upgrade → uninstall；
- 版本不可变且 digest 校验；
- 租户隔离和审批通过；
- 失败可回滚/可诊断。

---

### FND-SEC 安全与发布（P0）

- [ ] FND-SEC.1 OIDC/LDAP/SSO、组映射、管理员分离。
- [ ] FND-SEC.2 租户/Workspace 配额、网络隔离、审计导出。
- [ ] FND-SEC.3 Secret/master key 生命周期、轮换、备份、吊销。
- [ ] FND-SEC.4 镜像扫描、签名、准入、运行时基线。
- [ ] FND-SEC.5 Release lock、SBOM、签名、离线 bundle、升级兼容矩阵。
- [ ] FND-SEC.6 Provider conformance/trust、manifest 自动注册、token 自动续期。
- [ ] FND-SEC.7 清理 direct proxy、默认 Secret、危险权限。

退出条件：

- 无默认管理员口令/共享 Secret；
- 生产 token 可自动续期；
- 新镜像必须过签名/扫描策略；
- 离线安装和升级可重复。

---

### FND-GATE 生产验收（P0）

- [ ] FND-GATE.1 干净环境首次安装。
- [ ] FND-GATE.2 管理面原地升级/回滚。
- [ ] FND-GATE.3 单节点故障、单 PG/NATS/Harbor 故障。
- [ ] FND-GATE.4 60 秒告警、72 小时 soak。
- [ ] FND-GATE.5 全量备份恢复和干净节点恢复。
- [ ] FND-GATE.6 多租户隔离、RBAC、审计、配额。
- [ ] FND-GATE.7 文档、runbook、support bundle、升级矩阵。
- [ ] FND-GATE.8 生产授权评审和例外清单。

生产授权必须同时满足：

- P0 任务关闭；
- 无未处理 critical security；
- 所有关键故障演练通过；
- 证据可复现；
- 明确支持的拓扑和版本。

## 3. 里程碑

| 里程碑 | 内容 | 退出条件 |
|---|---|---|
| M0 | 拓扑/支持矩阵/验收环境 | FND-00 关闭 |
| M1 | 集群+节点 | FND-CL/NODE 关闭 |
| M2 | 监控+备份 | FND-OBS/BAK 关闭 |
| M3 | Harbor+市场 | FND-HAR/MKT 关闭 |
| M4 | 安全/发布/验收 | FND-SEC/GATE 关闭 |

建议按 2 周迭代推进；实际周期取决于团队并行度和是否有 3 AZ/6 节点环境。

## 4. 风险

- 3 台融合节点与当前 preflight/worker 统计规则冲突。
- 3 台同 AZ 无法满足 failure-domain 认证。
- Harbor 与 Prometheus/Loki 同机时会挤压控制面资源。
- HNB alert-manager 通知 worker 单副本，HA 多副本需先做幂等/leader election。
- provider token 自动续期未闭环。
- 无干净环境安装、真实备份恢复和 72h soak，不能宣称生产可用。

## 5. 明确不做

- 应用 HPA/VPA/KEDA
- GitOps/CI-CD
- 金丝雀/蓝绿
- 服务网格
- Edge 真机/离线缓存
- AI/数据服务
- 大规模应用生态
- 完整个性化 UI 重做

这些在底座生产认证后进入 P1。
