# Tasks: close-production-lifecycle-gaps

执行顺序 G0 → G1 → G2 → G3/G4 → G5 → G6。每项完成时必须附正式证据或明确 blocker；`functional/lab/kind/fixture/synthetic` 结果不得标记为生产完成。任务编号后的 `[PLC-xxx]` 对应 `specs/production-lifecycle-closure/spec.md`。

**G0 执行状态（2026-11-15）：** 1.1–1.4、1.6 已完成；1.5 等待 SLO/审批；2.1–2.8 因当前环境不满足 3 AZ/3 worker/Harbor HA/默认 StorageClass/accepted GatewayClass 而保持 blocked。预检 5 failures，见 `docs/acceptance/reports/20261115-g0-preflight-recalibration.md`。

**G1 非环境任务（2026-11-15）：** 3.4、3.9 完成；3.2、3.3、3.5、3.6、3.7 已做 candidate/lab 级准备但仍需正式 lock/CVE/签名/GC/外部 KMS；3.1/3.8 仍 blocked。证据 `docs/acceptance/reports/20261115-g1-release-chart-hygiene.md`、`docs/acceptance/reports/20261115-g1-image-sboms.md`。

## 1. 闭环登记与基线（G0 前置）

- [x] 1.1 [PLC-001] 创建 `docs/acceptance/production-closure-register.yaml`，录入本 change 全部 Requirement、owner、gate、status、evidence、blockers。
  - 证据：`docs/acceptance/production-closure-register.yaml`（10 Requirements；8 partial、2 blocked、0 done）。
- [x] 1.2 [PLC-001] 实现/接入登记表校验脚本：ID 唯一、Requirement 存在、`done` 必须有 production evidence、`functional` 不得用于发布。
  - 证据：`scripts/production/check-production-closure-register.py`；`make production-closure-check` 通过。
- [x] 1.3 [PLC-001] 建立证据分级规则：lab / functional / production 的字段、目录、保留期和过期策略；绑定 release lock、镜像 digest、target UID、环境、命令、报告。
  - 证据：`docs/acceptance/production-evidence-grading.md`。
- [x] 1.4 [PLC-001] 为现有 2026-11-14 functional 证据逐项登记来源和限制，明确 `productionAuthorized=false`。
  - 证据：登记表 `evidence` 字段；现有报告均保留 functional/lab 限制。
- [ ] 1.5 [PLC-001] 冻结需要关闭的 SLO/RTO/RPO、维护窗口、业务探针、支持边界和 GA 门；记录批准人/日期。
  - 2026-11-15 blocked：草案 `docs/deployment/production-slo-rto-rpo.md` 已写，但审批人/日期、业务探针和外部评审批次未确认。
- [x] 1.6 [PLC-001] N/A 数据库迁移：本变更新增闭环登记/证据字段，不新增业务中间件；如后续动作需要 schema，单独补 migration + rollback。
  - 证据：登记表/证据分级为 Git 文档；未新增 DB/中间件。

## 2. G0 环境、拓扑与基础设施

- [ ] 2.1 [PLC-002] 提供/租用 3 个独立 AZ，记录 AZ 边界、网络延迟、故障域证明。
  - 2026-11-15 blocked：当前 3 个 control-plane 在 1 个 zone；无独立 AZ 资源。
- [ ] 2.2 [PLC-002] 部署 3 control-plane + ≥3 worker，校验 anti-affinity/topology spread 和实际分布。
  - 2026-11-15 blocked：3 control-plane 已存在，worker=0；未部署 worker。
  - 2026-11-27 code slice：新增 Fused-3 topology 选项（`HNB_TOPOLOGY=fused3`）和 `hnb.io/workload-host=true` 标签；preflight 对融合节点检查 control-plane+workload 标签、control-plane taint、3 failure domain；新增离线 fake-kubectl topology 测试脚本。仍缺真实 3 AZ/3 融合节点验收。
  - 2026-11-27 code slice：新增 HA3N topology 选项（`HNB_TOPOLOGY=ha3n`、`HNB_MIN_WORKERS=N`），统计 dedicated worker 与额外 workload-host 融合节点，支持 3+N 单集群预检；真实 N=2/3 加节点、节点/zone 故障和升级 E2E 未执行。
  - 2026-11-27 code slice：新增 `GET /api/v1/resources/clusters/{id}/topology/preflight`，从 node read model 计算 separated/Fused3/HA3N 的节点、worker、zone、OS/arch 检查；部署拓扑页增加 read-only预检面板。taint/quorum/live PG/NATS 仍标记 unknown。
  - 2026-11-27 code slice：新增 `cluster_topology_specs` migration 114、`GET/PUT /api/v1/resources/clusters/{id}/topology/spec`，支持 topology/minWorkers 草稿与乐观版本；部署拓扑页可保存草稿并展示版本。
  - 2026-11-27 code slice：新增 `GET /api/v1/resources/clusters/{id}/topology/plan`，基于草稿与节点 read model 返回 add-workers/label-fused 动作与 blockers；部署拓扑页接入 AddNodeDrawer 的 Add Workers 入口，提交后刷新节点/preflight/plan。仍未实现完整 topology apply、spec 与执行结果绑定。
- [ ] 2.3 [PLC-002] 部署 Harbor HA（2+ 实例 + 外部 PG/Redis/S3 或复制 backing），记录实例、backing、GC 和引用保护。
  - 2026-11-15 blocked：lab Harbor 单 endpoint；无 HA backing 或第二实例。
- [ ] 2.4 [PLC-002] 建立受信 CA/DNS，Harbor/edge/Portal 全部使用受信证书，移除 `skip_verify`。
  - 2026-11-15 partial：lab Harbor 已重签证书 SAN 含 `172.20.0.3`、CA 验证通过；受信 DNS/生产 CA 和所有 edge 未完成。
- [ ] 2.5 [PLC-002] 建立单一默认 StorageClass 和 accepted GatewayClass；记录 UID/provisioner/controller。
  - 2026-11-15 partial：`hlvm-b` 已设为默认 StorageClass（UID `36eef37a-cdea-4cea-9899-e7c6649296f7`，provisioner `topolvm.io`，WaitForFirstConsumer、allowVolumeExpansion=true）；`traefik` GatewayClass 已 accepted（UID `ef2f143b-dfd4-40ce-9773-f800306eb2e6`，controller `traefik.io/gateway-controller`）。preflight GatewayClass 检查已修正为 Go template 嵌套 condition。
