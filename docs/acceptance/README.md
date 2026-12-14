# 功能成熟度与验收证据

`registry.yaml` 是验收台账；源码存在、测试通过、容器启动、真实业务验收分别记录。
历史会话结论不作为发布资格。Blocked 表示目标尚未达成，不得改成 cancelled 隐藏缺环。

产品闭环建设入口：[`S0 复用/缺口基线`](product-loop-baseline.md)、
[`统一底座与四档组装契约`](../deployment/profile-composition-contract.md)、
[`阶段计划/预算/证据校验`](product-readiness-manifests.md)。这些建设记录不提升既有认证。

2026-12-14 新增：HARD-003 物理 base backup + PITR（tasks 3.4b）。
契约新增 `postgres-physical`（`pkg/core/backup/execution.go`）——它是**集群级**产物，
带 `plane` 直接被 `Artifact.Validate` 拒绝；迁移 `121_physical_pitr_backup` 把恢复锚
（`base_backup_start_lsn`/`stop_lsn` 为 `PG_LSN`、`timeline`）与引擎绑定：物理备份没有锚不是
base backup，逻辑 dump 带锚是无法重放的谎。`wal_archive_ref` 必须是 scheme:// 引用且拒内联
凭据；`restore_tasks` 的 `pitr_target_lsn`/`pitr_target_time` 互斥。
执行器 `pkg/core/backup/postgres/physical.go`：归档未配置（`wal_level`/`archive_mode`/
`archive_command`/in-recovery 任一不满足）即拒拍；锚取自 `backup_label` 而非时钟；
目录摘要含相对路径名（否则两份不同集群可碰撞）；`RestorePITR` 需隔离且空目录，
写入 `recovery.signal` + `postgresql.auto.conf`（不启动服务，故不宣称已恢复）；
`VerifyPITR` 要求目标已退出 recovery 且每个 probe 命中。
`scripts/validate_backup_execution.py` 49→75 条断言，`test_validate_backup_execution.py` 66 项
（17 条新负向）。真实演练 `physical_pgdrill_test.go`（`HNB_PG_PHYSICAL_DRILL=1`）在
PostgreSQL 16 上取真 base backup、在两次写入之间取 LSN 目标、恢复后**查询**证明第 2 条在、
第 3 条不在。这仍是演练：生产未配置 WAL 归档，RPO 仍为 24h dump 间隔，生产授权 false。

2026-12-13 新增：[`生产就绪门禁：重算与归档`](production-readiness.md)
（`hnb.production-readiness/v1` 登记 12 个 HARD-00x P0 gate；`scripts/validate_production_readiness.py`
从威胁模型/feature flags/SLO/capacity template/fleet evidence/runbooks 反推每 gate 状态，
双向防漂移，只用 production 级、functionalTest=false、报告摘要匹配、scope 完整的证据认证；
认证矩阵为所有 gate scope 的交集，未覆盖的 os/arch/k8s/CNI/backing 组合保持 blocked；
只有 productionAuthorized=true 且全部 promotion claim 认证才允许归档。当前
`productionAuthorized=false`、archive blocked、12 gate 全部 blocked/partial，无虚构认证）。

2026-12-13 新增：[`生产就绪报告模板`](production-readiness-report-template.md)
（HARD-001 的 gate→evidence→rollback 映射骨架；每个 P0 门禁一行，evidence 必须是真实报告+sha256，
functionalTest/缺证据/过期都保持 blocked；promotion claim 只在全门禁认证且命中所有 scope 交集时认证。
`pkg/core/readiness` 是机器可读判定，hnbctl install/upgrade 与 `GET /api/v1/production-readiness`
共用它，`scripts/validate_readiness_wiring.py` 绑定调用点与 register 防漂移。当前仍为模板，不是授权）。

2026-12-13 新增：HARD-004 安全证据防回退门禁（`scripts/validate_security_hardening.py`，fail-closed 静态门禁）。
锁定 4.7 会话轮换（半生命周期轮换/永久停止/ForceReenroll）+ 撤销（`TunnelServer.Revoke`
精确匹配 tenant+cluster、`CloseRevoked`、DELETE agent-session 路由、signing-key overlap window）
与具名测试；4.8 [`安全审计证据/威胁模型评审清单`](../security/security-audit-evidence.yaml)
（`hnb.security-audit-evidence/v1`，绑 `security_audit_events` 真实字段 + 不可变触发器 +
15 条 threat 的 7 enforced/5 partial/3 gap 分布；approver 恒 null、无外部审计/渗透测试）。
这是静态绑定，不是真实轮换演练或外部安全审计；gap/partial 威胁仍是未闭合风险。

2026-12-13 新增：HARD-002 HA 防回退门禁（`scripts/validate_ha_hardening.py`，fail-closed 静态门禁）。
锁定 2.1 六组件 PDB、2.2 topology spread + priority class、2.3 lite-ha 三副本
Alertmanager + 通知幂等去重断言、2.4 无 host-cluster 静态 token（改 enrollment/renewable
session）、2.5 [`单点清单`](ha-single-point-inventory.yaml)（`hnb.ha-single-points/v1`，
每个 gateRef/componentRef 绑真源、evidence 只有 not-drilled/functional-drill/blocked）。
这是防回退静态证明，不是真实 HA3N 故障演练；生产授权仍为 false。

2026-12-13 新增：HARD-002 HA 演练证据契约（tasks 2.6–2.8）。
[`ha-drill-profile.yaml`](ha-drill-profile.yaml)（`hnb.ha-drill-profile/v1`）定义 3 AZ/3 控制面/5 节点、
单节点故障（控制面+backing、quorum 存活）、RTO/RPO 预算与 HA profile 提升回滚（需见证人）的要求；
[`ha-drill-evidence.yaml`](ha-drill-evidence.yaml)（`hnb.ha-drill-evidence/v1`）默认 `status: not_run`
（唯一已存在的 2026-11-14 RTO/RPO 报告是 functional，非生产 SLO 证书）。`scripts/validate_ha_drill.py`
只校验证据包的形状/算术/honesty，default 评级 NOT_RUN；只有 production 环境 + 四项 drill 全部 completed
+ 带 trace 引用的 artifacts 验签才评 PRODUCTION。`production-readiness-register.yaml` 的 HARD-002
已绑定该 `status`（not_run→completed），篡改源即 SOURCE_DRIFT。这是验证器不是演练执行器；不连集群、不跑
SQL、认证不了 artifact 真伪；真实 HA3N 安装/故障切换/回滚仍未执行，生产授权仍为 false。

