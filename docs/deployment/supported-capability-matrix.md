# 已支持能力矩阵（S4 5.7，随 0.1.1 候选包发布）

本矩阵与 `cmd/hnbctl/internal/toolkit/evidence.go`（`CurrentEvidence`，版本 2026-11-13）
和 `docs/acceptance/registry.yaml` 一致，是安装门禁（`EvidenceGate`）的对外说明。
未列能力一律视为不支持；blocked 项不得由其它证据推导通过。

- 发布身份：`hnb-platform 0.1.1`，ReleaseLock digest
  `sha256:2589866a72deb1d0728d1160e3c413f7a28390cb6718339050dcd5439245463d`
- 版本包：`hnb-0.1.1.tgz`（umbrella chart）+ `hnbctl` + 17 份 CycloneDX SBOM（`sbom/index.yaml`）
- 物料核验（2026-11-12）：锁内 20 个镜像 tag 在 Harbor 全部存在、无占位摘要；
  42 处 sha256 引用；3×107 迁移 checksum 与实装一致

## 1. 操作系统与架构

| OS | 架构 | 内核 | 路线 | 发行 | 状态 | 证据 |
|---|---|---|---|---|---|---|
| ubuntu-24.04 | amd64 | 6.8.0-31-generic | bootstrap | kubeadm | certified | `reports/20261011-provider-ssh-ubuntu2404.md` |
| rocky-10.1 | amd64 | 6.12.0-124.8.1 | bootstrap | kubeadm | certified | `reports/20261011-provider-ssh-rocky10.md` |
| ubuntu-26.04 | amd64 | 7.0.0-30-generic | existing | k3s | certified | `reports/20261016-existing-minimal-e2e.md` |

`CertifiedOS = ubuntu-24.04, rocky-10.1`；`CertifiedArch = amd64`。
ubuntu-26.04 仅作 existing 路线实装证据，不在 CertifiedOS 内。

## 2. Kubernetes / CNI

| 组件 | 版本 | 状态 | 证据 |
|---|---|---|---|
| Kubernetes | 1.36.5 | certified | `reports/20261011-provider-ssh-ubuntu2404.md` |
| Kubernetes | 1.36.4 | certified | `reports/20261108-s4-candidate-0.1.1-kind-install.md`（kind 干净安装） |
| Kubernetes | 1.36.6 | certified | `reports/20261113-incluster-ha-failover.md`（3 控制平面故障域） |
| Cilium | 1.20.1 | certified | 同 1.36.5 报告 |

## 3. 平台档位（Profile）与路线

| 档位 | 数据面 | 状态 | 说明 |
|---|---|---|---|
| Minimal | bundled | **certified** | existing 路线全平台 E2E（20261016）；0.1.1 干净 kind 复装 succeeded（run `2fb558ed`、`2d7eff21`）。bundled = PG/NATS 随 chart 单实例 |
| LiteHA | in-cluster-ha | **certified** | 3 控制平面故障域；CNPG 主库 failover RTO 15.851s、已提交行 RPO=0；JetStream 节点 failover RTO 12.523s（`reports/20261113-incluster-ha-failover.md`）。lab 级实测，不是生产容量或跨 AZ 承诺；生产 gate 见 §10，仍 BLOCKED。external 数据面**未认证**：`hnb-ext` 第二套外部 PG/NATS 已清理、无切换/RPO/RTO 报告，因此该档位在 external backing 下被 render/升级门禁拒绝 |
| Fused3 | in-cluster-ha | blocked (candidate) | 3 台 control-plane+workload 融合拓扑；preflight code slice 和 topology tests 已加，独立 3 AZ/节点故障/资源竞争验收未执行 |
| HA3N | in-cluster-ha / external | blocked (candidate) | 3+N 单集群；preflight `HNB_TOPOLOGY=ha3n`/`HNB_MIN_WORKERS` 已加；真实 N=2/3、worker/zone 故障和扩容 E2E 未执行 |
| ManagementFleet | external（强制） | blocked (candidate) | 管理面 only；hnbctl 与 chart 拒绝 bundled/in-cluster-ha PG/NATS；chart 以 `MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT` 拒绝 `cluster-agent`/`hnb-core-provider`，渲染断言无 DaemonSet 且保留 RuntimeTarget 导入组件；真实外部 PG/NATS、fleet failover 与 no-workload-host 证据未执行（9.6） |
| Nano/Edge | bundled（强制，1Gi） | blocked (candidate) | 单节点边缘范围；8 个单副本组件，隐藏并拒绝 portal/market/extension/plugins/routing/alerts/network-registry/CNI；chart 以 `NANO_UNSUPPORTED_COMPONENT`/`NANO_SINGLE_REPLICA_ONLY`/`NANO_REQUIRES_BUNDLED_SINGLE_NODE` 失败关闭；边缘实装、离线重连、升级与资源预算证据未执行（9.6） |
| StandardHA | in-cluster-ha / external | blocked | 无认证 HA 拓扑证据 |
| Enterprise | in-cluster-ha / external | blocked | 无容量与恢复证据 |

