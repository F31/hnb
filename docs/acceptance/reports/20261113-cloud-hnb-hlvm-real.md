# 三台云主机 HNB 0.1.9 × HLVM 真机部署与测试（2026-11-13）

- 状态：**partial / 基础闭环 + HA/Gateway/Portal seed/HLVM collector 通过（lab）**。
  3 台云主机已组成 3 control-plane + worker 的 kubeadm 集群；HNB 0.1.9 升到
  0.1.10 LiteHA，CNPG 3 实例 + JetStream 3 节点；宿主业务目标 `FRESH`；
  HNB PostgreSQL/NATS/目标 Agent/应用 PVC 均落在 HLVM `hlvm-b`；应用 deploy/
  upgrade/delete/rollback、Portal seed、Gateway 公网入口与 HLVM collector
  已在真机跑通。
- 未声明：生产容量/跨 AZ RTO、独立目标（0.1.10 复验）、离线 bundle、外部
  backing、受信公网 DNS/CA。

## 1. 主机与集群

| 公网 | 私网 | 角色 | 规格 |
|---|---|---|---|
| `117.50.198.124` | `10.60.131.187` | control-plane + worker | 2C / 3913MiB / Ubuntu 24.04 |
| `117.50.217.153` | `10.60.166.202` | control-plane + worker | 2C / 3913MiB / Ubuntu 24.04 |
| `117.50.183.75` | `10.60.153.100` | control-plane + worker | 2C / 3913MiB / Ubuntu 24.04 |

- Kubernetes `v1.36.6` / containerd `2.2.1` / flannel；3 etcd 成员均 `started`。
- 每台 `vdb` 40G 为 HLVM VG（thinpool 36G），`vdc` 40G 空闲；根盘 12–13G 可用。
- 原集群为 1 CP + 2 worker；本轮通过 `kubeadm join --control-plane` 将两台
  worker 原地加入控制面，并移除 control-plane taint，使三台同时为
  control-plane + worker。HLVM/TopoLVM 数据未重建。

## 2. 私有 VIP

- VIP：`10.60.131.240`，kube-vip `v0.9.0` 静态 Pod 运行在三台 control-plane；
  初始 leader 为 `10-60-131-187`，故障切换演练后当前 leader/持有者为
  `10-60-153-100`。
- 镜像经 `ghcr.nju.edu.cn/kube-vip/kube-vip:v0.9.0` 拉取（GHCR 直连慢）。
- apiserver `certSANs` 已加入三台私网/公网 IP 与 VIP；`kubeadm-config`
  `controlPlaneEndpoint=10.60.131.240:6443`。
- **跨子网限制**：云 VPC 的 `10.60.131.0/24`、`10.60.153.0/24`、
  `10.60.166.0/24` 不是同一 L2；worker 直接 ARP VIP 失败。当前在
  `10-60-153-100`、`10-60-166-202` 上持久化：
  `10.60.131.240/32 via 10.60.131.187 dev eth0`（systemd
  `hnb-vip-route.service`）。
- 已用 systemd `hnb-vip-route-manager.service` 替换静态路由：每 5s 查询
  `kube-system/plndr-cp-lock` 的 holder，并自动把三节点的路由指向当前
  kube-vip leader。
- **故障切换演练（已通过）**：在 CP1 上临时移除 kube-vip 静态 Pod 后，
  lease 在约 3s 内从 `10-60-131-187` 转到 `10-60-153-100`；route manager
  自动把 CP1/CP3 路由改到 `10.60.153.100`，worker 上
  `https://10.60.131.240:6443/healthz` 返回 `ok`；HNB 宿主目标保持
  `FRESH`（gen1/rev54）。恢复 CP1 kube-vip 后 lease 仍由 CP2 持有，三节点
  Ready、HNB 18 Running。VIP 入口故障切换已实测，但仍是 lab 级 route
  manager，不等同于云 CLB/生产 SLI。

## 3. HLVM 基线

- HLVM `v0.1.0-preview.5` + TopoLVM CSI `0.42.0`；SC `hlvm-b`
  （`topolvm.io`、device-class `hlvm-lvmd`、thinpool、WFFC、可扩容、Delete）。
- 三节点 `NodeVG`：`hlvm-lvmd-vg-187/153/202`；`hlvm.io/disk=2`；
  `hlvm-disk-plugin`/`hlvm-lvmd`/`hlvm-storage-agent`/`topolvm-node` 均 3/3。
- HNB 平台与业务产生的 PVC/LV：
  - `hnb-system/postgresql-data` 2Gi → `pvc-ad6dd2f8…`；
  - `hnb-system/nats-data` 1Gi → `pvc-4d60bd23…`；
  - `hnb-agent-default/hnb-agent-state` 1Gi → `pvc-d7cc8146…`；
  - `hnb-app/demo-live-data` 1Gi → `pvc-3aec865a…`，LV
    `8a43b3a3-a34f-49d2-b084-2ee8ec985a8d`，节点 `10-60-166-202`，
    VG `hlvm-lvmd-vg-202`，`pool_lv=thinpool`。
