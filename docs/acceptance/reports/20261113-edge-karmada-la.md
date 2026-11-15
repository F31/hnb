# 边缘节点 `165.154.162.78` 与 Karmada lab（2026-11-13）

- 状态：**partial（lab；Karmada Pull、karmada-provider live、HNB 多目标应用到 host/edge 已验证；生产 HA/外部 backing/离线未认证）**。
- 目标：清理失败的 `hnb-ext` 第二套平台，保留外部 PostgreSQL/NATS；把洛杉矶主机作为 HNB 边缘 KubernetesTarget；在主机集群安装 Karmada 控制面并把边缘节点以 **Pull** 方式纳为成员；把 `karmada-provider` 真正部署并跑通应用下发；让同一个 `kubernetes-provider` 按 HNB binding 的 target 路由到 host/edge。
- 边界：单台 2C/2GB 洛杉矶主机，不是生产 HA；Karmada 控制面为 lab 单控制面；Pull agent 经边缘侧反向 SSH/Karmada local forward 出站。

## 1. hnb-ext 清理（保留外部数据面）

- `hnb-ext` 全部 Deployment 先 scale 到 0，证据（Secrets、workloads、events、Pod 日志）保存到 `/root/hnb-cloud/backup-hnb-ext-20261113/`。
- 删除 `hnb-ext` namespace 及孤儿 `hnb-ext-cluster-agent-*` ClusterRole/ClusterRoleBinding。
- 外部 PostgreSQL 16 与 NATS 2.11.1 保持 active，外部数据未删除；关闭临时 `15432/25432` PG 反向代理。
- 清理后 `hnb-system` 保持健康，CNPG `3/3`、NATS `3/3`；本轮新增 `karmada-provider` 与 `provider-bootstrap-refresher` 后为 `36 Running + 1 Completed`，host target 与独立 kind target 均 `FRESH`。
- `hnb-ext` 仍以 external backing 状态保留为**未闭环**；本轮不宣称外部 backing/生产 HA。

## 2. 边缘节点

| 项 | 值 |
|---|---|
| 主机 | `165.154.162.78`（内网 `10.11.100.120`），UCloud 洛杉矶 |
| OS / 资源 | Ubuntu 24.04，2C / 1965 MiB，35 GiB 可用 |
| Kubernetes | k3s `v1.36.4+k3s1`，单节点 |
| 组件 | `traefik/servicelb/metrics-server` disabled |
| HNB target | `47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc` / `edge-165-la` |
| 观测 | `RUNNING/ACTIVE/HEALTHY/CONNECTED/FRESH`，`1` node，`2C / 2 GiB` |
| Agent | `cluster-agent@sha256:7205e710…`，enrollment `f0e9e3d9…`，公网 `ws://117.50.198.124/tunnel` |
| 目标 API 通路 | 边缘→云 CP1 reverse SSH `16449`；HNB 使用 `https://10.60.131.187:16449` |

`KUBE_API` 在 pod 内使用 in-cluster ServiceAccount；HNB 侧 kubeconfig 使用独立 edge kubeconfig。边缘 API 的 `6443/32072` 对公网不可达（UCloud 侧过滤），实际访问经隧道。原 `16447` 反向转发出现陈旧 sshd 监听，已改为 `16449` 并同步更新云侧 `hnb-edge-api-proxy.service`、Karmada Cluster endpoint 与 edge kubeconfig。

## 3. Karmada lab