- [ ] 2.6 [PLC-002] 提供 ≥3 台 4GB 边缘节点，统一 Ubuntu 24.04/amd64；记录 enrollment 前置。
  - 2026-11-15 blocked：未提供独立 edge 节点/资源。
- [ ] 2.7 [PLC-002] 生成容量/网络/存储/HA 预检清单，`preflight-liteha.sh` 零失败；保存报告。
  - 2026-11-15 blocked：预检 5 failures（0 worker、1 zone、Harbor 无可信 TLS/HA 输入、air-gap bundle 输入缺失、bootstrap refresher 仍部署）；默认 StorageClass 和 GatewayClass 已 PASS。证据 `docs/acceptance/reports/20261115-g0-preflight-recalibration.md`。
- [ ] 2.8 [PLC-002] 验证 3 AZ 故障域不是同区三主机：记录独立电源/网络/主机故障域证据。
  - 2026-11-15 blocked：当前只有 1 zone，无法产生独立故障域证据。

## 3. G1 正式发布、离线闭包与供应链

- [ ] 3.1 [PLC-003] 生成正式 LiteHA + in-cluster-ha + air-gap release lock，包含 Chart/CLI/镜像/迁移/OS 依赖 digest。
  - 2026-11-15 partial：clean chart 已重锁为 `release.lock-0.1.10-clean-candidate.yaml`，`hnbctl render` 成功（20 个唯一镜像）；并以 functional upgrade run `d8b68831…` 应用成功（19/19、迁移账本 108/107/107）。正式 Harbor HA/source、SBOM/签名和环境未就绪。
- [ ] 3.2 [PLC-003] 生成 SBOM、CVE 报告和镜像/Chart/CLI 签名；高危未豁免项阻断发布。
  - 2026-11-15 partial：20 个 candidate 镜像 Syft SPDX SBOM 已生成（manifest sha256 `7fe9b2…`）；clean Chart/candidate lock/SBOM 已用本地 RSA 签名并验签；grype CVE DB 下载失败，受信签名身份/来源仍 blocked。
- [ ] 3.3 [PLC-003] 生成正式离线 bundle，执行 prepare→verify→import→archive；记录缺失项为零和 digest。
  - 2026-11-15 partial：Ubuntu candidate bundle `bundle-922e67f2940d54a2` verify `complete=true`；非正式 release，`offlineInstallCertified=false`。
- [x] 3.4 [PLC-003] 为 OS package index、pause sandbox、迁移 checksum 建立可复现生成脚本和校验。
  - 证据：`scripts/production/index-ubuntu-debs.py`、candidate bundle verify、`docs/acceptance/reports/20261114-production-airgap-material-attempt.md`。
- [ ] 3.5 [PLC-003] 从生产包移除 `skip_verify`、public project、lab tunnel、root agent、公网 fallback。
  - 2026-11-15 partial：clean chart 通过 `.helmignore` 和 forbidden-marker scan；正式 bundle/source 尚未重锁。
- [ ] 3.6 [PLC-003] 实现 Harbor 证书/robot 凭据轮换、撤销和过期 fail-closed；记录最小权限。
  - 2026-11-15 partial：pull-only robot A→B、pull secret 更新、删除 A 后旧 secret `401 Unauthorized` 已验证；证书轮换仍手工，外部 Secret/KMS、自动过期检查和 agent 凭据轮换未完成。
- [ ] 3.7 [PLC-003] 验证 registry GC/引用保护不会删除在用 digest；记录前后扫描。
  - 2026-11-15 partial：20/20 lock digest 在 `hnb-replicated` 可解析（`scripts/production/verify-locked-image-refs.sh`）；已给 20 个 digest 打 `lock-0.1.10` 标签，但 `registry garbage-collect --delete-untagged` 在 `hnb/alert-manager` 标记阶段失败，GC 中止；post-attempt 扫描仍 missing=0，但无成功 post-GC 证明。
- [ ] 3.8 [PLC-003] 将正式离线包在禁公网环境执行 verify/import；记录环境条件、无公网 fallback 和结果。
- [x] 3.9 [PLC-003] N/A 新数据库：复用 PostgreSQL Operation Store/Alert Store；如引入外部 KMS/HSM，单独评审安装、升级、备份、恢复、卸载。
  - 证据：本 change 未新增 DB/中间件；KMS/HSM 仍为 G6 blocker。

## 4. G2 集群安装、升级、回滚、恢复

- [ ] 4.1 [PLC-004] 在真实 Ubuntu 24.04/amd64/3 AZ 上使用正式离线包执行首次安装；记录耗时和人工步骤。
- [ ] 4.2 [PLC-004] 将 functional 安装证据替换为 production 证据；校验 `functionalTest` 不进入生产报告。
- [ ] 4.3 [PLC-004] 用正式 target lock 执行升级；校验 lock/Chart/CLI/迁移/备份与目标 UID。
- [ ] 4.4 [PLC-004] 执行升级失败回滚和不可逆路径拒绝；记录半安装恢复和审计。
- [ ] 4.5 [PLC-004] 生成完整恢复 manifest：PG、JetStream、身份/撤销、制品摘要、业务卷、PVC。
- [ ] 4.6 [PLC-004] 在隔离 3 AZ 目标执行整组恢复；验证登录、读写、消息幂等/fencing、撤销不回退和业务探针。
- [ ] 4.7 [PLC-004] 用批准阈值计算平台/业务 RTO/RPO；未达阈值更新矩阵并保持 blocked。
- [ ] 4.8 [PLC-004] 执行离线升级、恢复和补包；记录维护窗口、持续业务探针和不可逆拒绝。
- [ ] 4.9 [PLC-004] 验证 synthetic release、kind/Debian、同机 registry 不能作为生产证据。

## 5. G3 节点与边缘生命周期

- [ ] 5.1 [PLC-005] 为 node-add 登记有效 conformance，绑定实际镜像 digest 和目标拓扑。
- [ ] 5.2 [PLC-005] 完成节点 add/join 真实 Operation：SSH SecretReference、目标 UID、已有节点不重复 init。
  - 2026-11-27 code slice：AddNodes 节点对象支持 bounded `labels`；platform 校验、provider 解析、kubeadm join `--node-labels` 和 Portal Zone/workload-host 字段已接入，便于 Fused3/HA3N 新节点直接带 `topology.kubernetes.io/zone`/`hnb.io/workload-host=true`。真实 SSH 加节点 E2E 未执行。