2026-12-13 新增：HARD-012 运行时回退验证（`scripts/validate_runtime_fallback.py`，fail-closed 静态门禁）。
12.2：静态证明 projection 是只读模型——所有非测试源码无 PG 写 SQL/Exec/命令创建，
无执行二进制把 `platform.hnb.io` 当命令来源，`crdProjection.enabled=false` 只掉 CRD 不掉负载；
12.3：四种 stale outcome 在 HTTP 层被覆盖、deny→409/0 operations、audit 行在 403 之前写入
（两处 call site 顺序被锁定）。这是静态验证，不是真实集群演练；生产授权仍为 false。

2026-12-12 新增：[`HARD-009 management fleet / Nano-Edge evidence register`](management-fleet-nano-evidence.md)
（`hnb.profile-evidence/v1` 登记 ManagementFleet 7 条、Nano 5 条运行时断言；`scripts/fleet_evidence.py`
只接受 production 级、已批准、release 固定、带 sha256 artifact 与真实报告记录，且断言必须由
`live-drill`/`live-scan`/`measured`/`upstream-run` 证明，render/unit 与模板报告被拒；register 声明的状态
跑在 hnbctl `CurrentEvidence` 之前即报 `GATE_DRIFT` 并保持 blocked。当前两个 profile 均 `blocked`，
真实管理集群安装、fleet failover、活集群目标侧扫描、edge 离线演练与真实 Karmada 上游都未执行）。

2026-11-27 新增：[`Console information architecture`](../deployment/console-information-architecture.md)
（五组一级菜单、部署拓扑/运维中心/平台管理迁移、旧路由保留；DB migration 113 + deployment topology page tests）。

2026-11-27 新增：[`Fused-3 topology preflight code slice`](reports/20261127-fused3-topology-preflight.md)
（`HNB_TOPOLOGY=fused3`、`hnb.io/workload-host=true`、taint/zone 检查和 7 个离线 topology 测试；
真实 3 台融合节点、节点故障和 3 AZ 证据未执行，Fused3 仍 blocked）。

2026-11-27 新增：[`G5 diagnostics collect code slice`](reports/20261127-g5-diagnostics-collect.md)
（租户诊断 facts、脱敏 collect、0600 console token 和负向测试通过；真实环境采集/故障演练未执行）。

2026-11-27 新增：[`G4 storage/network code slice`](reports/20261127-g4-storage-network-code-slice.md)
（PVC/PV typed lifecycle、Storage health UI、DNS/ReferenceGrant/CA trust 诊断代码与单测通过；
无真实集群 E2E，retained-volume sanitize、CNI 和 provider manifest 上线仍待完成）。

2026-11-15 新增：[`G3 node manage Intent/BFF code slice`](reports/20261115-g3-node-manage-intent.md)
（`ManageNode` intent + `node-manage` planner/BFF/IAM/provider 已接；cordon/uncordon 单元与集成代码测试通过；
未部署 live Operation/Portal，drain/upgrade/remove/replace 未实现）。

2026-11-15 新增：[`G3 node cordon/uncordon provider slice`](reports/20261115-g3-node-cordon-provider.md)
（Provider 新增 node-cordon/node-uncordon，patch Node.Unschedulable；单元测试通过；
尚未接 Intent/BFF/Portal，drain/upgrade/remove/replace 未实现）。

2026-11-15 新增：[`G1 lab artifact signatures`](reports/20261115-g1-lab-artifact-signatures.md)
（clean Chart、candidate lock、SBOM manifest 使用本地 RSA 3072 签名并即时验签；
无受信签名身份/HSM/透明日志/来源证明，非生产签名）。

2026-11-15 新增：[`G1 clean-chart functional upgrade`](reports/20261115-g1-clean-chart-functional-upgrade.md)
（ clean candidate lock/chart 通过 functional upgrade，run `d8b68831…` 全阶段 succeeded、19/19、
迁移账本 108/107/107；非正式 release，bundle 仍绑定旧 Chart digest）。

2026-11-15 新增：[`G1 clean-chart candidate re-lock`](reports/20261115-g1-clean-chart-relock.md)
（clean chart `6c79aa…` 重锁为 candidate；`hnbctl render` 成功、20 个唯一镜像；
非正式 lock，未重新安装/签名）。

2026-11-15 新增：[`G1 Harbor robot rotation/revocation`](reports/20261115-g1-harbor-robot-rotation.md)
（pull-only robot A→B，pull secret 更新后 B 成功；删除 A 后旧 secret 拉取返回 401/ImagePullBackOff；
证书轮换仍是手工，外部 Secret/KMS 与自动过期检查未完成）。

2026-11-15 新增：[`G1 registry reference inventory`](reports/20261115-g1-registry-reference-inventory.md)
（20 个 lock digest 在 `hnb-replicated` 全部可解析，missing=0；新增 reference-check 脚本；
未执行 Harbor GC、无 post-GC 存活证明）。

2026-11-15 新增：[`G1 candidate SBOMs`](reports/20261115-g1-image-sboms.md)
（20 个 candidate 镜像 Syft SPDX SBOM、1,088 packages、manifest sha256 `7fe9b2…`；
CVE DB 下载失败，签名/来源未完成，非正式发布物料）。

2026-11-15 新增：[`G1 Chart/bundle hygiene`](reports/20261115-g1-release-chart-hygiene.md)
（`hnb-0.1.10-clean.tgz` 168 entries、sha256 `6c79aa…`，移除旧包中的 `__pycache__`/测试文件；
Ubuntu candidate bundle verify `complete=true`；clean chart 与现有 lock digest 不一致，正式 re-lock 仍 blocked）。