| 路线 | 状态 | 说明 |
|---|---|---|
| existing（已有集群） | **certified** | Minimal 档完整交付 |
| bootstrap（裸机建集群） | blocked | 权属边界与全平台 bootstrap E2E 未验证 |
| 离线包 | blocked | 无禁公网环境闭包证据（7.2/7.3） |

档位升级路径：Minimal→LiteHA **certified**（3 控制平面 failover 实测）；LiteHA→StandardHA、
StandardHA→Enterprise 仍 blocked（无对应 HA 拓扑与容量/恢复证据）。
Fused3 是 LiteHA 的拓扑变体，不是新的能力档位；未完成独立验收前不得作为生产 profile。

「数据面」列是认证范围的一部分，不是可选偏好：`certified` 只对列出的 backing 成立。
`EvidenceGate` 按 profile 自身的默认 backing 判定，`RenderLockedChart` 按渲染值里的
`global.backings` 覆盖判定，两处都不接受超出该列的 backing。档位名通过而 backing 不通过，
属于未认证组合，一律失败关闭。

## 4. Provider conformance（时效性资格）

| Provider | 级别 | 动作 | 有效期 | 证据 |
|---|---|---|---|---|
| runtime-target.lifecycle.kubernetes | production_ready | `import` | **2026-11-16**（RunID `s4-import-conformance-20261112`，evidenceRef `sha256:e87b6189…`） | 六类断言 + Ed25519 信任链，见 20261108 报告与 registry `provider_conformance_gate` |

- conformance 为时效资格，过期后平台门禁拒绝新 Operation，须按 `scripts/lab/sign-conformance-s4.go`
  重跑六类证据并重新签名上报。
- 续期自动化（11.5）：platform-api 的 conformance sweeper 每 5 分钟
  （`HNB_CONFORMANCE_RENEWAL_INTERVAL`）扫描全部已登记 provider，`ExpireConformance` 原子降级已过期
  行为 `none`；进入 7 天窗口（`HNB_CONFORMANCE_RENEWAL_WINDOW`）标 `renewal_due`，manifest 被改写但
  仍携带旧报告标 `drift`。三类状态经 `hnb_conformance_state{provider_id,state}` 从 platform-api
  `/metrics` 暴露，由 `hnb-servicemonitors.yaml` 的 platform-api 目标抓取，触发
  `HNBConformanceRenewalDue`/`Expired`/`IdentityDrift` 告警（reason code
  `CONFORMANCE_RENEWAL_DUE`/`EXPIRED`/`IDENTITY_DRIFT`）。`scripts/validate_conformance_alerting.py`
  双向校验状态常量、告警与抓取目标一致；缺任一环均 fail-closed。
  **边界**：此切片自动化「检测 + 降级 + 告警」，重跑 runner 并重新签名上报仍需人工；过期检测依赖
  sweeper 进程存活，无独立 active probe。
- kubernetes-provider 应用交付动作（deploy/delete/service/httproute）在 0.1.1 候选实机通过，
  但尚未做独立 conformance 登记；import 之外动作的矩阵资格维持未登记。
- 兼容矩阵（`contracts/schema/runtime-target/v1/compatibility-matrix.json`）与执行侧三方绑定由
  `scripts/validate_provider_compat.py` 校验：协议版本须与 operation-worker、lifecycle provider
  一致；provider id 集合须与 worker 可路由集合、provider 实现集合相等；target kind 须可被读模型投影；
  `REQUIRED` 动作必须有 step action，被标 `UNSUPPORTED` 却已实现的动作只能存在于具名例外表；
  Gateway API 的「写方 provider」与「读方 inventory」须对同一资源使用同一版本
  （`gateways/gatewayclasses/httproutes` = `v1`，`referencegrants` = `v1beta1`）。
  门禁读不懂源码时响亮失败，不跳过。