- [ ] 5.3 [PLC-005] 实现 cordon/drain，展示 Pod 迁移、失败 Pod 和回滚条件。
  - 2026-11-15 partial：`ManageNode` 已贯通 platform-api planner → apiserver BFF/IAM → provider `node-manage`；cordon/uncordon 在云集群完成 live Operation（`eec9d668…` succeeded、`703a3073…` succeeded，节点调度性已恢复）；drain 已实现 policy/v1 eviction、DaemonSet/static 跳过、unmanaged/emptyDir/hostPath fail-closed、PDB 失败回滚；双节点 kind 上完成 provider live drain（evictedPods=1、skippedPods=2）；云集群完成完整 BFF/Operation drain（`d366bbcf…`/`8e8c8329…` succeeded，synthetic 空节点），并使用最小权限 ServiceAccount `hnb-node-manager` 轮换 target credential。Portal NodeList 已接入 cordon/uncordon/drain typed Intent、STALE 确认与 Operation 轮询；前端 typecheck/build 通过；Playwright cluster-management 已覆盖 cordon/uncordon/确认 drain 的 UI 与 Intent 形状，并提供 Operation 详情深链（API 仍为 mock）。双节点 kind 已补 PDB 拒绝、emptyDir、hostPath 三类真实 drain 失败：均返回 409 并恢复节点 schedulable。真实云节点 drain 尚未执行（受 stateful/emptyDir/PDB 与无 disposable worker 限制）。已修复 Shell 插件路由未注入 router 导致 `/resource/operations/:id` 直达 404，以及 OperationDetail 在 `allowedActions=null` 时崩溃、状态/类型标签键错误。真实后端 Playwright 已通过 BFF/platform-api 提交 synthetic 节点 drain（`383897e0…` pending_approval → UI 批准 → succeeded），并使用最小权限 SA 完成 live Operation；真实 add/remove/replace/upgrade 仍未实现；云上真实 control-plane 的 cordon/uncordon 审批闭环已完成（`6157d8b6…`、`1d2081ba…`）。
- [ ] 5.4 [PLC-005] 实现 remove/replace，覆盖 workload 迁移、PV/PVC 依赖、审计和半删除保护。
  - 2026-11-15 partial：已实现 remove/replace code slice。remove：`ManageNode` 接受 `remove` + `nodeUID` + `sshSecretRef`；provider 强制节点已 cordoned/drained、UID 匹配、无普通 Pod，先 SSH `kubeadm reset`/停止 kubelet，再按 UID 删除 Node，并检测重新注册的半删除。replace：先通过 AddNodes 加入 replacement 并完成 Ready 验收，再 remove 旧节点；AddNodes 失败不删除旧节点，remove 失败保留新节点和旧节点并返回失败。`pkg/provision.RemoveNode`、provider replace/remove 及 API 校验单测通过；replace 已覆盖 AddNodes 失败保留旧节点、remove 失败保留新旧节点、UID 不匹配拒绝。Portal 已增加 remove/replace 受控抽屉（nodeUID、SSH key、replacement、drain 风险提示），Playwright mock 覆盖 remove 和 replace 的 intent、nodeUID、replacement 与 SSH SecretReference，cluster-management E2E 19 项通过；真实 SSH 节点演练尚未实现。
- [ ] 5.5 [PLC-005] 实现 OS/Kubernetes 滚动升级；校验版本 patch、节点批次、失败暂停和回滚。
- [ ] 5.6 [PLC-005] 节点详情接入真实磁盘/网卡/Pod/容量数据，移除 fixture 默认路径。
  - 2026-11-27 code slice：节点 Read Model/API/UI 增加 `zone`、`workloadHost`、`fused`，部署拓扑页展示融合节点数和故障域数。
  - 2026-11-27 code slice：cluster-agent 观测节点 allocatable ephemeral-storage 和 Pod count，节点 API/列表展示 Pod 数与 Zone；真实物理磁盘设备/网卡设备明细仍未接入。
  - 2026-11-15 partial：节点详情基础数据已改为真实节点 Read Model。BFF 节点列表补齐 `createdAt`，从 `runtime_target_nodes.capacity` 暴露 `cpuMillis`/`memoryBytes`，并从 labels 回退 control-plane 角色、OS 与架构；NodeDetail 页面映射真实状态、创建时间、CPU/内存、OS、架构与 kubelet，不再使用 fixture 或占位值。云上 `host-cluster` / `10-60-131-187` 验证为 control-plane、2 核、3.72 GiB、linux、amd64、v1.36.6。节点 IP 和内核已通过 cluster-agent live proxy 补齐（`/api/v1/proxy` + tunnel-server headless fanout），云上验证为 `10.60.131.187`、Ubuntu 24.04 LTS、kernel `6.8.0-138-generic`。磁盘/网卡仍需 host inventory；实时 Pod 已接入 tunnel proxy，生产模式显示容器组页签，磁盘/网卡/监控仍隐藏，不展示假数据。真实后端 Playwright `web/e2e/real-node-pods.spec.ts` 已在云集群验证 43 个 Pod、10 行首页、名称搜索、翻页和 YAML 弹窗。证据见 `docs/acceptance/reports/20261115-g3-node-detail-and-real-approval.md`。
- [ ] 5.7 [PLC-005] Playwright 在真实后端执行 add/drain/remove/upgrade，不使用 mock。
  - 2026-11-15 partial：`web/e2e/real-node-approval.spec.ts` 已通过 `REAL_BACKEND=1` 对真实 cloud BFF 运行：登录真实 Console、打开 `/resource/operations/:id`、点击「批准」、轮询真实 API、刷新后断言成功。已完成 synthetic 节点 drain（`383897e0…`）、真实 control-plane cordon（`6157d8b6…`，节点 unschedulable=true）和 uncordon（`1d2081ba…`，恢复 schedulable）的 `pending_approval → succeeded` 审批闭环。add/remove/replace/upgrade 真实后端 Playwright 仍缺失；测试默认 skip，需要 `HNB_ADMIN_PASSWORD`、`REAL_OPERATION_ID` 和真实 API。