2026-11-15 新增：[`G0 执行状态`](reports/20261115-g0-execution.md)
（1.1–1.4、1.6 完成，1.5 待审批，2.1–2.8 环境 blocked；5/79 任务完成，预检 6 failures）。

2026-11-15 新增：[`生产闭环登记表`](production-closure-register.yaml)、[`证据分级`](production-evidence-grading.md)
（登记 10 个 `PLC-*` Requirement：8 partial、2 blocked、0 done；`make production-closure-check` 校验 ID/状态/
evidence/blocker；G0 环境清单见 `reports/20261115-g0-environment-inventory.md`）。

2026-11-14 新增：[`复制 registry 故障切换安装（partial）`](reports/20261114-replicated-registry-failover-install.md)
（源 Harbor `172.20.0.3` + 公网 host/pod 阻断，从 `hnb-replicated`（Harbor 复制 execution 23）安装；
run `86622984…` 四阶段 succeeded、19/19 Running、镜像全 replicated、迁移 108/107/107、Portal/API 200；
非 Harbor endpoint HA/独立故障域）。

2026-11-14 新增：[`Harbor 复制到独立 registry（partial）`](reports/20261114-harbor-replication.md)
（private project `hnb-private` → 本地 registry `hnb-replicated`；target health healthy，manual execution 23
`Succeed` 20/20，20 个目标 manifest 按 lock digest 可解析；非 Harbor HA、非独立故障域）。

2026-11-14 新增：[`Harbor trusted TLS + auth pull（partial）`](reports/20261114-harbor-trusted-tls.md)
（重签 lab CA 下服务器证书，SAN 含 `172.20.0.3`；kind node 改为 `ca` 路径、去掉 `skip_verify`；
`curl`/openssl verify=0、public crictl pull 成功；private project + pull secret 的 kubelet pull 644ms；
未验证 Harbor HA/复制/证书轮换）。

2026-11-14 新增：[`私有 Harbor TLS/auth 功能安装（partial）`](reports/20261114-harbor-private-registry-install.md)
（private project + pull-only robot + `imagePullSecret`；匿名 pull 返回 UNAUTHORIZED，20 镜像按 digest
复制；`RenderLockedChart` 向所有工作负载注入 pull secret；run `d35c4351…` 四阶段 succeeded、19/19 Running、
镜像全 `hnb-private`、Portal/API 200；同 Harbor 实例、非 HA）。

2026-11-14 新增：[`PostgreSQL RTO/RPO 功能演练（partial）`](reports/20261114-rto-rpo-drill.md)
（受控 marker + 10m 预算；snapshot `05:34:05Z`、last write `05:34:29Z`，恢复 RTO=33s、RPO=24s，
`rtoVerified=true`、`rpoVerified=true`；included marker 保留、lost markers 消失、19/19 Running、
Portal/API 200；非生产 SLO）。

2026-11-14 新增：[`完整功能恢复（PG + JetStream + Secrets，partial）`](reports/20261114-full-functional-restore.md)
（17 个 Secrets + JetStream file-store + 三平面 PG 一起恢复；临时 tenant 消失、被改坏的 `hnb-agent-token`
恢复原 hash、迁移账本 108、19/19 Running、Portal/API 200；未覆盖外部 KMS、RTO/RPO、HA）。

2026-11-14 新增：[`独立 registry 功能安装（partial）`](reports/20261114-independent-registry-install.md)
（本地 `registry:2` + 20 镜像按 digest 复制；源 Harbor `172.20.0.3` 与公网在 host/pod 层阻断，
本地 registry `172.20.0.12:5000` 放行；run `9d6ab44a…` 四阶段 succeeded、19/19 Running、
镜像全来自本地 registry、Portal/API 200；registry 非 Harbor、无 HA/TLS/auth）。

2026-11-14 新增：[`宿主 + Pod 公网阻断功能安装（air-gap-like，partial）`](reports/20261114-airgap-pod-egress-install.md)
（新 kind 集群先阻断 IPv4 host OUTPUT 与 pod FORWARD 公网，再执行安装；probe 显示公网 blocked、
Harbor/service open；run `22a7bf57…` 四阶段 succeeded、19/19 Running、镜像全 `hnb-offline`、
迁移 108/107/107、Portal/API 200；仍非独立 registry、非 Ubuntu、仅 IPv4）。

2026-11-14 新增：[`宿主公网阻断功能安装（air-gap-like，partial）`](reports/20261114-airgap-functional-install.md)
（kind 节点 OUTPUT 公网阻断、内网 Harbor/集群 CIDR 放行；run `03e665bf…` 四阶段 succeeded、19/19 Running、
镜像全部来自 `hnb-offline`、迁移账本 108/107/107、Portal/API 200；未隔离 Pod FORWARD egress、
未使用独立 registry、节点非 Ubuntu）。

2026-11-14 新增：[`Ubuntu 24.04 离线 .deb 闭包（partial）`](reports/20261114-ubuntu-deb-closure.md)
（117 个 .deb 在 `ubuntu:24.04` + `--network none` 容器中 `dpkg -i` 全成功，`dpkg --audit` 干净，
kubeadm/kubelet/kubectl 1.36.6、containerd 2.2.1、crictl 1.36.0 等可执行；未验证 systemd/kubeadm init/
kernel/真实 Ubuntu 主机）。

2026-11-14 新增：[`功能恢复（PostgreSQL-only，partial）`](reports/20261114-functional-postgresql-restore.md)
（新增 `recovery restore --execute --functional-test --yes`；校验目标 cluster UID/namespace/config/lock/dump
digest，暂停全部平台 Deployment 后用 `pg_restore` 恢复三平面；临时 tenant 在恢复后消失，19/19 Running、
迁移账本 108、Portal/API 200；JetStream/identity/KMS/RTO 未覆盖）。

