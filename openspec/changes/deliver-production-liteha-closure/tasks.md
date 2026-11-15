# Tasks: deliver-production-liteha-closure

执行顺序：P0 → P1 → P2 → P3 → P4 → P5。每个任务必须有可复现证据；未满足环境或外部评审时保持 `blocked`，不得以 lab/fixture/联网结果替代。

## 0. P0 冻结与基线（W1–3）

- [x] 0.1 冻结生产范围、首个档位、backing、离线、3 AZ、控制台四域和精简团队模型；写入 proposal/design。
- [ ] 0.2 批准 SLO/RTO/RPO、维护窗口、业务持续探针、支持边界和 GA 门；记录批准人和日期。
- [ ] 0.3 完成 3 AZ、Harbor HA、离线 artifact 仓库、受信 DNS/CA、3×4GB 边缘的容量与环境清单。
- [ ] 0.4 冻结 LiteHA 支持矩阵：Ubuntu 24.04/amd64、Kubernetes 1.36.x、CNPG、JetStream、Cilium 1.20.x、Traefik/Gateway API、HLVM/TopoLVM。
- [ ] 0.5 建立生产 backlog 映射：本 change 与 `deliver-lightweight-platform-product-loop`、`in-cluster-ha-backings`、`standardize-hnb-deployment-toolkit` 的任务对应关系。
- [ ] 0.6 移除/封存 lab-only 路径清单：admin Secret 轮询、DB seed、reverse SSH/socat、单实例 Harbor、`skip_verify`、root agent、2C/2GB 边缘。
- [ ] 0.7 提交威胁模型、数据分类、密钥/证书生命周期和备份恢复范围；外部安全评审列入预算。
- [ ] 0.8 运行现有基线测试并记录未提交/未合并工作，冻结生产候选分支。
- [x] 0.9 提供只读 LiteHA 生产预检脚本并记录首个阻塞结果；预检通过不等于 HA/DR/离线认证。
  - 2026-11-14：`scripts/production/preflight-liteha.sh` + `docs/acceptance/reports/20261114-production-liteha-preflight.md`。lab 结果 BLOCKED：0 worker、1 zone、无默认 StorageClass、无 GatewayClass、Harbor 单端点、无 air-gap bundle、存在 lab bootstrap refresher；alert-manager 1/1 通过。

## 1. P1 发布、身份与离线（W4–9）

- [ ] 1.1 生成正式 LiteHA + in-cluster-ha + air-gap release lock、Chart/CLI/镜像 digest、迁移 checksum、SBOM 和离线 bundle。
  - 2026-11-14 partial：新增 `scripts/production/build-airgap-bundle.sh` 和 `make production-airgap-bundle`，封装 prepare→bundle prepare→verify→archive 并校验 manifest 存在；正式 lock/bundle/SBOM 仍待生成。
  - 2026-11-14 partial（材料）：源构建 hnbctl 准备出 443 个 artifacts / 406,961,977 bytes；发现并修复 prepare 对多 owner 同名迁移的路径解析（`owner/name` + traversal 拒绝，测试通过）。lab 0.1.10 锁仍缺 OS package indexes、pause sandbox、SBOM，`bundle prepare` 现会逐项列出缺失；另已用 Ubuntu 24.04-only candidate lock 完成 117 包 index、pause 3.10、bundle prepare/verify/import（complete=true，offlineInstallCertified=false），Rocky/SBOM/禁公网安装仍待闭；见 `docs/acceptance/reports/20261114-production-airgap-material-attempt.md`。