- [ ] 5.8 [PLC-006] 实现 EdgeGroup 创建、批量 enrollment/re-enrollment 和旧 generation fencing。
  - 2026-11-24 code slice：新增 migration `110_edge_groups`（EdgeGroup、成员、generation）、`EdgeGroupHandler` 与 BFF API：create/list/get/set-members/batch-enroll。成员只允许同租户 `edge_runtime` 目标，成员变更递增 generation；批量 enrollment 为每个成员签发一次性 Agent enrollment secret，并返回 generation。旧 generation 的凭据撤销/交换强制仍未实现，因此是基础切片。
- [ ] 5.9 [PLC-006] 实现断连重连、离线缓存策略和退役；验证不删除审计事实。
  - 2026-11-24 code slice：enrollment credential 增加 `edge_group_id`/`edge_group_generation`；EdgeGroup 批量 enrollment 签发 `edge-agent` 凭据并绑定当前 generation；exchange 对 edge_runtime 走独立 enrollment resolver，session subject/target kind 区分 edge；consume SQL 强制 group generation 与 EdgeGroup 当前 generation 一致，旧 generation 或已递增 group 的未消费凭据不可兑换。断连重连已有 session 续期/隧道重连基础；EdgeGroup 新增离线宽限/缓存策略字段与 retire 端点，retire 递增 generation、停止新 enrollment、保留成员行/审计事实。新增 `PATCH /api/v1/edge-groups/{id}`，校验并持久化 `offlineGraceSeconds`/`cachePolicy`（`retain|purge`），batch enrollment 响应携带当前策略；Portal Edge Node Groups 改为真实 `/api/v1/edge-groups`，展示 generation/成员/策略/退役状态并支持策略编辑和退役；target `DeleteRuntimeTarget` 成功后在同一事务撤销未消费 enrollment 凭据和 active agent session，agent enrollment resolver 拒绝 inactive/decommissioned target；策略执行与真实离线缓存仍未实现。
- [ ] 5.10 [PLC-006] 生产 edge 使用受信 TLS、非 root agent、最小 RBAC；移除 hostNetwork/host-local forward。
  - 2026-11-24 code slice：cluster-agent 与 edge-provider Pod 容器补齐 `allowPrivilegeEscalation=false`、`capabilities.drop=ALL`、`seccompProfile=RuntimeDefault`；两者已有 `runAsNonRoot`。Edge Provider `CLOUDCORE_ENDPOINT` 现在强制 https URL，配合 kubeconfig CA 使用受信 TLS；新增单测拒绝明文 endpoint。hostNetwork/host-local forward 和边缘 agent 最小 RBAC 仍需部署验收。
- [ ] 5.11 [PLC-006] 验证 KubeEdge 节点不重复部署 HNB Agent，edge 目标状态可观测。
  - 2026-11-24 code slice：补 `TestAgentEnrollmentRejectsEdgeTargetsWithoutDuplicatingAgent`，验证 `edge_runtime` 目标不能创建 cluster-agent enrollment，返回 400；edge 目标 Read Model 已支持 `edge_runtime`。真实 KubeEdge 节点仍待验收。

## 6. G4 网络与存储生命周期

**G4 执行状态（2026-11-16）：** GatewayClass/Gateway/HTTPRoute/NetworkPolicy 已完成真实只读 BFF、live 诊断和 Portal 页签；创建/更新/回滚、NetworkPolicy apply/preview、CNI/DNS/TLS 生命周期仍未实现。证据见 `docs/acceptance/reports/20261116-g4-network-inventory.md`。

- [ ] 6.1 [PLC-007] 实现 CNI 安装/升级真实 BFF/Provider 路径和 conformance。
  - 2026-11-27 code slice：新增 BFF `GET/POST/DELETE /api/v1/resources/clusters/{id}/network-providers`，对 Kubernetes target 校验 tenant access、固定 provider/version 后 upsert `provider_bindings` 为 pending，删除置 uninstalling；网络页新增 CNI provider 安装/升级/卸载。operation-worker 新增 `hnb.network.>.result` consumer，将 reconciler install/upgrade 成功置 ready、失败置 degraded，uninstall 成功删除 binding、失败保持 uninstalling，避免 CNI binding 永久卡在 installing。BFF 拒绝在同集群已有其他 provider binding 时安装替代 CNI，避免误覆盖现有 CNI。reconciler 健康检查成功时更新 `last_health_at`。单元测试通过；真实 CNI 安装/升级 E2E、provider conformance 和健康探测路径修复未执行。
- [ ] 6.2 [PLC-007] 实现 Gateway/HTTPRoute 创建/更新/回滚，校验 accepted GatewayClass 和受信证书。
  - 2026-11-16 partial：已通过 apiserver live inventory BFF 读取真实 GatewayClass/Gateway/HTTPRoute，校验 Accepted/Programmed/ResolvedRefs；创建/更新/回滚与证书校验尚未接入 Provider。证据 `docs/acceptance/reports/20261116-g4-network-inventory.md`。
  - 2026-11-16 code slice：Provider 新增 `gateway` 生命周期 action（`Gateway`/`HTTPRoute` apply/update/delete/rollback），校验 accepted GatewayClass、HTTPS 证书 Secret 的 key pair/有效期、父 Gateway/listener、后端 Service/port，并保存单步回滚 revision。platform-api 新增 `ApplyGateway`/`DeleteGateway`/`RollbackGateway`/`ApplyHTTPRoute`/`DeleteHTTPRoute`/`RollbackHTTPRoute` Intent 与 compatibility `gateway` action；apiserver BFF 与 Portal「网关与策略」已接入 RuntimeIntent 审批。Provider/BFF/platform/前端单测与 typecheck 通过；尚未部署、未跑真实 Provider Operation/E2E，证书 CA 信任链未实现，因此仍为 partial。
  - 2026-11-24 code slice：HTTPRoute provider 支持跨命名空间 backendRef，并在 apply 前强制校验 backend namespace 的 `ReferenceGrant`（from HTTPRoute/route namespace，to Service/name）；BFF network inventory 显示 `namespace/service:port`，读取 ReferenceGrant 并在缺失时返回 `REFERENCE_GRANT_MISSING`；cluster-agent 读取 allowlist/RBAC 增加 `referencegrants`。Provider/BFF/cluster-agent 单测通过；真实跨命名空间 Gateway E2E 和 ReferenceGrant 变更后的实时失效检查未执行。
  - 2026-11-24 code slice：BFF 证书诊断增加 CA 信任校验：优先使用 Secret 可选 `ca.crt` 作为 root，校验 leaf chain 与 hostname；显式 CA 不匹配返回 `CERTIFICATE_UNTRUSTED`，无效 CA 返回 `CERTIFICATE_CA_INVALID`；无 `ca.crt` 时使用系统 root，未验证时标记 `unverified`，不伪造 trusted。真实私网 CA/客户端信任链 E2E 未执行。