- 应用 PVC 删除工作负载后仍 `Bound`，reader Pod 读回
  `cloud-hlvm-marker-20261113`（sha256 `6579db32…`）。
- **HLVM A 链路**：首次 `hlvm.io/disk:1` 只读 Pod 被分配到 `/dev/vdb`
  （HLVM VG 的 PV），暴露误写风险。已用设备插件支持的
  `HLVM_PLUGIN_EXCLUDE_BY_ID_PREFIXES=virtio-UCLOUD_DISK_VDB` 在
  `hlvm-disk-plugin` 中排除 VG 盘；rollout 后三节点 `hlvm.io/disk` 从 2 降为
  **1**，再测试只读 Pod 只拿到 `/dev/vdc` 并成功读取 512B，`vdb` 不再暴露。
  HNB 使用 B 链路 TopoLVM，不申请 A 链路；A 链路现只暴露空闲 `vdc`。

## 4. 网络恢复事件（可复现注意）

worker 被删除并重新加入后，`10-60-166-202` 的 PodCIDR 变为
`10.244.3.0/24`，但节点上 `cni0` 仍为 `10.244.1.1/24`，导致：

- 166 上新 Pod `FailedCreatePodSandBox: cni0 already has an IP address different...`；
- 旧 Pod（10.244.1.x）在跨节点路由中不可达；
- CoreDNS/kube-proxy 与 HNB 多个 Pod 出现 DNS 超时/`no such host`。

处置（已在真机执行并验证）：

1. cordon + drain 166；
2. 删除 166 上的 HLVM DaemonSet Pod 与 flannel Pod；
3. 停止 kubelet，删除 `cni0`/`flannel.1`、`/run/flannel/subnet.env`、
   `/var/lib/cni/networks/*`；
4. 重启 kubelet 和 flannel，`subnet.env` 变为 `10.244.3.1/24`，`cni0`
   自动重建为 `10.244.3.1/24`；
5. 重启各节点 kube-proxy/CoreDNS；uncordon 166；
6. 新 Pod 获得 `10.244.3.x`，DNS `postgresql`/`nats` 恢复解析；
7. 目标 Agent 的服务地址改用 ClusterIP，CoreDNS 增加
   `SSL_CERT_FILE=/var/run/secrets/kubernetes.io/serviceaccount/ca.crt`。

该事件说明：控制面原地扩缩/节点重入会改变 PodCIDR，必须同时清理 CNI
bridge/subnet，否则“节点 Ready”不代表 Pod 网络可用。

## 5. HNB 部署

- 物料：初始 HNB `0.1.9` lock `efab6188…`、Chart `73c33215…`、CLI `7d00b73d…`；
  `cluster-agent 0.1.5`（`manifestDigest 7205e710…`）。后续 HA 升级使用
  0.1.10 lock/Chart/CLI；见 `20261113-incluster-ha-failover.md`。
- 镜像：22 个 HNB 镜像（20 lock + demo-nginx v1/v2）在本地打包为
  338MiB tar，经 SSH 分发到三节点 `ctr -n k8s.io images import`，并按
  lock 的 `manifestDigest` 打 tag；无外部 registry、无 `harbor.hnb.local` DNS。
- 安装：`hnbctl install` existing-cluster / Minimal，`storage.className=hlvm-b`；
  HNB Chart 18 个工作负载全部 Running；Chart `cluster-agent` 缩放为 0，
  宿主目标改由独立 enrollment 目标 Agent 承担。
- Secret：PostgreSQL/NATS/identity/Portal TLS/conformance trust/admin 均按
  `prepare-secrets` 生成；HNB admin 登录 200。

## 6. 宿主目标 Agent

- `runtime_targets` seed `00000000-0000-4000-8000-00000000000a`
  （`host-cluster`，Kubernetes/agent）。
- 通过 `POST /resources/clusters/…/agent-enrollments` 生成单次 enrollment；
  目标 Agent（cluster-agent 0.1.5）在 `hnb-agent-default` 运行：
  - session generation 1，observer reporter 启用；
  - tunnel 使用 `ws://10.105.177.14:9443/tunnel`，exchange
    `http://10.108.132.253:8080`，ingest
    `http://10.98.251.194:8080/v1/observations`（ClusterIP，避免短名/DNS）；
  - `KUBE_API=https://10.60.131.240:6443`（VIP）；
  - 状态 PVC `hnb-agent-state` 1Gi 落在 `hlvm-b`。
- 目标最终：`FRESH / RUNNING / available=true / gen1 / rev42（后续 rev59） / nodes=3`。

## 7. HNB S3 × HLVM

- binding `73a89f53-52fe-4de9-bf0b-84354779e8a4`，target `000…00a`，
  `hnb-app/demo-live`，PVC `demo-live-data`（`hlvm-b`，1Gi）。
- deploy `f288ee66-a46a-4f2a-a4f1-e9bcf5e19b53` succeeded；目标
  Deployment 1/1、Service 创建；PVC Bound；外部
  `http://127.0.0.1:18081/` → HTTP 200；写入
  `cloud-hlvm-marker-20261113`。