- Karmada operator `v1.18.2` 安装到 host cluster `karmada-system`；Karmada CR `hnb-karmada` `Ready=True`。
- 控制面组件：Karmada apiserver（kube-apiserver `v1.35.2`）、etcd `3.6.8-0`、controller-manager、scheduler、webhook、aggregated-apiserver、kube-controller-manager 均 `Running`；metrics-adapter 由 operator 默认创建 2 副本。
- Karmada apiserver NodePort `32072`；边缘通过 reverse SSH local forward `127.0.0.1:32072` 访问，公网不可达。
- 成员：`edge-165-pull`，`v1.36.4+k3s1`，`MODE=Pull`，`READY=True`，`CompleteAPIEnablements=True`；集群 ID 为边缘 k3s 的 `732db071…`，APIEndpoint 为 agent 本地的 `https://127.0.0.1:6443`。
- Pull 注册：
  - 在 Karmada 控制面创建/补齐 `kube-public/cluster-info`、匿名/`system:bootstrappers:karmada:default-cluster-token` 读取 RoleBinding、`system:node-bootstrapper` ClusterRoleBinding。
  - `karmadactl register` 在边缘执行成功；手动批准 `agent-rbac-generator-edge-165-pull*` 与 `edge-165-pull-*` CSR 后，`karmada-agent` 部署到边缘。
  - 边缘 `karmada-agent` 使用 `hostNetwork=true`（访问 host 上的 `127.0.0.1:32072` local forward），Deployment 改为 `Recreate` 避免 hostNetwork 8080 端口滚动冲突。
  - 手工 RBAC 已固化为 `scripts/lab/prepare-karmada-pull-bootstrap.sh`；在现有 Karmada 上幂等 apply 四个对象均 `unchanged`。脚本明确标注 `rbac-generator -> cluster-admin` 仅限 lab，生产须替换为最小权限。
- Pull 传播验证：`edge-demo/pull-app` Deployment `1/1 Running`；`ResourceBinding pull-app-deployment` `SCHEDULED=True`、`FULLYAPPLIED=True`，aggregated status `readyReplicas=1`。
- 原 Push 成员 `edge-165-la` 已删除；`edge-hello`/`provider-app` 旧策略与资源已清理，避免与新 Pull 成员混淆。

## 4. `karmada-provider` live 闭环

- 镜像：`harbor.hnb.local/hnb/karmada-provider:nats-repl-20261113`（含更新路径 label 保留修复、`NATS_STREAM_REPLICAS`），已通过 containerd 预载到三台管理节点；Harbor 的 `harbor.hnb.local` 在节点侧不可解析，因此本轮未使用节点直接 pull。
- Deployment `hnb-system/karmada-provider` `1/1`：挂载 `hnb-karmada-kubeconfig`、`hnb-platform-nats` 与 `hnb-nats-tls`，配置 `KARMADA_KUBECONFIG`、NATS 账号与 mTLS 文件。
- 实际验证：
  - NATS JetStream `KARMADA` 消费 backlog，日志出现 `propagate: edge-demo/pull-app ... names=[edge-165-pull]`；PropagationPolicy 已存在时再次更新成功，Karmada 自动注入的 `propagationpolicy.karmada.io/permanent-id` label 被保留。
  - `pull-app` 的 `ResourceBinding` `True/True`，边缘 Deployment `1/1`。
  - 成员状态 producer `hnb.karmada.members` 在 `observed_at=2026-11-13T09:00:46Z` 发布 `edge-165-pull` `Ready=True`、`nodeSummary 1/1`；此前 `edge-165-la` 为 Push 阶段证据。