- [ ] 6.3 [PLC-007] 实现 NetworkPolicy/ClusterwidePolicy 应用/删除/预览和拒绝越权策略。
  - 2026-11-27 code slice：新增 `ApplyClusterwidePolicy`/`DeleteClusterwidePolicy` Intent，provider `clusterwide-policy` action 使用 Cilium `CiliumClusterwideNetworkPolicy` CRD；校验 Cilium policy 顶层字段、HNB managed-by/target、expected UID，BFF/IAM/compatibility matrix/schema 已接入。Portal 网络页已显示 CCNP 清单、apply JSON 和 delete；cluster-agent allowlist/RBAC 增加 CCNP 只读。新增 `POST /api/v1/resources/clusters/{id}/network-policies:trace` 与网络页 Policy Trace，BFF 通过 NATS 调用 active CNI provider。真实 Cilium CCNP/policy-trace E2E 未执行。
  - 2026-11-16 partial：已读取真实 NetworkPolicy，并在目标无策略时返回 `NO_NETWORK_POLICY`；新增 preview 对无命名空间 peer 返回 `OVERBROAD_POLICY` 422。`ApplyNetworkPolicy` / `DeleteNetworkPolicy` 已贯通 BFF → platform-api planner → Operation → runtime-target lifecycle provider，云上 apply `12c13068…`/`5f732ad7…`、delete `436b5029…`/`712a752b…` 均 succeeded，删除后 GET 404；apply/delete 强制 managed-by 与 expectedUID。Portal 创建/更新/删除/单步回滚已切换到 preview → Intent → Operation 审批；真实后端 Playwright 全链路 1 passed（create `b9133350…`、update `d09f74ea…`、rollback `6e9cc8d7…`、delete `410c350a…`）。单步回滚通过前序 spec annotation 实现；ClusterwidePolicy/任意版本历史/manifest diff/证书仍未实现。证据见 `docs/acceptance/reports/20261116-g4-network-policy-lifecycle.md`。
- [ ] 6.4 [PLC-007] 实现 DNS/TLS 配置和入口诊断，返回真实解析、证书、路由和后端状态。
  - 2026-11-16 partial：BFF 已返回真实 Gateway/HTTPRoute condition 和诊断，但 DNS/TLS 解析、证书和后端探测仍未实现。
  - 2026-11-16 code slice：BFF 网络 inventory 新增 HTTPS listener 证书诊断：读取 `certificateRef` Secret，校验 `tls.crt`/`tls.key`、key pair、有效期和 listener hostname，并返回每个 listener 的证书 subject/DNS names/有效期/状态；缺失、非法、过期、hostname 不匹配分别产生稳定诊断码。后端探测已接入：HTTPRoute backendRefs 会读取 Service/Endpoints，返回 BACKEND_SERVICE_MISSING、BACKEND_PORT_MISSING、BACKEND_NO_ENDPOINTS 等诊断。
  - 2026-11-24 code slice：BFF 网络 inventory 增加实时 DNS 解析诊断：对 Gateway listener hostname 和 HTTPRoute hostname 执行共享 5s 超时的系统解析（最多 20 个，跳过 wildcard），解析失败返回 `DNS_NOT_RESOLVED`；单测注入解析器验证成功/失败。证书诊断同时增加可选 `ca.crt` trust root 校验与 `trustStatus`；真实 DNS/TLS 配置、外部路由和后端探针仍未执行。
- [ ] 6.5 [PLC-007] 启用真实网络页面；未实现动作返回 `UNSUPPORTED`，移除 fixture 数据。
  - 2026-11-16 partial：网络页新增 `网关与策略` 真实页签，无 fixture；仍受 `VITE_FEATURE_RESOURCE_NETWORK=true` 控制，未实现动作未暴露为成功。
  - 2026-11-24 code slice：网络页默认启用，不再依赖构建时 feature flag；路由与菜单始终展示真实 Gateway/HTTPRoute/NetworkPolicy 页面。未实现的 CNI/ClusterwidePolicy 动作仍不暴露。
- [ ] 6.6 [PLC-007] Playwright 执行网络全链路，不使用 mock；记录失败回滚。
  - 2026-11-16 partial：`web/e2e/real-network-inventory.spec.ts` 在真实云目标验证 1 个 accepted GatewayClass、1 个 Programmed Gateway、3 个 ready HTTPRoute 和无 NetworkPolicy 诊断；`web/e2e/real-network-policy-ui.spec.ts` 完成 Portal preview → create/update/rollback/delete Intent → 审批 → 列表全链路（1 passed）。尚无失败补偿 E2E。
  - 2026-11-16 code slice：新增 `web/e2e/real-gateway-lifecycle.spec.ts`，覆盖 Gateway create/update/rollback/delete、HTTPRoute create/delete、Portal 提交 → Operation 审批 → 列表校验；默认 skip，待部署后以 `REAL_BACKEND=1` 执行。尚无失败补偿 E2E。
- [ ] 6.7 [PLC-008] 实现 StorageClass 供给/绑定/同步/解绑，校验 StorageClass UID/版本和 target ownership。
  - 2026-11-24 code slice：新增 `ApplyStorageClass`/`DeleteStorageClass` Intent，provider `storage-class` action 支持 create/update/delete；校验 DNS 名称、provisioner 不可变、HNB managed-by/target/tenant 注解、expected UID；reclaim/binding/expansion/parameters 类型校验；BFF 与 container StorageClass create/delete 改为 RuntimeIntent，binding/reconcile/unbind 已有接口保持。部署时 provider manifest actions 仍需补 `storage-class`；未执行真实云 E2E。
  - 2026-11-24 authz fix：`ClusterActionForIntentKind` 补齐 PVC/StorageClass/VolumeSnapshot/Gateway/HTTPRoute intents；此前 runtime-intent authz 会把这些新 kind 判为 invalid cluster intent。中间件与 IAM 映射单测已补。