2026-11-14 新增：[`离线功能回滚（resource rollback，partial）`](reports/20261114-offline-functional-rollback.md)
（`upgrade --rollback` 仅允许 functional-test；`PlanRollback` 拒绝不可逆迁移/缩容/re-backing；
run `61579a47…` 全阶段 succeeded，回退到 0.1.10，19/19 Running、迁移账本不变、Portal/API 200；
未验证不可逆迁移、数据恢复或生产回滚）。

2026-11-14 新增：[`离线功能升级（synthetic 0.1.11，partial）`](reports/20261114-offline-functional-upgrade.md)
（same-profile patch upgrade 不再要求 profile path；`upgrade --to --functional-test` 要求 offline+内网 registry；
PG 迁移复用 port-forward/暂停 apiserver；run `716e85d2…` 全阶段 succeeded，19/19 Running，迁移账本不变，
Portal/API 200；目标 Chart 仅改版本，rollback/真实 0.1.11 未验证）。

2026-11-14 新增：[`离线功能安装（内网 Harbor + 本地 bundle，partial）`](reports/20261114-offline-functional-install.md)
（kind 上 20 个锁镜像复制到 `hnb-offline`，clean functional install 一次成功；19/19 Pod Running、
迁移账本 108/107/107、Portal/API 登录 200；`productionAuthorized=false`；修复迁移前 PG service endpoint
readiness 竞态；未验证 Ubuntu `.deb`、独立 registry、禁公网、升级/恢复）。

2026-11-13 新增：[`边缘节点 165.154.162.78 与 Karmada lab（partial）`](reports/20261113-edge-karmada-la.md)
（清理失败的第二套 `hnb-ext` 并保留外部 PG/NATS；洛杉矶 2C/2GB 主机安装 k3s `v1.36.4+k3s1`，
HNB 目标 `edge-165-la` FRESH；主机集群 Karmada `v1.18.2` 控制面 Ready，边缘以 Push 成员接收
PropagationPolicy 并运行 Deployment；已转为 **Pull** 成员 `edge-165-pull`，`pull-app` 1/1；
`karmada-provider` 已 live，NATS mTLS/成员状态/策略创建与更新（保留 immutable label）通过；
同一 `kubernetes-provider` 已按 binding `target_id` 在 host/edge 两个目标分别完成 deploy+delete，
证明 lab 多目标路由；operation-worker 已加入 tenant 启动预热以续期 service credential；
tenant B 已用普通 HNB 登录、tenant-scoped service identity 和 HNB API binding/operation
完成 `hnb-app-b` deploy，并进一步在独立 kind target `31fa5459…` 完成 enrollment、agent
FRESH 和 deploy（Operation `2608a68f…`，2/2 succeeded）；旧 edge alias 已归档。生产 HA、
真实 Harbor TLS 单实例在线拉取已通过（Harbor HA/受信证书/edge 未认证）、NATS 多节点故障/长期读写、
生产 bootstrap secret 管理（lab 自动刷新已通过）、
外部 backing 与离线自治仍未认证；host/edge 已使用命名空间级 SA，target kubeconfig
支持热加载，NATS 单节点 leader 故障已复验）。

2026-11-13 新增：[`三台云主机 HNB 0.1.9 × HLVM 真机（partial）`](reports/20261113-cloud-hnb-hlvm-real.md)
（1 CP+2 worker 原地扩为 3 CP+worker；kube-vip 私网 VIP；HNB Minimal 18 Running；
宿主目标 enrollment gen1 FRESH 3 节点；PG/NATS/Agent/App PVC 全部落在 HLVM `hlvm-b`；
app deploy/upgrade/delete 后 PVC 保留、reader 读回 marker；第二个 binding Ready（execution/external/volume/FRESH）；Portal SPA 验证 host-cluster 与 delivery Ready/删除预览；含 166 PodCIDR/CNI 修复与 VIP route-manager 故障切换记录；
HNB HA、VIP 自动切换、独立目标、Gateway/离线未完成）。

2026-11-12 新增：[`Agent 自动 re-enrollment 真机（独立目标）`](reports/20261112-s2-agent-reenrollment-live.md)
（0.1.5：轮换 secret 后撤销并断连，in-process `re-enrolled session generation 4`、Pod 重启 0、
observer source-reset gen4/rev1；未轮换 fail-closed；新 enrollment 恢复 gen5；目标未重复。
发现：分体 tunnel-server 撤销不立即断连、observer token 在撤销后到到期前仍有效）。

2026-11-12 新增：[`S2 Portal 0.1.8 真实 UI（partial）`](reports/20261112-s2-portal-0.1.8-partial.md)
（Playwright 无 mock 登录 admin；集群列表/详情显示独立目标运行中 v1.36.4/1 节点；
候选 DB 未 seed `/application/delivery`，lab SQL 补路由后状态/删除预览接通；S3 全旅程仍 blocked）。

2026-11-12 新增：[`S4 5.1 物料一致性（partial）`](reports/20261112-s4-5.1-material-consistency.md)
（锁/Chart/CLI digest 一致；19/19 运行镜像 manifestDigest、321/321 迁移 checksum 一致；
k8s 1.36.4 vs kind 1.36.1、Portal 0.1.1、cluster-agent 0.1.5 未入 0.1.8 锁仍未闭环）。

2026-11-12 新增：[`S3 真实应用旅程（0.1.9 独立目标，partial）`](reports/20261112-s3-live-0.1.9-journey.md)
（deploy+Service+PVC、外部 HTTP 200、v1→v2 数据保留、坏 digest 升级失败保留旧 Pod、
审批 rollback、审批 delete 保留 PVC 并由 reader 复读 marker；binding Deleted/UID/gen5；
Portal 状态/预览一致；未装 Gateway、UI 未执行动作、readiness not_run reason 语义待修）。