- upgrade `db75f496-13d6-4cd2-b290-521c5f76453c` succeeded：镜像切到
  demo-nginx v2 digest，PVC marker 保留。
- delete `7164e76f-b429-4a07-9752-da3aad7d3e5c`：审批后 succeeded；
  Deployment 0/0、Service 删除，PVC 仍 Bound；reader Pod 读回 marker；
  binding `Deleted`，保留 `resourceUid=a0949324…`、`gen1/rev32`；目标当前 `gen1/rev59`。
- `LogicalVolume`/PV/LV 三方一致：PV `pvc-3aec865a…` → LV
  `8a43b3a3…`（thinpool），节点 166；删除后仍存在。
- 复用同一 PVC 创建第二 binding `s3-hlvm-ready`
  （`a935e1e9-ca7f-4b5a-a327-afb41fa91516`，`hnb-app/demo-ready`），
  deploy `3dc4d667-ab01-40cb-9f42-1aa20d32128f` succeeded；外部 18082
  HTTP 200；marker 同一。
- readiness 端点为 **POST `/verification`（单数）**；首次误用
  `/verifications` 得到 40300。按 binding 的 gen1/rev55 提交
  execution=succeeded、external=passed、volume=passed、observation=FRESH 后：
  `ready=true`、reasons 空、binding 状态 `Ready`；最终目标 rev59、`demo-ready` 1/1。
  删除后的 `s3-hlvm` binding 的 auto verification `resourceUid` 仍停留
  `pending`，不影响新 binding。
- Portal（等待 SPA 全量模块加载约 60s 后，通过 SPA 导航验证）：
  - `/resource/clusters` 显示 `host-cluster` Kubernetes/纳管/运行中/v1.36.6/3 节点；
    `cluster-a/b` 显示状态过期。
  - `/application/delivery` 由 lab SQL 补入 route + navigation item；输入
    `demo-ready` binding ID 后“刷新状态”显示 `Ready revision 1 execution
    succeeded observation FRESH external passed volume passed`；“删除预览”
    显示 `Deployment/demo-ready → delete`、`Service/demo-ready → delete`、
    `PersistentVolumeClaim/demo-live-data → retain`、`retainVolumes=true`、
    `dataCleanup=true`。

## 8. 未完成 / 边界

1. **HNB HA**：已由后续 0.1.10 升级闭环。CNPG 3 实例 + JetStream 3 节点；
   PG 主实例故障 RTO **15.851s**、已提交行 RPO=0；NATS 节点故障 RTO
   **12.523s**；`hnbctl upgrade --to LiteHA --backing in-cluster-ha` plan
   authorized，`--execute` run `35d5a7d6…` succeeded。仍是 3×2C/4GiB lab，
   不声明生产容量/跨 AZ RTO。见 `20261113-incluster-ha-failover.md`。
2. **VIP 入口**：`hnb-vip-route-manager` 已验证 kube-vip leader 切换（CP1→153）
   和节点路由自动跟随；当前 leader 为 `10-60-153-100`。仍是 lab route manager，
   不是云 CLB/生产 SLI；CP1 故障时需确认所有管理入口/VIP 客户端路径。
3. **独立目标**：宿主目标与平台同集群，不是 `ImportRuntimeTarget` 的独立目标；
   S2 独立目标仍需第二集群。
4. **Gateway/外部 DNS/TLS**：已安装 Traefik 3.7.18 + Gateway API 1.6.3，
   Portal 公网 HTTP/HTTPS 和 HNB HTTPRoute 应用动作已验证；TLS 为 self-signed
   或 Traefik 默认证书，受信 DNS/CA 未提供。见
   `20261113-gateway-portal-hlvm-closure.md`。
5. **Portal UI**：登录 200；等待 SPA 全量模块加载约 60s 后，集群列表和
   `/application/delivery` 均通过 SPA 导航验证（见 §7）。直接刷新/在加载中
   直连会显示“正在加载控制台/NotFound”。`/application/delivery` 已由产品迁移
   109 提供 route/navigation，不再依赖 lab SQL；SPA 全量加载耗时仍是 lab 性能限制。
6. **HLVM A 链路**：device-plugin 3/3；发现其会分配 `/dev/vdb`（HLVM VG 的
   PV）后，已通过 `HLVM_PLUGIN_EXCLUDE_BY_ID_PREFIXES=virtio-UCLOUD_DISK_VDB`
   排除 VG 盘，容量降为 1，复测只分配 `/dev/vdc` 并读取 512B。三节点 vdc
   NodeDisk/collector 3/3，`/metrics` 有心跳/容量/健康回退；virtio 无可用
   SMART 数值。见 `20261113-gateway-portal-hlvm-closure.md`。
7. **readiness**：正确 `/verification` 已使 `s3-hlvm-ready` 达到 Ready；已删除的
   `s3-hlvm` binding 的 auto verification `resourceUid` 仍为 pending，属历史
   写入顺序问题，未再回填。
8. 未测外部 backing、离线/air-gap、跨租户、Portal 的 deploy/upgrade/rollback/delete 全动作。