- **NATS lab 修复**：`KARMADA` stream 原为 `replicas=1`，只在 `nats-0` 可见。新增 `NATS_STREAM_REPLICAS` 后把 stream 更新到 `replicas=3`；重启 `nats-2` 后，`nats-0/1/2` 三台直连均可 `js.Publish`。provider 已去掉 `nats-0` pin，改为 `NATS_URL=nats://nats:4222`，成员状态发布无错误。12:22:34Z 删除当前 stream leader `nats-0` 后，12:22:34.9Z leader 切到 `nats-1`，`nats-0` 12:22:47Z 恢复 Ready；随后 `nats-0/1/2` 三台继续 publish（seq 601/602/604），provider 与 operation-worker 无错误日志。另做 quorum loss 演练：12:49:09Z 将 StatefulSet 缩到 1（只剩 `nats-0`），`KARMADA` publish 返回 `no response from stream`，provider 记录一次 member-status 失败；12:49:23Z 恢复 3 副本，12:49:36Z 全 Ready，随后三台 publish seq 660/661/662，序列从 659 连续恢复。未做长期积压/持续读写，因此仍不是生产 NATS HA 认证。
- **operation-worker 凭据续期**：新镜像 `@sha256:84f28426…` 在启动时对每个已配置 tenant 做一次 `TokenForTenant` 预热，使空闲 worker 也持续续期约 60s 的 service credential。运行后 `service_credentials` 在 09:34:26Z 正常刷新，未再出现 idle 后首次操作失败。
- **bootstrap 重启恢复**：新增 `scripts/lab/refresh-provider-tokens.sh`，通过 admin 登录、发现 active service identity、签发 50s 凭据、更新 `hnb-provider-tokens`、重启 operation-worker。实机执行后 3/3 worker Ready；`service_credentials` 在 13:07:12Z/13:07:18Z 由重启后的 worker 重新签发，无 credential rejected。
- **自动 bootstrap 刷新（lab）**：新增 `cmd/provider-bootstrap-refresher` 和 `deploy/lab/provider-bootstrap-refresher.yaml`，每 25s 发现 active service identity、签发 50s default/tenant B 凭据并 patch `hnb-provider-tokens`；不需要重启 operation-worker。实机重启 operation-worker 后 default + tenant B warmup 均成功，Secret 保留 `kubernetes`/`lifecycle`/`kubernetes-tenant-b`。该组件读取 `hnb-admin`/`hnb-tenant-b-admin` Secret，仅限 lab；生产 secret 管理/轮换策略仍未闭环。
- Chart 增加 NATS 客户端 TLS 支持：`nats.existingClientTLSSecret`，挂载 `ca.crt/tls.crt/tls.key` 并注入 `NATS_CA_FILE/NATS_CERT_FILE/NATS_KEY_FILE`；新增 `test_karmada_provider_requires_kubeconfig_and_wires_nats_tls` 渲染测试。

## 5. HNB 应用多目标下发（lab：host + edge）

- apiserver 在 `applicationDeliverySteps` 的每个 step inputs 中注入 binding 的 `target_id`；`kubernetes-provider` 新增 `MultiExecutor`，按 `DEFAULT_TARGET_ID` 和 `TARGET_KUBECONFIG_DIR/<target-id>/kubeconfig` 选择客户端。
- host target `00000000-0000-4000-8000-00000000000a` 映射到 provider 的 in-cluster default client；edge target `47f3334e-54d1-5e6f-9bad-edb6fa4bbbfc` 通过 Secret `hnb-edge-target-kubeconfig` 挂载到 `/var/run/hnb-targets/47f3334e-…`。
- provider 以 `hostNetwork=true` 访问 `https://10.60.131.187:16449`，避免 pod 网络到边缘隧道的 TLS 超时；Chart 增加 `targetKubeconfigs`、`defaultTargetId`、`hostNetwork`，为每个 target 生成 volume/volumeMount。
- edge target 不再使用 admin kubeconfig：边缘 `hnb-app` 创建 ServiceAccount `hnb-kubernetes-provider`、命名空间 Role/RoleBinding（仅 Deployment/ReplicaSet、Service/Pod/PVC/Secret/ConfigMap、HTTPRoute）和 token Secret；provider 挂载该受限 kubeconfig。host target 继续使用 release 的 `hnb-kubernetes-provider` ServiceAccount + executor Role。
- target kubeconfig 已支持热加载：provider 每次请求检查 `/var/run/hnb-targets/<uuid>/kubeconfig` 的 mtime/size，变化时重建 client，无需重启。live 验证：创建新 SA token Secret 并替换 `hnb-edge-target-kubeconfig`，等待 Secret volume 同步后删除旧 token Secret；edge binding `12bb9d4e-8fda-452e-abba-8413efbbbd3b` 的 deploy Operation `91dc5794-9b99-47ef-b9fc-f0b498d9ed38` 仍 succeeded，`edge-hot-app` 1/1、Service `edge-hot-svc` `10.43.214.238:80`；测试 delete Operation `c5c82a6e-7b67-4faa-ba10-22fab9090975` 后缩到 0/0。
- 实际验证（同一 provider，连续 host/edge）：
  - host binding `d7e5ea16-ed8d-4aab-a215-c9424a187e65`（`host-mt`）deploy Operation `ae221486-af18-4013-8543-dbeab6e5bbbb` succeeded；`hnb-app/host-mt-app` 1/1，Service `host-mt-svc` `10.101.123.206:80`；delete Operation `70c2200f-c03c-436f-976c-feb9fedff9bd` succeeded，Deployment 缩到 0/0。
  - edge binding `4c58a002-4542-4c5a-ab7b-7b8dd123bfa3`（`edge-mt`）deploy Operation `1c05ee26-ad3c-4ed5-bf1f-aa9d22d252ca` succeeded；边缘 `hnb-app/edge-mt-app` 1/1，Service `edge-mt-svc` `10.43.98.200:80`；delete Operation `ee6e78e7-beae-4253-8dcd-b5efb4e4306d` succeeded，Deployment 缩到 0/0。
  - 受限凭据复验：edge binding `262bce92-9029-43ed-859f-fe3e24b225fe`（`edge-rbac`）deploy Operation `7de0d888-5c4f-402f-bb18-7dfdb72d4812` succeeded，`edge-rbac-app` 1/1、Service `edge-rbac-svc` `10.43.116.225:80`；delete Operation `0ca6c468-8b92-43fe-8b64-200c2d34134a` succeeded，Deployment 缩到 0/0。