2026-11-12 新增：[`S4 0.1.9 候选与原地升级（partial）`](reports/20261112-s4-0.1.9-upgrade.md)
（lock `efab6188…`、Chart `73c33215…`、cluster-agent 0.1.5；原地升级 run `085e7cbd…` succeeded、
19 Running、目标 FRESH gen5、binding 保留；未做受控中断/失败回滚/干净安装）。

2026-11-12 新增：[`S2 断连/重连（0.1.2 独立目标）`](reports/20261112-s2-disconnect-reconnect.md)
（420s 停机在 300s 转 STALE、revision 冻结；旧 session 重启需新 enrollment；手动 re-enrollment 后恢复
FRESH；cluster-agent 0.1.3 修复 observer generation 来源后读模型 gen3/rev2（source-reset）；自动 renewal 待补证）。

2026-11-12 新增：[`S3 Gateway/HTTPRoute/provider-managed Service（0.1.2 独立目标）`](reports/20261112-s3-0.1.2-gateway-service.md)
（GatewayClass Accepted、Gateway Programmed；HTTPRoute Accepted/ResolvedRefs；经 Traefik NodePort 外部 GET/PUT 成功；
provider service.deploy/delete 与 httproute.delete 通过；删除后外部 404）。

2026-11-12 新增：[`S3 黄金路径（0.1.2 独立目标）`](reports/20261112-s3-0.1.2-golden-path.md)
（外部 PUT/GET 与容器读同一 marker；卷 sha256 一致；readiness external/volume/FRESH/execution 全通过；
升级/失败升级/rollback/delete 保留 PVC 并由 reader 复读；入口为 NodePort，Gateway 未安装）。

2026-11-12 新增：[`S3 应用全动作（0.1.2 独立目标）`](reports/20261112-s3-0.1.2-independent-target.md)
（deploy/upgrade/失败升级/rollback/delete 经真实 Operation 跑通；rollback/delete 需审批；
readiness 自动关联 FRESH/execution=succeeded/external=volume=not_run；外部入口与卷探针未验证）。

2026-11-12 新增：[`S2 独立目标 import/Agent/FRESH（0.1.2 双 kind）`](reports/20261112-s2-0.1.2-independent-target.md)
（正式 RuntimeIntent import succeeded、同键重放 replayed=true；目标 ACTIVE/HEALTHY/CONNECTED/FRESH，
nodeCount=1；断连重连、跨租户与 S3 全旅程仍未重跑）。

2026-11-12 新增：[`S4/S0 收口支持矩阵`](reports/20261112-s4-final-support-matrix.md)
（0.1.8 自动化干净安装/19-19/conformance；HA/离线/target re-enroll/Portal 仍 partial/blocked）。

2026-11-12 新增：[`Agent 自动 re-enrollment`](reports/20261112-agent-auto-reenrollment.md)
（轮换 enrollment secret → ForceReenroll + observer generation 重启；未轮换 fail-closed；单测；真机结果见上方 live 报告）。

2026-11-12 新增：[`安装器自动化（0.1.8）`](reports/20261112-installer-automation.md)
（自动 PG 转发/DSN 重写、迁移前暂停 apiserver、空 users 基线清理、conformance-trust/agent-token、kind Harbor 脚本；升级 run `28f9ad95…` 成功、无宿主 5432；新锁 `d971a496…`；未重跑全新集群）。

2026-11-12 新增：[`S4 候选 0.1.8 干净安装`](reports/20261112-s4-candidate-0.1.8-clean-install.md)
（run `ff28d1fe…` 四阶段全绿、19 Running、admin 200、136 表；需手工 Harbor 8443/PG 转发/清 users 基线/conformance-trust+agent-token；provider conformance 已重注册至 2026-11-16）。

2026-11-12 新增：[`S4 候选 0.1.8 binding API 原地验证`](reports/20261112-s4-candidate-0.1.8-binding.md)
（lock `3e5f8930…`、chart `e04ffea9…`；apiserver/worker 0.1.8；create 201→Deploying/UID→Ready→Deleted；外部 200→404；tenant B 403；未干净安装/重签）。

2026-11-12 新增：[`应用 binding 创建 API 与 Operation 回写`](reports/20261112-binding-create-writeback.md)
（`POST /api/v1/application-deliveries` 服务端 revision/默认值，409/400；worker 回写 status/UID/水位；readiness→Ready；PG16 集成通过；0.1.8 真实 HTTP 待验）。

2026-11-12 新增：[`S2 3.5 跨租户隔离 0.1.7 复验`](reports/20261112-s2-3.5-cross-tenant-0.1.7.md)
（`tenant-b-lab` 只读；B clusters/deliveries 空、target/readiness 404、action 403；A 200；交错 20 轮 0 失败；身份仍 lab SQL）。

2026-11-12 新增：[`S4 候选 0.1.7 锁与原地验证`](reports/20261112-s4-candidate-0.1.7-lock.md)
（lock `429fddc2…`、chart `68438eac…`；apiserver/worker 0.1.7、provider 0.1.4、agent 0.1.3；
原地 install `3fbd9314…`、19 Running；target gen4 FRESH；deploy/delete 3/3、外部 200→404；未干净安装/重签）。

2026-11-12 新增：[`Worker DAG dependsOn 派发修复`](reports/20261112-worker-dag-dispatch-fix.md)
（worker 0.1.7 在步骤成功后派发依赖步骤；store 集成测试 + live deploy/delete 3/3；外部 200→404；
apiserver 0.1.7 恢复 dependsOn；未入 release lock）。

2026-11-12 新增：[`S3 应用 action 自动创建 Service/HTTPRoute（0.1.6）`](reports/20261112-s3-app-action-service-route.md)
（deploy 3/3 创建 Deployment+Service+HTTPRoute，外部 GET 200；delete 审批后 3/3 删除，外部 404；
apiserver 0.1.6 未入 lock，binding 仍 lab SQL）。

2026-11-12 新增：[`S4 候选 0.1.4：provider httproute.deploy 验证`](reports/20261112-s4-candidate-0.1.4-httproute.md)
（lock `1bdc79af…`、chart `3f177758…`、provider 0.1.4 `9ae851b3…`；service.deploy/httproute.deploy 创建入口，
经 Traefik 外部 GET 成功，删除后 404；未干净安装/重签）。