- [ ] 6.8 [PLC-008] 实现 PVC 创建/扩容，校验 allowVolumeExpansion、版本和失败保留原容量。
  - 2026-11-24 code slice：新增 `CreatePersistentVolumeClaim` Intent 与 provider `pvc-create` action；校验 namespace/name/StorageClass UID/accessMode/容量，拒绝覆盖非 HNB 托管同名 PVC，写入 managed-by/target/tenant 注解并保留用户 labels/annotations；容器存储页 PVC 创建改走 RuntimeIntent，创建后显示 Operation 已提交。部署时 provider manifest actions 仍需补 `pvc-create`；真实云 E2E 未执行。
  - 2026-11-24 code slice：新增 `ExpandPersistentVolumeClaim` Intent 与 runtime-target provider `pvc-expand` action；Provider 读取 PVC/StorageClass UID、拒绝缩容、校验 `allowVolumeExpansion`、保留原容量，并通过 typed Update 扩容；BFF、compatibility matrix、Portal 容器存储「扩容」入口已接入 Operation 审批。Provider/platform/BFF/前端单测通过；尚未部署、未执行真实 PVC 扩容 E2E，PVC 创建仍走原代理路径。
- [ ] 6.9 [PLC-008] 实现快照/克隆/快照恢复，校验快照 UID、PVC/卷依赖和恢复后读写。
  - 2026-11-24 code slice：Provider profile 补齐 `pvc-expand`、`snapshot-create`、`snapshot-restore`、`pvc-clone`、`snapshot-delete`、`pvc-delete` stepType → action 映射；此前这些 planner step 会被 provider 以 unsupported step 拒绝。Provider profile 单测已补；真实快照/恢复读写 E2E 未执行。
  - 2026-11-27 code slice：snapshot-create 在对象创建/幂等命中后等待 `status.readyToUse=true`（默认 2m，可注入测试 timeout）；未 Ready 时 fail closed 并返回 reason，不再把 pending snapshot 当成功。等待成功/超时单测通过；真实 CSI 快照 ReadyToUse E2E 未执行。
  - 2026-11-24 code slice：新增 `CreateVolumeSnapshot` / `RestoreVolumeSnapshot` / `ClonePersistentVolumeClaim` Intent，provider 新增 `snapshot-create` / `snapshot-restore` / `pvc-clone` action。创建快照校验源 PVC UID、StorageClass 与 VolumeSnapshotClass driver；恢复校验快照 UID/ReadyToUse/restoreSize 并创建 PVC dataSource；克隆校验源 PVC UID、目标 PVC 不存在、禁止小于源容量。BFF/platform/compatibility/contracts 与单测通过；尚未部署、未实现快照删除/保留策略、恢复后读写验收。
- [ ] 6.10 [PLC-008] 实现删除/保留、retained-volume 清洗和回收；拒绝不安全回收。
  - 2026-11-24 code slice：新增 `DeletePersistentVolume` Intent 与 provider `pv-delete` action；仅允许删除 HNB 托管、非 Bound/Released、目标匹配且 UID 匹配的 PV，并要求 `dataRetentionAcknowledged=true`；Bound/Released PV 明确返回需 retained-volume workflow。真实 retained-volume sanitize 与回收仍未实现。
- [ ] 6.11 [PLC-008] 接入 HLVM/TopoLVM 容量/健康/SMART 降级；Unknown 不得显示 Healthy。
  - 2026-11-24 code slice：容器存储页读取真实 `/api/v1/storage/targets/{targetId}/metrics` healthSummary，展示 Health/Capacity/SMART 状态与 `degradedResources`；Healthy/Degraded/Unknown/NotApplicable 使用不同语义，指标接口失败或缺失时显示 Unknown 并明确提示，不把 Unknown 显示为 Healthy。前端 API mapper、组件测试和 typecheck 通过；真实 HLVM/TopoLVM 指标采集部署与 SMART 降级演练未执行。
- [ ] 6.12 [PLC-008] 存储页面从只读 inventory 升级为真实生命周期；移除 fixture/mock E2E。
  - 2026-11-24 code slice：容器存储页新增「快照」页签，读取真实 VolumeSnapshot/VolumeSnapshotClass；PVC 行接入扩容、创建快照、克隆、删除/保留操作，所有写操作走 RuntimeIntent → Operation 审批；快照行接入恢复与删除；新增快照/恢复/克隆/删除/保留 drawer、i18n、API mapper 和组件测试。PVC 删除不再走 direct proxy；PVC 创建已改走 `CreatePersistentVolumeClaim` Intent；StorageClass 创建/删除已改走 `ApplyStorageClass`/`DeleteStorageClass` Intent。
  - 2026-11-24 code slice：PV 创建/删除改为 `CreatePersistentVolume`/`DeletePersistentVolume` Intent 与 provider `pv-create`/`pv-delete` action；创建仅支持 NFS、Retain、单个 accessMode，写入 HNB ownership 注解并保留用户 labels/annotations；删除要求 UID/目标匹配、非 Bound/Released 和 `dataRetentionAcknowledged=true`，底层 NFS 数据保留。容器存储页不再使用 PV direct proxy；部署时 provider manifest actions 仍需补 `pv-create`/`pv-delete`，fixture/mock E2E 尚未移除。
- [ ] 6.13 [PLC-008] 执行 PVC 扩容/快照/恢复/回收真实演练并保存报告。
  - 2026-11-24 test-prep：新增 `web/e2e/real-storage-lifecycle.spec.ts`，覆盖 disposable PVC 扩容、创建快照、从快照恢复、克隆、retain 回收已恢复/克隆 PVC、删除快照；默认 skip，需 `REAL_BACKEND=1`、`REAL_STORAGE_PVC`、`REAL_SNAPSHOT_CLASS`、`HNB_ADMIN_PASSWORD`。真机执行按用户要求延后，尚未保存演练报告。

## 7. G5 监控、告警、SLO 与运维

- [ ] 7.1 [PLC-009] 部署/接入 Prometheus、Alertmanager、Grafana 和日志后端；记录保留/容量。
  - 2026-11-24 code slice：alert-manager 暴露 Prometheus scrape annotation（`/metrics`，8080），增加 startup/liveness `/health`、readiness `/readyz` 探针；cluster-agent 暴露证书 metrics 端口；`deploy/monitoring/hnb-alerts.yaml` 提供告警规则。真实 Prometheus/Alertmanager/Grafana/日志后端部署、保留/容量记录仍未完成。