- **在线镜像拉取（lab OCI registry mirror）**：在 `lab-system` 部署 `registry:2`（PVC `lab-registry-data` 5Gi、NodePort `30500`），三台管理节点写入 `/etc/containerd/certs.d/harbor.hnb.local/hosts.toml`，把 `harbor.hnb.local` 的 pull 端点指向 `http://10.60.131.187:30500`；containerd 已配置 `config_path`，无需重启。
  - 先在 153/202 节点直接 `ctr pull --hosts-dir` 验证 OCI 拉取；再创建唯一镜像 `harbor.hnb.local/hnb/lab-pull-run:online2`。
  - host binding `e7d84e75-…` deploy Operation `16290c9f-4546-43a4-a53d-f95a1f804053` succeeded，`host-online2-app` 1/1；kubelet 事件 `Pulling image ... online2` → `Pulled ... in 52ms`，证明 provider→kubelet→lab registry 的在线拉取链路。
  - 这是 lab mirror，不是 Harbor 在线拉取：registry 是 HTTP/无认证/单 RWO PVC，edge 节点未配置；生产 Harbor 仍需 DNS/TLS/HA/mirror 方案。
  - 两个 release 的 host 资源在 host 集群、edge 资源在边缘，互不串台；原 `hnb-app/edge-hnb-app` 1/1 保持。
- 对既有 `a45ed10a…/edge-hnb-app` 的 deploy 重试 Operation `282c2a7a…` 已到达 edge，但因既有 Deployment 缺少 takeover 身份返回 `RESOURCE_CONFLICT`；这是既存资源的 fencing 行为，不是 target 路由失败。

### 5.1 HNB API tenant B 全链路（lab alias target，已归档）