2026-11-12 新增：[`S4 候选 0.1.3 锁与 cluster-agent generation 修复`](reports/20261112-s4-candidate-0.1.3-lock.md)
（lock `bb298964…`、chart `a89446cf…`、cluster-agent 0.1.3 `ff5593fd…`；session generation 修复验证 gen3/rev2；
原地更新 run `94e8e2a2…` succeeded、19 Running；0.1.3 干净安装与 conformance 重签未做）。

2026-11-12 新增：[`S4 候选包 0.1.2 kind 重建与修复复验`](reports/20261112-s4-candidate-0.1.2-kind-rebuild.md)
（0.1.2 Chart/apiserver 重建；executor RBAC/SA、无隐式 demo-secret、provider deploy/delete 验证通过；
迁移抢跑、namespace 改写、身份接线等仍为手工，登记 partial；S2/S3 全旅程未重跑）。

2026-11-08 新增：[`S4 候选包 0.1.1 干净 kind 独立安装验收`](reports/20261108-s4-candidate-0.1.1-kind-install.md)
（install run `2fb558ed0c9b6e5410a5709827c161a0` succeeded、19/19 冒烟、conformance 六类全 PASS + Ed25519 信任链、
lifecycle provider 注册 production_ready、post-install 接线完成；S3 实机 E2E deploy/delete Operation 均 succeeded、
readiness verification 自动关联实机证据成立；新登记 10 项安装缺口含 admin 种子绑定剥离 approve 的代码 bug，已修复）。

2026-10-27 新增：[`S4 干净环境独立安装（kind / Minimal / existing）`](reports/20261027-s4-clean-kind-install.md)
（ReleaseLock 候选生成、锁内渲染 fail-closed、install run `35e92df2139d40765314d4e1cb1027dc` succeeded、
19/19 Ready、登录/集群 API/主机集群 agent 隧道心跳冒烟通过、resume 幂等拒绝二次进入；
已登记 6 项已知缺口，S4 5.10 前必须闭环）。

2026-11-08 新增：[`S2/S3 复验（实况 + 代码级再验证）`](reports/20261108-s2-s3-reverify.md)
（S2：import/幂等重放/agent enrollment/观测 FRESH 实机通过（2026-10-28，环境已销毁）；
S3：readiness verification 自动关联 Operation 终态、Service/HTTPRoute 删除走 Provider 的代码修复，
Provider 单测 9 用例 + 真实 PG 107 迁移集成测试通过；实机 E2E 并入下次 S4 候选冒烟）。

2026-10-18 新增：[`S3 4.4 PVC 与 Secret 挂载（实现完成，真实环境阻塞）`](reports/20261018-s3-4.4-pvc-secret-mounts.md)
（`pvc.deploy`、真实 TopoLVM Bound、Redis PVC/Secret 挂载、marker 读写、
Secret 不回显、删除工作负载后 PVC 保留；最小 RBAC 已验证）。

2026-10-18 新增：[`S3 4.3 类型化 Service/工作负载动作`](reports/20261018-s3-4.3-service-workload-actions.md)
（`service.deploy`、工作负载归属、幂等/CAS/fencing、无部分创建；最小目标 RBAC
allow/deny 已验证；真实 Provider HTTP 执行留 4.12）。

2026-10-18 新增：[`S3 4.2 应用组合规划与能力预检`](reports/20261018-s3-4.2-composition-planning.md)
（严格 Schema、依赖排序、Namespace/SecretReference/配额/固定快照预检；PVC/Ingress
能力缺失和未知 Manifest 均正确拒绝；仅计划不执行）。

2026-10-18 新增：[`S3 4.1 应用交付绑定迁移与查询`](reports/20261018-s3-4.1-application-delivery-bindings.md)
（106 增量迁移、tenant 过滤、最新 revision、UID/PVC/入口/Operation/观测水位；
临时测试行已清理；应用写入仍属 4.3–4.5）。

2026-10-18 新增：[`S2 断连恢复、source-reset 与 Portal/CLI`](reports/20261018-s2-reconnect-portal-cli.md)
（Agent 停机 373s 后 STALE 保留旧状态；新 enrollment generation 5、PVC state 触发
source-reset、恢复 FRESH 且无重复目标；Portal/CLI 同一目标列表一致；3.5 仍 partial）。

2026-10-18 新增：[`S2 独立目标 import 与 Agent 观测`](reports/20261018-s2-import-agent-observation.md)
（正式 API import、幂等重放、enrollment/session/tunnel、2 节点与 FRESH 观测；修复
tunnel session 校验、tenant bypass、freshness/capability 投影；因 source-reset/序列
持久化缺口保留 partial，3.4/3.5 未完成）。

2026-10-18 新增：[`Observer 会话绑定与 Provider 接线`](reports/20261018-observer-session-binding.md)
（observer token 绑定 session tenant/target/generation、exchange/renew 轮换、
Agent 私有文件写入；Provider/worker 已接线；conformance 证据缺失使 import 保持 blocked）。

2026-10-18 新增：[`管理面当前源码部署与真实登录`](reports/20261018-management-deployment.md)
（13 个 digest 固定镜像、三平面迁移 104、10 工作负载 Ready、真实 admin 登录及鉴权读取；
修复 Go 1.26 服务身份撤销路由注册 panic；不含独立目标 import、Agent、S3 或 HA）。

2026-10-18 新增：[`S0 1.3 三主机独立集群 / CSI / Gateway 基线`](reports/20261018-s2-s3-lab-infrastructure.md)
（两个独立 K3s 集群、TopolVM、Gateway/TLS、真实卷读写/Pod 重建/worker 重启；
另修复续期客户端真实响应兼容性并补 worker Chart 接线；尚未部署新 HNB，不含 S2/S3 产品验收）。