- [ ] 1.2 在禁公网环境执行 bundle verify/import、冷安装、登录和最小应用探针；记录无公网 fallback。
  - 2026-11-14 partial：新增 offline preflight 本地 bundle 校验、`artifacts.imageRegistry` 渲染重写、`install --functional-test` 非生产执行门；已用真实 LiteHA Chart/Ubuntu bundle 渲染验证：22 个镜像引用/20 个唯一镜像全部指向内网 Harbor base，无源/公网 registry；offline preflight 的 `artifacts.offline-closure` pass。已在 kind 上完成 clean functional install：20 个镜像复制到 `hnb-offline`、19/19 Pod Running、迁移 108/107/107、Portal/API 登录 200；修复迁移前 service endpoint readiness 竞态。已完成 synthetic same-profile functional upgrade（run `716e85d2…`、19/19、迁移账本不变、Portal/API 200；`functionalTest=true`）。已完成 reversible functional rollback（run `61579a47…`、19/19、迁移账本不变、Portal/API 200；`rollback=true`、`productionAuthorized=false`）。已完成 PostgreSQL-only functional restore（三平面 `pg_restore`、目标 cluster UID 校验、临时 tenant 恢复后消失、19/19 Running、Portal/API 200）。已完成 Ubuntu 24.04 `.deb` 离线闭包验证：117 包在 `ubuntu:24.04` + `--network none` 中 `dpkg -i` 全成功、`dpkg --audit` 干净、kubeadm/kubelet/kubectl 1.36.6/containerd 2.2.1/crictl 1.36.0 可执行。已完成宿主 OUTPUT 公网阻断下 clean functional install（run `03e665bf…`、19/19、镜像全部 `hnb-offline`、Portal/API 200、迁移 108/107/107）。已完成宿主 OUTPUT + Pod FORWARD IPv4 公网阻断下 clean functional install（run `22a7bf57…`、19/19、镜像全 `hnb-offline`、Portal/API 200）。已完成独立 `registry:2` 功能安装：20 镜像按 digest 复制、源 Harbor 与公网 host/pod 阻断、本地 registry 放行；run `9d6ab44a…` 四阶段 succeeded、19/19 Running、镜像全本地、Portal/API 200。已完成 full functional restore：三平面 PG + JetStream file-store + 17 个 Secrets；临时 tenant 消失、被改坏的 agent token 恢复原 hash、19/19 Running、Portal/API 200。已完成受控 PostgreSQL RTO/RPO 功能演练（RTO=33s、RPO=24s、预算 10m、两者 verified；19/19、Portal/API 200）。已完成私有 Harbor TLS/auth 功能安装：private project、pull-only robot、匿名 pull UNAUTHORIZED、`imagePullSecret` 注入所有工作负载，run `d35c4351…` 19/19、Portal/API 200。已完成 Harbor trusted TLS + authenticated pull：服务器证书 SAN 含 `172.20.0.3`、kind node 改用 CA 且移除 `skip_verify`、private project + pull secret kubelet pull 644ms。已完成 Harbor 复制到独立 registry：manual policy execution 23 `Succeed` 20/20，`hnb-replicated/*` 20 个 manifest 均按 lock digest 可解析。已完成复制 registry 故障切换安装：源 Harbor 与公网 host/pod 阻断，从 `hnb-replicated` 安装 run `86622984…` 四阶段 succeeded、19/19、迁移 108/107/107、Portal/API 200。仍未验证 IPv6 egress、Harbor endpoint HA/独立故障域、证书与 robot 轮换、真实 Ubuntu 主机/systemd/kubeadm init、外部 KMS/HSM、生产 SLO。
- [ ] 1.3 建立受信 Harbor HA（2+ 实例、外部 PG/Redis/S3 或复制 backing）、CA、DNS、robot 凭据和镜像 GC/引用保护。
- [ ] 1.4 移除生产包中的 `skip_verify`、public project、WSL 隧道、lab mirror hosts/no_proxy；edge 使用同一受信 CA。
- [ ] 1.5 将 tenant onboarding 产品化：创建 tenant + 默认 workspace，禁止新租户依赖手工 SQL；支持初始管理员/成员绑定或明确后续步骤。
  - 2026-11-14 partial：`SQLRepository.CreateTenant` 已在同一事务创建 tenant + 默认 workspace，并有成功/回滚单测；初始管理员/成员绑定和 Harbo robot/identity 仍待补。
- [ ] 1.6 将 provider bootstrap 改为外部 Secret/KMS 或受控轮换，移除 admin Secret 轮询刷新和静态 24h token 依赖。
- [ ] 1.7 Agent enrollment/re-enrollment 使用生产 TLS、非 root staging、撤销传播上限和旧 generation fencing。
- [ ] 1.8 为 import、**node-add**、upgrade、unmanage、deploy/delete/service/httproute、storage/network 动作登记未过期的 conformance，绑定实际镜像摘要。
- [ ] 1.9 非实现者仅凭正式离线包/runbook 完成首次安装；记录耗时、人工步骤和偏差。

## 2. P2 控制台四域生命周期（W10–17）

- [ ] 2.1 节点：Portal 支持 add/join、cordon/drain、remove/replace、OS/K8s 升级；复用 typed Intent/Operation，不重复 init。
  - 2026-11-14 partial：新增 `AddNodeDrawer` + `buildAddNodesIntent`，Portal 可注册 SSH SecretReference、提交 `AddNodesRuntimeTarget` 并跟踪 Operation；node-add conformance/matrix 仍为 UNSUPPORTED，cordon/drain/remove/upgrade 未接入。
- [ ] 2.2 节点：补齐节点详情读数、磁盘/网卡/Pod 真实数据；移除 fixture 默认路径。
- [ ] 2.3 边缘：EdgeGroup、批量 enrollment/re-enrollment、断连重连、离线缓存和退役。
- [ ] 2.4 边缘：生产 tunnel/TLS、非 root、Karmada Pull 最小 RBAC，清除 hostNetwork/host-local forward 的 lab 依赖。
- [ ] 2.5 存储：真实 API 完成 StorageClass、PVC、扩容、快照、恢复、删除/保留；HLVM/TopoLVM 容量/健康/SMART 降级可观测。
  - 2026-11-14 partial：Portal 存储系统/服务表接入真实 `POST/DELETE /storage/backends|offerings`（If-Match + Idempotency-Key），新增从目标 Fresh StorageClass 观测导入 `ImportStorageClassBinding` 的绑定对话框，并提供带 If-Match 的重新同步（需要目标 expectedVersion）和解除绑定；PVC 扩容/快照/恢复/回收和 HLVM 降级仍待实现。PVC 扩容/快照/恢复/回收和 HLVM 降级仍待实现。