## 5. 应用交付（S3）

| 能力 | 状态 | 说明 |
|---|---|---|
| deploy / delete（含 Service/HTTPRoute 经 Provider 三步删除） | 实机通过 | Operation `f31e0b8b…` / `44b55bcb…` succeeded（20261108 报告） |
| readiness verification 自动关联 Operation 终态 | partial | 自动 upsert 已证实；observation_freshness 未达 FRESH，external/volume 探针未通过 |
| upgrade / rollback | 未在候选包重跑 | 代码级测试通过，实机证据待 5.9 |
| 在线镜像拉取（lab OCI mirror / 真实 Harbor TLS） | lab 通过 | lab mirror 已通过；管理节点进一步通过 CP1:16443 反向隧道从单实例真实 Harbor TLS 拉取 `demo-nginx:1.27-alpine`，kubelet 事件 `Pulled in 695ms`。Harbor 为单实例、public project、`skip_verify=true`，edge 未配置；Harbor HA/受信证书/机器人凭据未闭环 |
| 多目标 Kubernetes provider（host + edge `target_id` 路由） | lab 通过 | 同一 provider 按 binding target 选择 in-cluster/挂载 kubeconfig；host/edge deploy+delete 分别成功。仅 lab；host/edge 已用命名空间级 ServiceAccount，target kubeconfig 支持 mtime 热加载，tenant-specific kubeconfig 布局/隔离开关已实现并单测；tenant B 已通过普通 HNB 登录、tenant-scoped provider/lifecycle service identity 和 HNB API binding/operation 完成 `hnb-app-b` deploy；独立 kind target `31fa5459…` 已通过 enrollment、agent FRESH 和 deploy（Operation `2608a68f…`），旧 edge alias 已归档，见 `20261113-edge-karmada-la.md` |

## 6. 安装操作（hnbctl）

| 能力 | 状态 |
|---|---|
| `lock generate` / 锁内渲染 fail-closed | certified（候选包实装两次） |
| `install --execute`（existing/Minimal/bundled） | certified（run succeeded + 19/19 冒烟） |
| `upgrade --to` / `scale` | 部分（20261016 演练报告，0.1.1 未重跑） |
| `uninstall`（含 `-all`/`-data`） | 部分（202610 记录） |

## 7. 已知限制（如实登记）

1. 安装缺口 10 项见 `reports/20261108-s4-candidate-0.1.1-kind-install.md`；其中 executor RBAC
   chart 化与隐式 demo-secret 默认值已于 2026-11-12 修复（commit `154c99c`）。
2. admin 种子绑定 approve 缺陷修复（commit `60b9541`）在 0.1.1 镜像之后；存量 0.1.1 安装需
   `UPDATE scoped_role_bindings SET actions='{}'` 或等待 0.1.2。
3. 主机集群 agent 使用静态 onboarding 令牌（24h TTL），未纳入 enrollment/renewable session。
4. conformance 每 96h 到期，需制度化续期或延长签发周期。
5. 本矩阵不覆盖 Portal 安装向导（6.1）、node-add（6.3）、Ubuntu 冷缓存/Rocky 矩阵（5.4/5.5）、
   备份恢复 RTO/RPO 实测（5.6）——均 blocked 或未完成。

## 8. 0.1.2 修复复验（2026-11-12，partial）