2026-10-17 新增：[`hnbctl 零配置卸载与 -all/-data 全清`](reports/20261017-hnbctl-auto-uninstall.md)
（auto-detect、`-all` 删 TopoLVM/SC/CSIDriver/CRD、`-data` 删 PVC/PV/LV/Secret/namespace；
云主机全清后仅保留 K3s 系统组件）。

2026-10-17 新增：[`hnbctl 实际卸载执行器`](reports/20261017-hnbctl-uninstall-execute.md)
（`uninstall --execute --yes` 真删 HNB 工作负载/RBAC；PVC/Secret/Namespace/
StorageClass/TopoLVM 保留；不含数据删除、TopoLVM 删除或重装）。

2026-10-17 新增：[`S2 3.2 观测 watermark/乱序隔离`](reports/20261017-s2-observation-watermark.md)
（observationGeneration/Revision/Source、重复/缺口/旧 generation/跨租户/跨目标；
真实 PostgreSQL projector 测试；不含独立集群 Agent E2E）。

2026-10-17 新增：[`S2 3.1 import 受理/可用分离`](reports/20261017-s2-import-acceptance.md)
（ClusterAcceptance、REGISTERING+pending 不可用、观测后 ACTIVE+FRESH 才可用；
真实 PostgreSQL 查询测试；不含独立集群 import/真实 Agent handoff/3.2 乱序）。

2026-10-17 新增：[`S0 1.2 Portal/API/CLI 边界`](reports/20261017-s0-portal-api-boundary.md)
（同仓 Portal、维护者/版本/构建/测试入口、`@hnb/api-client` 边界与静态守卫；
不含 Playwright E2E、Portal 镜像部署或 S2/S3 UI 验收）。

2026-10-17 新增：[`S1 服务身份生命周期`](reports/20261017-service-identity-lifecycle.md)
（受限 issue/renew/revoke、原子消费/撤销、actor/service subject 审计；本地 unit/竞态 +
独立 PostgreSQL 16.15 集成；不含真实部署、HA 或 5s/60s 撤销时延认证）。
同日新增：[`2.4 worker 按租户续期 + 2.5 Agent 单次入网`](reports/20261017-agent-enrollment-and-worker-identity.md)
（per-tenant binding、无 tokenFile 回退、create/exchange/replay/撤销/跨租户/跨目标；
不含 Agent 二进制接线、生产 rollout、HA 或真实跨 TTL 演练）。
同日新增：[`2.6 Agent 会话轮换 + 2.7 撤销关闭持久连接`](reports/20261017-agent-session-rotation-revocation.md)
（session/generation、50% TTL 轮换、精确 tenant/target 关闭、撤销后停止重连；
不含 5s/60s 实测、身份服务故障演练或 HA）。
同日新增：[`2.8 真实身份演练`](reports/20261017-identity-drill.md)
（本地真实 HTTP/WebSocket/PostgreSQL 链路：跨 >2 TTL、Agent 重启恢复、撤销关闭 3.95ms；
不含生产 5min soak、云主机/HA、真实断网或 60s 多连接传播测量）。

2026-10-15 新增：[`Ubuntu 26.04 OS 适配与 19 工作负载部署复验`](reports/20261015-ubuntu2604-adaptation.md)。
`hnbctl os inspect` 已在真机验证；现有 K3s 路线上完成工作负载滚动恢复，
PG 2Gi/NATS 1Gi 的 TopoLVM 卷与三平面迁移 ledger 保留。该结果不提升 kubeadm
bootstrap、HA、离线或完整发布资格。命令说明见
[`hnbctl 稳定接口`](../deployment/hnbctl-interface.md)。

最近云主机测试：[`106.75.34.133：hnbctl 与依赖层真机测试`](reports/20261013-ubuntu-startup-host-test.md)、
[`Startup 组合部署与真机复验`](reports/20261013-startup-composition-deploy.md)、
[`凭据、启动可靠性与锁定渲染`](reports/20261013-startup-priority-optimization.md)、
[`2C4G 负载与容量实测`](reports/20261013-startup-capacity-under-load.md)、
[`Runtime 前置验证`](reports/20261013-startup-runtime-preflight.md)、
[`Provider conformance 登记`](reports/20261013-conformance-registration-and-operation.md)、
[`真实 Import Operation`](reports/20261013-runtime-import-operation.md)、
[`孤立步骤重驱动闭环`](reports/20261014-redrive-real-host-verification.md)。
CLI 冒烟/拒绝路径、verify 修复复测、数据库/JetStream 重启恢复、依赖故障与整机重启、
并发负载下的延迟/资源实测分别留存证据；完整 Startup 平台安装、Minimal 档位、
真实 Agent 纳管、HA 与离线仍 blocked，不从这些测试提升平台资格。

本地交付工具增量：[`prepare 镜像源、失败摘要与真实下载`](reports/20261014-prepare-download-verification.md)。
已验证显式镜像源映射、失败/取消后的部分结果与恢复，以及真实 OCI 冷下载/热缓存；
4.2 的节点 preload 仍依赖 4.4 授权，未提升为云主机或完整平台验收。

2026-10-14 已恢复评估主机 `106.75.34.133` 访问：本地代理隧道曾接管 SSH 路由，
绕开隧道后完成重驱动真机验证；具体时间及范围见该报告。

## 验收索引（OS × 拓扑 × 档位）

下表只列**有留存报告的真实环境**。没有报告的组合一律不列，并在下方"未验收组合"
显式说明，避免从其他组合推导。`partial` 表示已产出可复核证据但结论不足以支撑
对应结论；`blocked` 表示目标未达成且不得隐藏缺环。