- [ ] 7.2 [PLC-009] 用受信身份注入租户/目标标签，验证客户端不可伪造标签。
- [ ] 7.3 [PLC-009] 建立 Node NotReady、target STALE、PVC/磁盘、证书、CNI、Provider 错误、Outbox/JetStream 积压、PG/NATS/Harbor 故障告警。
  - 2026-11-27 code slice：`deploy/monitoring/hnb-alerts.yaml` 增加 PostgreSQL not-ready、Node NotReady、DiskPressure、node filesystem low、PVC low 规则；YAML 校验通过。真实 Prometheus rule 加载/60s 演练未执行。
  - 2026-11-27 code slice：新增 `deploy/monitoring/kube-prometheus-stack-values.yaml`、`loki-values.yaml`、`hnb-servicemonitors.yaml`；alert-manager 增加 ClusterIP Service，供 Prometheus/Alertmanager webhook、ServiceMonitor 和服务内访问使用。真实 Helm 部署、容量/保留记录和查询链路未执行。
  - 2026-11-24 code slice：新增 `ops-evaluator`：Target STALE（含 offline/无观测/阈值）、Node NotReady（control-plane 升级 critical）、Outbox 积压（≥100 且 >5m）；使用稳定 fingerprint upsert，条件消失自动 resolve 并触发恢复通知；事件 source=`ops-evaluator`。PVC/磁盘已有 storage rule evaluator；证书由 exporter 暴露指标。
  - 2026-11-24 code slice：扩展 ops evaluator：15 分钟内 ≥3 个 failed Operation 触发 provider/operation failure 告警；consumer_checkpoints 超过 5 分钟未更新触发 JetStream consumer stall；同样支持自动 resolve。
  - 2026-11-24 code slice：ops evaluator 增加 NATS 连接监控（持续 30s 断开触发 critical）和可选 Harbor health probe（`HARBOR_HEALTH_URL` 连续 1m 非 2xx 触发 critical）；连接/探针恢复后自动 resolve。
  - 2026-11-24 code slice：ops evaluator 增加 CNI Missing：active Kubernetes target 的最新 capability snapshot（10m 内）若 `cni_plugins` 为空触发 warning。
  - 2026-11-24 code slice：alert-manager `GET /readyz` 检查 PostgreSQL ping 与 NATS 连接；失败返回 503，供外部监控 paging PG/NATS 故障。
  - 2026-11-24 code slice：alert-manager 输出 `hnb_component_ready{component="postgres|nats"}`，每 15s 探测；新增 `deploy/monitoring/hnb-alerts.yaml`，覆盖 component not ready、证书 30 天预警/过期。
  - 2026-11-24 code slice：新增受控 `POST /api/v1/alerts/drill`（独立 Bearer token），可生成/解决 `source=drill` 告警并走真实 policy/job/delivery/silence 链路；新增 `docs/runbooks/alert-drill.md` 证据模板。
  - 仍未实现：真实 Prometheus 部署接线、60s/72h drill 执行证据。

- [ ] 7.4 [PLC-009] 实现 Portal 告警中心：确认/认领/静默/跳转及告警→资源→Operation→日志/指标→Runbook。
  - 2026-11-24 code slice：新增 `AlertCenterHandler` 与 BFF API：`GET /api/v1/alerts`、`GET /api/v1/alerts/{id}`、`POST /api/v1/alerts/{id}:acknowledge|claim|silence`；租户校验、resolved 拒绝确认/静默、认领人/确认人持久化、silences 表写入；修复 AlertDBStore 状态过滤使用 `state` 列。Portal 告警中心 UI 已接入：列表/级别/状态筛选、详情、确认、认领、静默、资源/Operation/指标/日志/Runbook 跳转。
  - 2026-11-24 code slice：`alert-manager` 新增 `POST /api/v1/alerts/alertmanager`，Bearer token + 受信 `ALERTMANAGER_TENANT_ID` 注入，忽略客户端 `tenant_id`；按 `tenant_id+fingerprint` 幂等 upsert，保留 acknowledged/silenced 状态。
  - 2026-11-24 code slice：新增通知策略匹配：按租户/contact group 读取 `notification_policies`，支持精确/正则 matchers、project>tenant>global 优先级；firing/resolved 事件按 policy channels 写入 `notification_jobs`，稳定 idempotency key 去重，recovery 受 `recovery_notification` 控制。
  - 2026-11-24 code slice：`alert-manager` 新增 notification_jobs 轮询投递 worker：portal 直接完成，webhook 从 `notification_channels.config_ref` 解析 http(s) URL 并 POST；创建 `delivery_records`/`delivery_attempts`，2xx 成功，429/5xx 标记 transient，其他 4xx permanent；限制仅处理 portal/webhook，email/sms 留待专用 worker。
  - 2026-11-24 code slice：notification worker 增加失败重试：transient 按 30s 起指数退避、封顶 30m、最多 5 次；复用单条 delivery record 并记录 attempts；耗尽后 job/delivery 置 failed。
  - 2026-11-24 code slice：Webhook SSRF 防护：禁止 loopback、unspecified、link-local（含云元数据地址），在实际拨号地址校验，限制最多 3 次重定向。
  - 2026-11-24 code slice：通知抑制联动：写入静默时使用合法 matchers 数组，通知入队前检查 active silence，命中则跳过 notification_jobs。
  - 2026-11-24 code slice：新增 email/SMS worker：email 走 SMTP STARTTLS/可选 none、地址校验和脱敏目的地，SMS 走租户配置的通用 HTTP gateway；两者复用 notification job 重试、delivery record/attempt 和 SSRF 限制。未配置 SMTP 时 email 任务保持 pending，不丢弃。
  - 2026-11-24 code slice：新增 Alertmanager silence 同步 worker：active 本地静默每小时（默认 1m）POST 到 `/api/v2/silences`，保存 `external_silence_id`/`synced_at`，本地过期状态回收；同步失败不影响本地通知抑制。migration `112_silence_sync`。
  - 2026-11-24 code slice：silence syncer 增加外部回同步：对已同步 active 静默调用 `GET /api/v2/silence/{id}`，404 或 `expired` 时本地置 expired；临时 API 错误不改变本地状态。
  - 2026-11-24 code slice：告警中心新增 `GET /api/v1/alerts/{id}/deliveries`，租户校验后返回 channel/destination/state/attempts/error；Portal 详情展示通知投递记录。
  - 仍未实现：真实 SMTP/SMS provider 部署、真实 Alertmanager/Prometheus 部署与 72h 演练。