- 通过 API 创建 tenant `tenant-b`（`0261ce06-c150-4074-a571-55c787223b6c`）、workspace `default`（`e013022e-1246-4d27-a336-99b554b35058`）和用户 `tenant-b-admin`；lab DB 复制 default 的 active authorization policy/scoped admin role，并建立 tenant B membership/scoped binding。
- 用户用普通 `POST /api/v1/auth/login` 登录，`/session/bootstrap` 返回 `selectedTenantId=0261ce06…`，不是 lab 自签 token。
- tenant B 独立 target `b2000000-0000-4000-8000-00000000000b`（`edge-tenant-b`）指向同一个 edge 集群，使用 `hnb-app-b` 命名空间级 SA/Role 和独立 kubeconfig Secret；provider 增加 target 挂载并把 `ALLOWED_NAMESPACES` 扩为 `hnb-app,hnb-app-b`。该 target 是 **lab alias**，不是独立边缘 agent enrollment。
- 创建 tenant B service identity `3dbdf600-f20b-4b51-a801-9f592b2848bb`，audience `hnb-kubernetes-provider`；operation-worker `RUNTIME_PROVIDERS` 增加 tenant B 的 `identityId/subjectId/bootstrap tokenFile`，运行期通过 `TokenForTenant` 取凭据。
- 最终 binding `74b3bf52-44ec-49d7-b51d-66ed3780f0c9`（`tenant-b-api2`）deploy Operation `d6e7e8b7-2eb8-44ed-838b-cb52a6653997` succeeded，2/2 steps；边缘 `hnb-app-b/tenant-b-api2` 1/1，Deployment UID `6ca6c0a8-ce5b-4e73-b8d2-3fb4c47595ce`，Service `10.43.103.106:80`。
- 调试中确认两个问题：旧 provider 身份 ID 与当前 `service_identities` 不一致会导致启动预热 `service credential rejected`；旧 operation 消息会在新操作前重放并造成 `RESOURCE_CONFLICT`/旧镜像重建。修正当前 identity ID、刷新 default + tenant B bootstrap 后通过。失败的旧 `tenant-b-api` 已清理，未计入结论。
- tenant admin 路由已加最小作用域：非 `default` tenant 的 `GET /tenants` 只返回自身，`GET/PATCH/DELETE/配额/分配/workspace` 对异租户返回 404，创建 tenant 仅 `default` platform tenant 允许；新增 DB 集成测试覆盖 list/get/create。
- 该 alias target 已通过 delete Operation `2dfcdd78-1b2c-4c6f-8047-7060d848e0ad`（2/2 succeeded）删除 tenant 应用；target 置为 `is_active=false`/`TERMINATED`，provider 的 alias kubeconfig 挂载已移除，历史 binding/operation 保留审计。当前 tenant B 使用 5.2 的独立 kind target。


### 5.2 tenant B 独立 kind target enrollment / FRESH / deploy

- 新建独立 kind 集群 `hnb-tenant-b-target`（v1.36.4、1 node），与 edge 和默认 tenant kind target 均不同；kind API 端口经 WSL→CP1 reverse SSH `16447`、CP1 `socat 16448` 暴露为 `https://10.60.131.187:16448`。
- 用 tenant B 普通 token 注册 kubeconfig Secret `hnb-tenant-b-target`（`local-aes`、tenant B scope），再提交 `ImportRuntimeTarget` intent；最终 target `31fa5459-9a4b-5344-bef4-1b7ce697f057`（`kind-tenant-b-target`）属于 tenant B/workspace B。
  - `ImportRuntimeTarget` operation `3af23267-2ae0-4026-a066-b3c77e39886d` succeeded，1/1；早期 `cc5d0a8f…` 因 tenant UUID 拼出的 step idempotencyKey 超过 128 字符被 isolated，`93e620ab…` 因缺 tenant B lifecycle credential 失败，均已在修正后重跑。
- 创建 tenant B lifecycle service identity `c8a91556-deb2-44f6-a6fc-41ba50df659f`（audience `hnb-runtime-target-lifecycle-provider`），operation-worker 增加 `lifecycle-tenant-b` binding；init container 同时 stage default/tenant B 的 kubernetes 与 lifecycle bootstrap（修正过只 stage tenant B 导致 default warmup unavailable 的问题）。
- 通过 `POST /api/v1/resources/clusters/31fa5459…/agent-enrollments` 生成单次 enrollment `8bbf3672-69b9-49d7-bacd-886bb8b776e5`，在独立 kind 部署 `hnb-agent-tenant-b/hnb-cluster-agent`（0.1.5）。
  - Agent 使用 tenant B/target C 完成 exchange，观察上报成功；target `FRESH`、`ACTIVE`、`CONNECTED`、observation revision 持续增长（至少 rev14）。
  - Agent tunnel 仍周期性 `unexpected EOF`，但 observation/FRESH 不受影响；这是 lab 网络限制，不能据此宣称生产 tunnel。