| OS | 拓扑 / 环境 | 档位 | 状态 | 证据 |
| --- | --- | --- | --- | --- |
| Ubuntu 26.04 | 既有单节点 K3s v1.36.5+k3s1，4 vCPU/7680Mi，TopoLVM loop VG | OS 适配、完整 Minimal 19 工作负载滚动恢复 | passed（限定范围） | `20261015-ubuntu2604-adaptation.md` / `20261015-ubuntu2604-result.json` |
| Ubuntu 24.04 | 既有单节点 K3s v1.36.5+k3s1，2 vCPU/3914Mi | Startup 部署 | passed | `20261013-startup-composition-deploy.md` |
| Ubuntu 24.04 | 同上 | Startup 依赖可靠性（探针/中断/重启） | passed | `20261013-startup-priority-optimization.md` |
| Ubuntu 24.04 | 同上 | Startup 读负载容量 | **partial** | `20261013-startup-capacity-under-load.md`（含 limitations） |
| Ubuntu 24.04 | 同上 | Runtime 前置（12 工作负载、凭据登记） | partial | `20261013-startup-runtime-preflight.md` |
| Ubuntu 24.04 | 同上 + 隔离 SQL fixtures | provider conformance 登记 | partial | `20261013-conformance-registration-and-operation.md` |
| Ubuntu 24.04 | 同上（导入评估集群自身） | 真实 Import Operation | partial | `20261013-runtime-import-operation.md` |
| Ubuntu 24.04 | 同上，丢失请求与重复投递注入 | worker 孤立步骤重驱动 | passed | `20261014-redrive-real-host-verification.md` |
| Ubuntu 24.04 | hnbctl CLI 与依赖层（在线源安装） | 依赖/CLI 真机 | passed | `20261013-ubuntu-startup-host-test.md` |
| Ubuntu 24.04 | PostgreSQL 16.15 / NATS 2.10.7 | 依赖重启与备份恢复 | passed | `20261012-ubuntu-dependency-drill.*` |
| Rocky Linux 10.1 | 两台云主机，SSH+kubeadm 单控制面，kernel 6.12/containerd 2.2.7 | Kubernetes 创建 | passed | `registry.kubernetes_ssh_create` |
| Ubuntu 24.04 | 三台云主机，kubeadm 3 CP+worker，etcd 3，kube-vip | HNB 0.1.10 LiteHA / in-cluster-ha（CNPG + JetStream） | passed（lab） | `20261113-incluster-ha-failover.md` |
| Ubuntu 24.04 | 同上 + Traefik 3.7.18 / Gateway API 1.6.3 | Portal 公网入口、HNB HTTPRoute | passed（lab，self-signed/默认 TLS） | `20261113-gateway-portal-hlvm-closure.md` |
| Ubuntu 24.04 | 同上 + HLVM v0.1.0-preview.5 | vdc collector / metrics | passed（lab，virtio 无 SMART） | `20261113-gateway-portal-hlvm-closure.md` |
| Ubuntu 24.04 + WSL kind | HNB 0.1.10 + 独立 kind 目标 | Import / Agent / FRESH | passed（lab，reverse SSH/socat；tunnel 重连） | `20261113-independent-target-0.1.10.md` |
| — | 同上 | 离线 bundle / 外部 backing | **blocked** | 无报告 |

**未验收组合（不得由上表推导）**

- Rocky Linux 10.1 的 Startup 组合、Minimal 档位、依赖恢复与容量：均无报告。
- Ubuntu 24.04 的 Minimal 档位完整 E2E、冷缓存 bootstrap、节点重启持久化、离线。
- 生产 HA / 跨 AZ / 容量 / RTO-RPO 结论；lab LiteHA 证据不得提升为生产认证。
- 完整安装执行路径（`hnbctl install` 实际资源执行）：render 已完成，install 未接通。
- 节点增加（node add）与平台升级的服务端契约与执行路由。
- 服务凭据真实部署闭环：apiserver 已提供受限 issue/renew/revoke、持久化撤销与
  actor/service subject 审计，但 operation-worker/Provider 的按租户 factory、部署引导
  和真实跨 TTL 演练尚未完成；历史真机结果仍依赖"签发后 8 秒内提交"，不能据此声明
  自动续期已上线。

**跨主机/跨进程未验证项**

- `hnbctl` 运行存储的跨进程与掉电 durability（尚未验证）。



唯一配置键为 `platform_settings.resource.cluster.kubernetesVersions`。
默认目录为空；仅通过真实创建验收且留存报告后才加入精确 patch 版本。
每项必须包含 `code`、`integrationTestStatus: passed`、`integrationReport`。
`integrationReport` 应指向包含 registry 中 report_fields 的不可变验收报告。
离线就绪另外要求 `bundleDigest: sha256:<64 hex>` 和 `offlineReport`。
布尔值只作为声明，不能取代报告/Bundle 校验；目录编辑应仅授权发布管理员。
当前字段引用门禁不是密码学验证报告真实性，CI 签名校验与证据存储仍待交付。

## 集群创建路线

当前可继续验收的路线为 **SSH + kubeadm 单控制面**，不得标为 CAPI 已实现。
管理集群/CAPI 是独立生命周期 owner；在真正的 CRD/controller/BOM 交付前，
禁止将其挂到 SSH 装机后作为“接管”步骤。
SSH success 必须经过 API readyz、精确节点数量、所有节点 Ready、所选 CNI 与
CoreDNS rollout 检查，才允许保存 kubeconfig 与返回 provisioned=true。
当前有真实报告的 CNI 路线为 Cilium 1.20.1：Rocky Linux 10.1 双节点和 Ubuntu
24.04 单控制面，具体环境/缓存/网络范围见 `registry.yaml` 的 `os_matrix` 和报告。
默认 Flannel 路线尚无保留的真实验收报告；HA、完全离线、证书轮换仍是未验收能力。
root 登录直接执行；非 root 用户必须预先具备免密 sudo，provider 使用 `sudo -n`
执行脚本。Cilium 路线须预置 Helm CLI。

验收须用独立目标，不得修改现有业务集群或复用部分失败的节点当作通过证据。
需记录 OS/架构、Kubernetes、kubeadm、containerd、CNI 精确版本和制品摘要。
网络代理由节点管理员配置，脚本不全局清空代理、不自动关闭宿主机 swap。
已安装 kubeadm 必须与目录中的精确 patch 版本一致，不匹配直接失败。
真实验收成功前，生产目录不启用任何版本。