- [ ] 7.5 [PLC-009] 发布 SLO dashboard：错误预算、容量、证书到期；后端不可用显示 `Unknown`。
  - 2026-11-24 code slice：新增 `GET /api/v1/observability/slo` 与 Portal `/observability/slo`；Operation SLO 聚合活动/滞留数与 error budget，容量聚合 target/known/not-reported/stale，证书从 `hnb_tls_certificate_expiry_timestamp_seconds` 读取；DB/Prometheus 缺失或失败均返回 `Unknown`，不伪造健康值。
  - 2026-11-24 code slice：新增 migration `111_slo_snapshots` 与 alert-manager 每 5 分钟 SLO 采样器，按租户记录 active/stalled/compliance；SLO API 增加 30 天滚动 error budget、样本数和最后快照时间，样本不足时保持缺失而不推算。
  - 2026-11-24 code slice：cluster-agent 新增证书 exporter：跟随 Gateway HTTPS `certificateRefs` 读取 `kubernetes.io/tls` Secret，解析 `tls.crt` 并输出 `hnb_tls_certificate_expiry_timestamp_seconds`；Chart 暴露 metrics 端口/annotation，默认 9108，RBAC 复用现有 Gateway/Secret 只读权限。
  - 2026-11-24 docs slice：新增 `docs/runbooks/slo-capacity-certificate.md`，覆盖 Operation 滞留、容量未上报、证书过期/轮换和升级路径。

- [ ] 7.6 [PLC-009] 编写安装、升级、回滚、节点替换、Harbor 故障、离线补包、整组恢复 runbook。
  - 2026-11-24 docs slice：新增 `docs/runbooks/production-lifecycle.md` 与索引，覆盖安装、升级、回滚、节点替换、Harbor 故障、离线补包、整组恢复、证据清单；明确 draft/未演练边界。
  - 仍未完成：上述场景的真实演练证据与独立实施者验证。

- [ ] 7.7 [PLC-009] 实现脱敏 collect，覆盖身份续期、积压、依赖、观测水位；凭据/私钥/客户数据负向测试。
  - 2026-11-27 code slice：新增 `GET /api/v1/diagnostics/summary`，按 tenant 汇总 service credential/agent session 续期、pending enrollment、outbox pending/failed/oldest、PG/NATS/Harbor 依赖状态和 observation cursor 水位；`hnbctl collect --console-url --console-token-file` 使用 0600 token 文件经 HTTPS 拉取并写入 `diagnostics/platform-facts.json`。`AddJSON` 继续脱敏 token/privateKey 等字段；新增 token 文件权限与 secret 泄漏负向测试。真实安装环境采集、NATS/Harbor 故障演练和生产支持流程未执行。
- [ ] 7.8 [PLC-009] 执行 72h 长稳和故障演练，记录告警可定位、误报/漏报和人工步骤。

## 8. G5 HA/DR 与故障域演练

- [ ] 8.1 [PLC-004] 执行单 AZ/control-plane 故障、PG primary 切换、JetStream leader/节点故障、Harbor 实例故障。
- [ ] 8.2 [PLC-004] 记录实际 RTO/RPO、业务探针、错误预算和数据丢失窗口。
- [ ] 8.3 [PLC-004] 执行 etcd IO 争用/容量压力和 PG/NATS 容量测试，回写最小规格与告警阈值。
- [ ] 8.4 [PLC-004] 执行离线升级、失败回滚、整组恢复和补包；验证引用、幂等/fencing、撤销不回退。
- [ ] 8.5 [PLC-009] 验证 IPv6 公网阻断、内网 registry/服务可达和失败关闭。
- [ ] 8.6 [PLC-004] 验证证书/robot 轮换、agent/Harbor 凭据撤销和过期 fail-closed。

## 9. G6 安全、Conformance、非实现者与 GA

- [ ] 9.1 [PLC-010] 执行外部安全审计/渗透测试：租户隔离、TLS、Secret、RBAC、供应链、Harbor、agent、离线包。
- [ ] 9.2 [PLC-010] 复核 SBOM/CVE/镜像签名/ReleaseLock/Chart/CLI/迁移与运行身份一致。
- [ ] 9.3 [PLC-010] 登记 import、node-add、upgrade、unmanage、deploy/delete/service/httproute、storage/network 动作的有效 conformance。
  - 2026-11-27 code slice：`ConformanceMatchesManifest` 支持一个 manifest 声明多个 actions；`RegisterConformance` 按 matrix/target/action 合并 action-specific evidence，并用最早到期时间保守失效。多 action/未声明 action 单测通过。新增 `deploy/providers/*.json` 期望 manifest、`scripts/production/provider-manifest-bootstrap.py` GET diff/安全 POST bootstrap（certified manifest 默认拒绝覆盖）、`provider-manifest-contract-test.py` 对 compatibility matrix 校验。真实签名 conformance 和 provider 注册 E2E 未执行。
- [ ] 9.4 [PLC-010] 验证过期 conformance、旧镜像 digest、旧 target UID 和越权动作被阻断。
- [ ] 9.5 [PLC-010] 非实现者仅凭正式离线包/runbook 从零复装，复验节点/边缘/网络/存储/监控/业务探针。
- [ ] 9.6 [PLC-010] 记录非实现者耗时、人工步骤、偏差和必须由实现者补的步骤。
- [ ] 9.7 [PLC-010] 更新支持矩阵/验收 registry/closure register，撤掉所有 lab-only/未实测生产声明。
- [ ] 9.8 [PLC-010] 执行 GA 评审；任一 G0–G6 门未关闭则保持生产候选并列出负责人/日期。
- [ ] 9.9 [PLC-010] 归档证据并运行 `openspec validate --all --strict`，再执行 change archive。

## Exit Criteria

- G0：3 独立 AZ、3 CP+3W、Harbor HA、受信 CA/DNS、默认 StorageClass、accepted GatewayClass、≥3 边缘节点全部实测。
- G1：正式 lock/bundle/SBOM/CVE/签名完整，禁用 `skip_verify`/public project/lab tunnel。
- G2：真实 Ubuntu/禁公网安装、升级、回滚、整组恢复和 RTO/RPO 通过；synthetic/functional 证据不进入生产。
- G3/G4：节点、边缘、网络、存储真实 API + Portal + Playwright 无 mock；未实现动作返回 `UNSUPPORTED`。
- G5：监控/告警/SLO/runbook/故障演练和 IPv6/证书轮换通过。
- G6：外部审计、conformance、非实现者复装、支持矩阵和 GA 评审完成；未实测组合保持 blocked。