- 该 agent 为读取 0400 enrollment Secret，lab 以 root 运行；生产必须改为受限 init staging 或等价 owner-only 机制。
- Provider 挂载 target C kubeconfig `/var/run/hnb-targets/31fa5459…`；tenant B binding `8cbf7029-f47f-43bd-ae8c-d9bde765de21`（`tenant-b-kind-app`）deploy Operation `2608a68f-3d69-458c-b4a9-26af593501b8` **succeeded 2/2**。
  - 独立 kind `hnb-app-b/tenant-b-kind-app` 1/1，Service `10.96.207.234:80`；镜像 `harbor.hnb.local/hnb/demo-nginx:v2`。
- 结论：tenant B 现在有独立 target enrollment/agent freshness，不再依赖同一 edge 的 stale-threshold alias；edge alias 已归档且不再挂载到 provider。


### 5.3 真实 Harbor TLS 在线拉取（lab，单实例）

- 复用 WSL 上真实 Harbor（project `hnb` public，TLS 443）；通过 WSL→CP1 `ssh -R 16543`、CP1 `socat 10.60.131.187:16443` 暴露给管理节点。
- 三台管理节点 `/etc/containerd/certs.d/harbor.hnb.local/hosts.toml` 指向 `https://10.60.131.187:16443`，`skip_verify=true`；节点 `/etc/hosts` 增加 `10.60.131.187 harbor.hnb.local`。旧 lab mirror hosts 已备份到节点 `/tmp/hosts.toml.lab-mirror`。
- `ctr --hosts-dir /etc/containerd/certs.d` 从 Harbor TLS 拉取 `harbor.hnb.local/hnb/demo-nginx:1.27-alpine` 成功。
- HNB host binding `ccbd2c0a-90ae-4481-9d27-cd50aa4bf457` deploy Operation `d92a8d72-6397-4d89-9de1-acba3e311fad` succeeded 2/2；`hnb-app/harbor-live` 1/1。
  - kubelet 事件：`Pulling image ... demo-nginx:1.27-alpine` → `Successfully pulled ... in 695ms`，大小 20984244 bytes，证明 provider→kubelet→真实 Harbor TLS 的在线拉取。
- 边界：单实例 Harbor、反向隧道、`skip_verify=true`、Harbor 项目 public；未做 Harbor HA/受信证书/机器人凭据/edge 节点，不能据此宣称生产 Harbor。


## 6. 代码与 Chart

- `cmd/apiserver/internal/handler/application_actions.go`：
  - 把 binding `target_id` 注入主 workload、Service、HTTPRoute 及 delete 步骤 inputs；provider 在校验资源输入前剥离该键。
- `cmd/apiserver/internal/handler/tenant_admin.go` + `tenant_integration_test.go`：
  - 非 `default` tenant 的 tenant 管理路由限制为自身租户；`default` 保留 platform tenant 能力；新增 list/get/create 隔离测试。
- `cmd/platform-api/internal/store/operations.go` + `step_key_test.go`：
  - 长 tenant/intent step idempotency key 仍有界化为 `step:<sha256>`，避免 tenant UUID + 长 key 超过 worker 128 字符限制；live platform-api 更新为 `tenant-onboarding-20261113`。
- `cmd/kubernetes-provider/internal/provider/reloading.go` + `main.go`：
  - `ReloadingMultiExecutor` 按 target 目录扫描，kubeconfig mtime/size 变化时重建 client；删除的 target 自动移除；路由仍按 `target_id`。
  - 新增 tenant 级凭据布局 `<target-id>/tenants/<tenant-id>/kubeconfig`、`DEFAULT_TENANT_ID`、`TARGET_TENANT_ISOLATION`；隔离开启时非默认 tenant 缺失凭据直接拒绝，默认 tenant 使用 target-level 凭据。Chart 增加 `targetKubeconfigs[].tenantId` 挂载与渲染测试。
  - provider 级 live 验证：为 edge `hnb-app-b` 创建命名空间 SA/Role 和 tenant-b kubeconfig，使用 lab 身份私钥签发的 tenant-b service token 直接调用 provider；`deploy` 返回 succeeded，`hnb-app-b/tenant-b-app` 1/1（Deployment UID `bae7b516…`，executionAttempt `85c9ab4b…`）。
  - live apiserver 已更新为 `harbor.hnb.local/hnb/apiserver:tenantadmin-20261113`，tenant B 普通登录后 `GET /tenants` 仅返回自身，异租户 GET 返回 404，tenant B 创建 tenant 返回 403。
  - 反向验证隔离开启时，同一 tenant-b token 对没有 tenant-b 凭据的 host target 返回 `target ... has no credential for tenant "tenant-b"`（executionAttempt `fc1fffa5…`），未落到默认 client。