| 项 | 结果 |
|---|---|
| ReleaseLock / Chart | `sha256:b372b84c…` / `hnb-0.1.2.tgz` `sha256:70511f68…` |
| apiserver | 0.1.2 重建（`sha256:8adbed87…`）；其他镜像仍为 0.1.1 |
| 干净 kind 安装 | v1.36.4，run `bc457281…` / `1ee34c95…` succeeded；19 工作负载 Running |
| executor RBAC/SA | 已验证；因 renderer namespace 改写，Role 落在 `hnb-system` |
| provider deploy/delete | 通过服务身份执行 succeeded；无 secretName 不产生 FailedMount；delete 生成 `0/0` 墓碑 |
| conformance | production_ready 至 2026-11-16 |
| 0.1.3 锁 | lock `bb298964…`、chart `a89446cf…`、cluster-agent `ff5593fd…`；session generation 修复（gen3/rev2）；原地更新 run `94e8e2a2…` succeeded、19 Running；未干净安装/重签 |
| 0.1.4 锁 | lock `1bdc79af…`、chart `3f177758…`、provider 0.1.4 `9ae851b3…`；`service.deploy`+`httproute.deploy` 目标验证、外部 GET 通过、删除后 404；未干净安装/重签 |
| 0.1.6 app action | apiserver `5a6473e1…`；action deploy 3/3 建 Deployment+Service+HTTPRoute，外部 200；delete 审批后 3/3 删除，外部 404；未入 lock |
| worker DAG | worker 0.1.7 `25d1ca33…` + apiserver 0.1.7 `c4888d45…`；dependsOn 后续步骤派发，deploy/delete 3/3，外部 200→404；未入 lock |
| 0.1.7 锁 | lock `429fddc2…`、chart `68438eac…`；apiserver/worker 0.1.7、provider 0.1.4、agent 0.1.3；原地 install `3fbd9314…`、19 Running；gen4 FRESH；3-step deploy/delete、外部 200→404；未干净安装/重签 |
| S4/S0 收口 | 0.1.8 自动化干净安装/19-19/conformance `production_ready`；HA/离线/target re-enroll/Portal 仍 partial/blocked，见 `20261112-s4-final-support-matrix.md` |
| Agent 自动 re-enrollment | **0.1.5 独立目标真机 passed**：轮换 secret→in-process `ForceReenroll`（gen3→gen4，Pod 重启 0）+observer source-reset；未轮换 fail-closed；恢复 gen5 FRESH；目标未重复。发现分体 tunnel-server 撤销不立即断连、observer token 撤销后仍有效至到期；0.1.9 lock `efab6188…` 已纳入 0.1.5；原地升级 run `085e7cbd…` 成功。见 `20261112-s2-agent-reenrollment-live.md`、`20261112-s4-0.1.9-upgrade.md` |
| 安装器自动化 | 自动 PG 转发/DSN 重写、迁移前暂停 apiserver、空 users 基线清理、conformance-trust/agent-token、kind Harbor 脚本；升级 run `28f9ad95…` 成功、无宿主 5432、apiserver 1/1；未重跑全新集群 |
| 0.1.8 干净安装 | run `ff28d1fe…` 四阶段 succeeded、19 Running、admin 200、136 表；需手工 Harbor 8443/PG 转发/清 users 基线/conformance-trust+agent-token；provider conformance 未重注册 |
| 0.1.8 binding | lock `3e5f8930…`、chart `e04ffea9…`；apiserver/worker 0.1.8；create→Deploying/UID→Ready→Deleted；外部 200→404；tenant B 403；未干净安装/重签 |
| binding API/回写 | `POST /application-deliveries` 服务端 revision/默认值、409/400；worker 回写 status/operation_id/step uid/水位；readiness→Ready；sqlmock+PG16 通过；0.1.8 真实 HTTP 待验 |
| S2 3.5 跨租户 0.1.7 | `tenant-b-lab` + `tenant-reader`；B clusters/deliveries 空、target/readiness 404、action 403；A 200；交错 20 轮 0 失败；身份 bridge 仍 lab SQL |
| S2 独立目标 | RuntimeIntent import `e3c25d52` succeeded、同键 `replayed=true`；目标 ACTIVE/HEALTHY/CONNECTED/**FRESH**（nodeCount=1、v1.36.4）；断连重连与 S3 未跑 |
| S3 应用全动作 | deploy/upgrade/失败升级/rollback/delete 经 Operation 通过；外部 PUT/GET 与卷 marker 一致，readiness external+volume+FRESH 通过（ready=true）；升级/失败/回滚/删除均保留 PVC；经手工 Traefik Gateway 外部路径验证通过，provider-managed Service 创建/删除与 HTTPRoute 删除通过；HTTPRoute 创建仍用 kubectl |
| S3 0.1.9 真实旅程 | deploy+Service+PVC、外部 200、v1→v2、坏 digest 失败保留旧 Pod、审批 rollback、审批 delete 保留 PVC；binding Deleted/UID/gen5；Portal 状态/预览一致。未装 Gateway、UI 未执行动作。见 `20261112-s3-live-0.1.9-journey.md` |

**仍未闭环**：apiserver 自迁移抢跑安装器、Harbor hosts/no_proxy、迁移 port-forward、服务身份接线、
namespace 改写、host-cluster 静态 token 不产生观测；S2/S3 全旅程与非实施者安装未完成。
本段不改变 §1–§6 的正式支持范围。详见
[`20261112-s4-candidate-0.1.2-kind-rebuild.md`](../acceptance/reports/20261112-s4-candidate-0.1.2-kind-rebuild.md)。
| 三云主机 HNB×HLVM（0.1.9） | 3 CP+worker、etcd3、kube-vip VIP；HNB Minimal 18 Running；宿主目标 FRESH 3 节点；PG/NATS/Agent/App PVC 在 `hlvm-b`；deploy/upgrade/delete+卷保留+marker 均真机通过；VIP route-manager 故障切换通过；`demo-ready` readiness four-dimension Ready；Portal SPA 验证 host-cluster 3 节点与 demo-ready Ready/删除预览（delivery route 为 lab SQL）；HLVM A 链路已排除 vdb（HLVM VG），容量降为 1，只读测试只拿到 vdc。HNB LiteHA upgrade 被 evidence/lock 阻断；未做独立目标/Gateway/离线。见 `20261113-cloud-hnb-hlvm-real.md` |

## 9. 2026-11-13 闭环更新（lab）

| 能力 | 状态 | 证据/边界 |
|---|---|---|
| HNB LiteHA / in-cluster HA | 通过（lab） | 3 control-plane；CNPG 3 实例 + JetStream 3 节点；PG 主故障 RTO 15.851s、已提交行 RPO=0；NATS 节点故障 RTO 12.523s；`hnbctl upgrade --execute` run `35d5a7d6…` succeeded。不是生产容量/跨 AZ 承诺。 |
| Gateway 公网入口 | 通过（lab） | Traefik 3.7.18 + Gateway API 1.6.3；Portal 公网 HTTP/HTTPS 200；HNB deploy+Service+HTTPRoute `424f94b3…` succeeded，外部 Host 探针 200。TLS 为 self-signed/默认证书，受信 DNS/CA 未提供。 |
| Portal delivery seed | 通过（lab） | 迁移 109 插入 route/nav 并推进 navigation version；云库 ledger 109。 |
| HLVM collector/SMART | 通过（lab，有限） | 三节点 vdc collector 3/3、metrics 心跳/容量/健康回退；virtio 无可用 SMART 数值。 |
| 独立目标 | 通过（lab，S2） | 0.1.10 云 HNB import 独立 kind `hnb-s4-target`（`987b4c16…`），Agent FRESH gen1/rev1；kubeconfig 依赖 WSL→云 reverse SSH/socat，tunnel 仍重连，S3 全旅程未跑。 |
| 边缘 KubernetesTarget | 通过（lab） | 洛杉矶 `165.154.162.78` 安装 k3s `v1.36.4+k3s1`；目标 `edge-165-la`（`47f3334e…`）FRESH、1 node/2C/2GiB；Agent 经公网 tunnel 连接。HNB 应用动作经临时单目标 provider 接线在 `hnb-app/edge-hnb-app` 创建 Deployment+Service。单机 2GB，不是生产边缘。 |
| Karmada 多集群 | 通过（lab，Pull）/ blocked（生产） | Karmada `v1.18.2` 控制面 Ready；`edge-165-pull` Pull 成员 Ready；`edge-demo/pull-app` 1/1 Running；`karmada-provider` 已部署，NATS mTLS/成员状态和 PropagationPolicy 创建/更新（保留 immutable label）通过。依赖手工 bootstrap RBAC、hostNetwork agent 与 host-local Karmada forward；多目标 provider 已在 lab 以单 provider 挂载 kubeconfig 完成 host/edge `target_id` 路由，tenant B 独立 kind target enrollment/FRESH 已通过；生产控制面 HA、NATS JetStream 多小时混合负载（KARMADA replicas=3、三台可发布、单节点 leader 故障、1/3 quorum loss 与 2000 条 soak 已复验）与离线自治未闭环；operation-worker 已加入 tenant 启动预热以续期 service credential；lab `provider-bootstrap-refresher` 每 25s 刷新 default/tenant B bootstrap，operation-worker 重启无手工刷新已验证；生产仍缺外部 secret 管理和轮换策略。 |
| 离线 bundle / 外部 backing | 未闭环 | 无 digest-pinned 离线 bundle 断网安装；外部 PG/NATS 已保留但无真实切换/RPO/RTO 报告；第二套 `hnb-ext` 已清理。 |

## 10. Production LiteHA gate（2026-11-14）

首个生产目标已冻结为 **LiteHA + in-cluster-ha + air-gap + 3 故障域 + 控制台四域**，
见 `openspec/changes/deliver-production-liteha-closure/`。只读预检
`scripts/production/preflight-liteha.sh` 对 lab 管理集群的结果为 **BLOCKED**：

- 0 worker、1 个 zone；CNPG 3/3、JetStream 3/3 通过；
- 无默认 StorageClass、无 accepted GatewayClass；
- Harbor 可信 TLS 可访问但仅 1 个 ready endpoint；
- 无 air-gap bundle/lock/cache；
- `provider-bootstrap-refresher` 仍为 lab-only。

详细结果见 `docs/acceptance/reports/20261114-production-liteha-preflight.md`。该结果不改变
Minimal 的既有基础闭环范围，也不构成 LiteHA 生产认证。


## 11. Ubuntu-only air-gap material candidate（2026-11-14）

已生成并验证一个 **Ubuntu 24.04/amd64-only** 候选物料闭包，用于缩小首个
LiteHA 生产矩阵：

- 117 个真实 `.deb` 包、183 MiB；`kubeadm/kubelet/kubectl` 为 1.36.6；
- 索引 `sha256:2d49fa272a50e0ed2313b6dcbcfc5d06b2e7be769c9f61ff32b8a9f414224c48`；
- pause `registry.k8s.io/pause:3.10` 已按 amd64 manifest pin；
- `bundle prepare/verify/import` 均完成，`complete=true`，`offlineInstallCertified=false`。

Rocky 10.1 当前不在该候选矩阵内；SBOM、conformance、禁公网安装/升级/恢复和
3 AZ 故障证据仍未完成。该候选锁位于 repo 外部
`/root/hnb-cloud/release.lock-0.1.10-ubuntu-offline.yaml`，不是正式发布锁。


## 12. Release chart hygiene（2026-11-14）

`deploy/charts/hnb/.helmignore` 已排除 `__pycache__`、`*.pyc`、测试脚本、VCS
与编辑器状态；`scripts/production/check-release-hygiene.sh` 对
`hnb-0.1.10.tgz` 通过（168 entries，sha256 `a3cbd3a1…`）。不构成 SBOM/CVE/
签名或安装认证。


## 13. Offline functional-test path（2026-11-14）

`artifacts.mode=offline` 现在会读取本地 `bundlePath` 并调用
`VerifyOfflineBundle`，离线 preflight 不再发公网 HTTP probe；
`artifacts.imageRegistry` 可将 lock 镜像重写到内网 Harbor，同时保留
manifest digest。新增 `install --execute --functional-test` 仅允许 existing
集群、完整 bundle、内网镜像源、本地 Chart/迁移，并记录
`functionalTest=true`、`productionAuthorized=false`。2026-11-14 在 kind 上完成一次 clean functional install：19/19 Pod Running、镜像全部来自 `hnb-offline`、迁移账本 108/107/107、Portal/API 登录可用；`productionAuthorized=false`。kind 节点为 Debian 13，未验证 Ubuntu `.deb`、独立 registry、禁公网、升级/恢复或生产认证。


## 14. Ubuntu `.deb` offline closure（2026-11-14）

`make production-deb-closure DEB_DIR=...` 在 `ubuntu:24.04` + `--network none`
容器中安装 117 个候选 `.deb`；`dpkg_exit:0`、`dpkg --audit` 干净，kubeadm/kubelet/
kubectl 1.36.6、containerd 2.2.1、crictl 1.36.0、iptables/ethtool/socat 等可执行。
这是包闭包验证，不等于真实 Ubuntu 主机、systemd、kubeadm init/join、kernel/CNI
或 air-gap 生产认证。