- [ ] 2.6 存储：Portal 从只读 inventory 升级为受控生命周期，禁止 fixture/mock E2E。
- [ ] 2.7 网络：实现 CNI 安装/升级、Gateway/HTTPRoute、NetworkPolicy、DNS/TLS 和入口诊断的真实 BFF/Provider 路径。
- [ ] 2.8 网络：Portal 启用真实网络页面；未实现动作返回 `UNSUPPORTED`，不显示 fixture 数据。
- [ ] 2.9 集群：创建/导入/升级/扩缩容/退役/删除保护完整覆盖；所有变更展示计划、审批、审计和回滚条件。
- [ ] 2.10 应用：四域动作与 tenant/workspace 隔离、权限交集、审计、Operation 详情和错误恢复一致。
- [ ] 2.11 Playwright 在真实后端执行节点/边缘/存储/网络/应用全链路，不使用 mock 作为发布证据。

## 3. P3 可观测性与运维（W15–20）

- [ ] 3.1 部署/接入 Prometheus、Alertmanager、Grafana 和日志后端；租户/目标标签不可伪造。
- [ ] 3.2 告警覆盖 Node NotReady、target STALE、PVC/磁盘、证书、CNI、Provider 错误、Outbox/JetStream 积压、PG/NATS/Harbor 故障。
- [ ] 3.3 Portal 告警中心支持确认/认领/静默/跳转；告警→资源→Operation→日志/指标→Runbook 可追。
- [ ] 3.4 发布 SLO dashboard、错误预算、容量和证书到期视图；后端不可用显示 Unknown，不伪造健康。
- [ ] 3.5 编写并演练安装、升级、回滚、节点替换、Harbor 故障、离线补包和整组恢复 Runbook。
- [ ] 3.6 脱敏 collect 覆盖身份续期、积压、依赖、观测水位；用凭据/私钥/客户数据负向 fixture 验证无泄漏。

## 4. P4 HA、DR 与 air-gap（W18–24）

- [ ] 4.1 在 3 AZ 执行 control-plane 单域故障、PG primary 切换、JetStream leader/节点故障、Harbor 实例故障，记录 RTO/RPO 和业务影响。
- [ ] 4.2 执行 etcd IO 争用和容量压力测试，回写 LiteHA 最小节点规格和告警阈值。
- [ ] 4.3 生成完整恢复集合 manifest：平台各 owning plane、PG/JetStream 水位、身份/撤销版本、制品摘要/字节、业务卷。
- [ ] 4.4 在隔离 3 AZ 环境整组恢复，验证引用、制品、消息幂等/fencing、撤销不回退、登录和外部应用读写。
- [ ] 4.5 执行离线升级、失败回滚、恢复和补包；记录维护窗口、持续业务探针和不可逆路径拒绝。
- [ ] 4.6 用批准阈值计算平台与业务 RTO/RPO；未达阈值时更新支持矩阵并保持生产 blocked。
- [ ] 4.7 验证受信 TLS/证书轮换、Harbor robot 轮换、agent/harbor 凭据撤销和过期 fail-closed。

## 5. P5 规模、安全与发布（W25–28）

- [ ] 5.1 运行冷安装、稳定空闲、读写/Operation 混合、多目标、断连重连和 72h 长稳；记录 CPU/RSS/磁盘/延迟/积压。
- [ ] 5.2 外部安全审计/渗透测试：租户隔离、TLS、Secret、RBAC、供应链、Harbor、agent、离线包。
- [ ] 5.3 复核 SBOM/CVE/镜像签名/ReleaseLock/Chart/CLI/迁移与运行身份一致。
  - 2026-11-14 partial：新增 `deploy/charts/hnb/.helmignore` 和 `scripts/production/check-release-hygiene.sh`，`hnb-0.1.10.tgz` 168 entries 无 `__pycache__`/`.pyc`/测试脚本/VCS 状态，archive sha256 `a3cbd3a1…`；SBOM/CVE/签名仍待复核。
- [ ] 5.4 独立 HA/DR 评审：3 AZ、备份恢复、Harbor HA、离线恢复和 SLO 证据。
- [ ] 5.5 非实现者复装并复验四域生命周期和业务探针；记录人工步骤和耗时。
- [ ] 5.6 更新支持矩阵、验收 registry 和未完成项；撤掉所有 lab-only/未实测生产声明。
- [ ] 5.7 GA 评审：仅对实测组合开放生产声明；任一 P0 门未关闭则保持生产候选。

## Exit Criteria

- 正式离线包在 3 AZ 禁公网环境冷安装、升级、回滚、恢复均通过。
- 节点、边缘、存储、网络四域控制台生命周期由真实 API 驱动，Playwright 无 mock。
- PG/NATS/etcd/Harbor 故障、单 AZ 故障、整组恢复达到批准 RTO/RPO。
- 受信 Harbor/TLS/robot/KMS、非 root agent、RBAC 负向和外部安全审计通过。
- 非实现者复装、支持矩阵、证据 registry 和 GA 评审完成；未实测项保持 blocked。