- `cmd/kubernetes-provider/internal/provider/multi.go` + `main.go`：
  - 新增 `MultiExecutor`，按 canonical UUID 路由到 default/target executor；未知 target 返回 `INVALID_REQUEST`。
  - 启动时扫描 `TARGET_KUBECONFIG_DIR`，每个 target 目录必须是 canonical UUID；`DEFAULT_TARGET_ID` 校验 UUID。
  - `NewHandler` 接受 `ExecutorAPI` 接口；不改变原有单 target 调用。
- `deploy/charts/hnb/charts/kubernetes-provider/`：
  - 新增 `targetKubeconfigs`、`defaultTargetId`、`hostNetwork` 和 `TARGET_KUBECONFIG_DIR`；每个 target 使用独立 Secret volume，挂载路径为 `/var/run/hnb-targets/<target-id>`。
- `cmd/karmada-provider/main.go`：
  - 支持 `KARMADA_KUBECONFIG`（回退 `KUBECONFIG`/in-cluster 并告警）。
  - 支持 NATS 账号文件与 mTLS 文件、成员状态 producer（`hnb.karmada.members`）。
  - 信号处理会取消上下文并停止 consumer。
- `cmd/karmada-provider/internal/provider/propagator.go`：
  - 支持 `ClusterNames`（优先于 labels）、`propagateDeps`、空选择器不生成无效 affinity。
  - 新增单测 `propagator_test.go`。
- `deploy/charts/hnb/charts/karmada-provider/`：
  - 必须提供 `karmada.kubeconfigSecret`；挂载 `/etc/hnb-karmada/kubeconfig`。
  - 增加 `KARMADA_MEMBER_STATUS_INTERVAL`、NATS TLS 挂载与 schema/value 项。
- `scripts/lab/refresh-provider-tokens.sh`：固化 bootstrap 过期后的“重签 + 更新 Secret + 重启 worker”恢复路径；不打印凭据值。脚本保留已有 `kubernetes-tenant-b` key，并可通过 `TENANT_B_ADMIN_PASSWORD`/`TENANT_B_IDENTITY_ID` 一并重签 tenant B；实机运行后 3/3 worker Ready、无预热拒绝。
- `cmd/provider-bootstrap-refresher/main.go` + `deploy/lab/provider-bootstrap-refresher.yaml`：自动刷新 default/tenant B 的 kubernetes + lifecycle bootstrap；每 25s 运行，使用 ServiceAccount 只读 admin/tenant Secret 并只 patch provider Secret；提供 `RUN_ONCE` 供单次验证。
- operation-worker live `RUNTIME_PROVIDERS`：在已有 default `serviceIdentities` 上增加 tenant B 的 `identityId`、`subjectId`、`kubernetes-tenant-b` bootstrap file；init container 同步 stage 该 key。默认 identity ID 已修正为当前 active `service_identities` 记录。
- `scripts/lab/import-image-to-nodes.sh`：固化本次手工预载流程（每节点 privileged Pod + hostPath + `ctr images import/tag`），并清理 import Pod；脚本仅解决 Harbor DNS 不可达时的 lab 预载，不是在线 pull。
- 验证：`gofmt`、`go vet ./...`、`go test -count=1 ./...`（`cmd/karmada-provider`）通过；新增 chart 渲染测试通过；Minimal profile 渲染测试通过。

## 7. 限制与风险

1. **非生产 HA**：洛杉矶单机 2C/2GB，Karmada 控制面单控制面；不能据此宣称生产多集群/边缘 HA。
2. **Pull 仍为 lab**：`karmada-agent` 依赖 hostNetwork 和 `127.0.0.1:32072` local forward；Karmada operator 未内置 bootstrap RBAC/cluster-info，需手工补齐；生产应使用受控 bootstrap 与证书轮换。
3. **多租户仍为 lab**：host/edge 已使用命名空间级 ServiceAccount/RBAC，target kubeconfig 支持热加载；tenant B 已通过普通 HNB 登录、tenant-scoped provider/lifecycle service identity、独立 kind target enrollment/agent FRESH 和 HNB API binding/operation 完成独立 `hnb-app-b` deploy；旧 edge alias 已归档。但 tenant/role/policy 供给仍靠 lab DB seed，kind agent tunnel 仍重连，生产 tenant target enrollment、quota 隔离、target 离线降级和自动化 onboarding 仍未闭环。
4. **镜像分发**：管理节点已通过 CP1:16443 反向隧道从单实例真实 Harbor TLS 完成 ctr + kubelet 在线拉取（`harbor-live`，695ms）。但隧道依赖 WSL Harbor、使用 `skip_verify=true` 和 public project，edge 节点未配置，Harbor HA/受信证书/机器人凭据仍未闭环；旧 lab mirror 配置已备份，不能把该 lab 路径当作生产方案。
5. **服务凭据**：operation-worker 已加入启动预热并验证运行期续期；手工恢复脚本仍保留；lab 已部署 `provider-bootstrap-refresher` 每 25s 刷新 default/tenant B bootstrap，并实测 operation-worker 重启无手工刷新、无 warmup 拒绝。生产仍需外部 secret 管理、最小权限和轮换策略，不能把 lab Secret 读取模式当作生产方案。
6. **NATS JetStream**：stream 已从 replicas=1 提升为 3；重启 nats-2 后三台均可发布，provider 恢复使用 `nats://nats:4222`；单节点 `nats-0` leader 故障在约 1s 内切到 nats-1、约 13s 恢复。另在 1/3 副本时验证 publish 因无 quorum 被拒绝，恢复 3/3 后序列连续恢复；独立 `HNB_SOAK` stream 完成 2000/2000 条发布+消费（replicas=3，88.2s）。未做多小时/持续混合负载，生产 NATS HA 仍未认证。
7. **网络/安全**：边缘 API/Karmada API 依赖边缘主动建立的反向 SSH；公网入口被过滤；Karmada admin/edge kubeconfig 与 enrollment secret 仍是 lab 手工 0600 文件。
8. **外部 backing**：`hnb-ext` 已清理，外部 PG/NATS 保留但未作为生产 backing 闭环；无故障切换/RPO/RTO。

## 8. 结论

边缘节点已成为 HNB `KubernetesTarget` 并保持 `FRESH`；Karmada v1.18.2 **Pull** 成员 `edge-165-pull` Ready，`pull-app` 经 Pull agent 在边缘 1/1 Running；`karmada-provider` 已部署并验证创建/更新策略（保留 immutable label），能消费 NATS backlog。HNB 应用动作已通过同一 provider 的 `target_id` 路由在 host 与 edge 两个目标上分别创建/删除 Deployment+Service，且 edge 使用命名空间受限 ServiceAccount 再次通过 deploy/delete，target kubeconfig 在 token 轮换后热加载成功。进一步用 tenant B 普通登录 + tenant-scoped service identity 完成 HNB API binding/operation 到 `hnb-app-b` 的 deploy，证明租户级 API→operation-worker→provider→edge 凭据链路。lab 在线 OCI 拉取已通过本地 mirror 完成 provider→kubelet 实测；lab 自动 bootstrap 刷新已部署并完成 operation-worker 重启验证。tenant B 已使用独立 kind target 完成 enrollment/agent FRESH 和应用 deploy，旧 edge alias 已归档；管理节点已通过单实例真实 Harbor TLS 完成在线拉取（Harbor HA/受信证书/edge 分发未认证）；生产 bootstrap secret 管理、生产 tenant onboarding、NATS 多小时混合负载、外部 backing 和离线自治仍未认证。
