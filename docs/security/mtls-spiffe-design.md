# mTLS/SPIFFE 服务身份设计与迁移计划（HARD-004 / 4.3）

> 状态：**design-only**。本文只定义身份模型和迁移顺序，不包含证书签发、sidecar 注入、现网灰度或生产授权。4.4 才实施控制面 mTLS 与 audit-only 灰度；当前 HARD-004 仍为 `blocked`，平台 `productionAuthorized=false`。

## 1. 边界与非目标

- 机器可读契约：`docs/security/mtls-spiffe-design.yaml`。
- Go 判定契约：`pkg/iam/spiffe_identity.go`，stdlib-only，无 TLS 握手、无证书解析、无网络 I/O；对应 `pkg/iam/spiffe_identity_test.go`。
- 本文证明的是“调用方身份应当如何被判定”，**不是**“mTLS 已启用”或“生产已安全”。
- 不接受 DNS 名、IP、HTTP header（`X-Forwarded-*` 等）或请求体作为服务身份来源；身份必须来自已验证的 SPIFFE Workload API/SVID。
- 没有明文降级路径：缺失或非法身份在 audit-only 中只产生 `observed` 审计事件，在 enforce 中直接 `deny`；从不产生 `bypass`。

## 2. 身份模型

唯一接受的 SPIFFE ID 形状：

```text
spiffe://{trust_domain}/ns/{namespace}/sa/{service_account}
```

默认 `trust_domain=hnb.local`，部署时可配置但禁止通配。namespace 与 service account 必须是 RFC1123 标签；额外路径段、query、fragment、userinfo、端口、大小写混用均拒绝。

稳定结果码（写入审计）：`allow` / `observed` / `deny`，原因码闭集见 YAML 契约 `policy.reasonCodes`。其中 `CONFIG_INVALID` 与 `PLAINTEXT_FALLBACK_FORBIDDEN` 使策略即使在 audit-only 模式也直接拒绝，避免“审计模式等于无策略”。

## 3. 服务身份与允许对端

| 服务 | chart | 身份 | 允许调用方 |
| --- | --- | --- | --- |
| apiserver | `apiserver` | `spiffe://hnb.local/ns/hnb-system/sa/apiserver` | platform-api, portal, operation-worker |
| platform-api | `platform-api` | `spiffe://hnb.local/ns/hnb-system/sa/platform-api` | apiserver, portal, operation-worker |
| operation-worker | `operation-worker` | `spiffe://hnb.local/ns/hnb-system/sa/operation-worker` | platform-api |
| tunnel-server | `tunnel-server` | `spiffe://hnb.local/ns/hnb-system/sa/tunnel-server` | apiserver |
| portal | `portal` | `spiffe://hnb.local/ns/hnb-system/sa/portal` | 无 |
| hnb-core-provider | `hnb-core-provider` | `spiffe://hnb.local/ns/hnb-system/sa/hnb-core-provider` | operation-worker, platform-api |

专用 ServiceAccount 尚未创建（YAML 中 `serviceAccountProvisioning: pending`）；此表是迁移目标，不表示当前集群已有这些工作负载身份。对端矩阵是闭集，未列出的服务不得因为同 namespace、同 trust domain 或同 Pod 网络而获得信任。

## 4. 证书与撤销设计

- SVID 最大 TTL 3600 秒，提前 900 秒轮换，保留 300 秒重叠窗口。
- 撤销传播目标 60 秒，但该数字目前只是设计目标，`certificate.observed=false`，没有真实测量证据。
- 轮换期间旧身份仍在重叠窗口内有效；撤销后下一次已验证握手必须失败，不允许缓存放行。
- 具体选型（SPIRE 或 Linkerd）尚未确定，`implementation.selected=null`；不能在本任务中被写成已选型或已部署。

## 5. 迁移阶段（audit-only → enforce）

| 阶段 | 模式 | 动作 | 退出条件 | 回滚 |
| --- | --- | --- | --- | --- |
| inventory | audit-only | 盘点内部调用链，发布闭集对端矩阵 | 每个服务都有 chart/namespace/专用 SA，无通配身份 | 无流量变更，保留现有授权 |
| shadow | audit-only | 注入 SVID，仅记录身份判定到审计 | 完整观察窗口无意外的 `PEER_NOT_ALLOWED`/`IDENTITY_MISSING` | 关闭 sidecar，不引入明文降级 |
| enforce-read-path | enforce | 仅对只读控制面调用强制校验 | 无授权读调用被误拒，撤销传播被观测到 | 回退到 audit-only，绝不改成匿名绕过 |
| enforce-write-path | enforce | 对 operation/写命令强制校验并退役静态内部 token | 写路径演练与审计连续性证据齐全且人工批准 | 写路径回退 audit-only，暂停 token 退役 |

当前 `migration.currentPhase=inventory`、`enforcementPromoted=false`。任何阶段提升都需要独立证据与显式审批，不能通过改 YAML 字段完成。

## 6. 失败关闭与验证口径

- 4.4 传输层切片：`pkg/iam/mtls_transport.go` 提供真实 `crypto/tls` 配置（TLS 1.3 最小版本、server 强制客户端证书链校验、client 显式 CA 链校验 + SPIFFE URI SAN 校验），并复用 4.3 的 `EvaluateSPIFFEPeer`；audit-only 对未授权身份记 `observed` 但绝不跳过证书链校验，enforce 直接使握手失败。`pkg/iam/mtls_transport_test.go` 用本地 CA 做真实握手测试。4.4 接入切片见第 8 节：入口按环境变量 opt-in，审计回调返回错误，enforce 必须提供审计回调，任何审计写入失败都会使握手按失败关闭。
- 配置错误、空身份、格式错误、trust domain 不匹配、对端未授权：audit-only 记 `observed`，enforce 记 `deny`；配置本身无效时两种模式都 `deny`。
- 门禁 `scripts/validate_security_hardening.py` 校验：Go 契约与 YAML 闭集一致、服务/chart 对应、默认 audit-only、`production.authorized=false`、无明文降级、4.4 未勾选。
- Go 测试覆盖决策契约和本地 TLS 握手，不是控制面现网链路测试；没有真实 SPIRE/Linkerd、没有 60 秒撤销传播测量、没有生产 HA 演练。

## 7. 与生产就绪的关系

本任务只闭合“设计与迁移计划”。HARD-004 仍被 T-005/T-011/T-013/T-014、security-rollout runbook、真实 IdP/mTLS/Kyverno/cosign 证据等阻塞。`production-readiness-register.yaml` 中 HARD-004 仍为 `blocked`；本任务不增加任何 `certified` 声明。

## 8. 4.4 接入切片（默认关闭）

4.4 的代码切片只做“按环境变量 opt-in 的服务端监听接入”，不是完整灰度：

- 配置来源：`pkg/iam/mtls_env.go` 的 `ServerTLSConfigFromEnv` 读取 `HNB_MTLS_MODE`、`HNB_MTLS_TRUST_DOMAIN`、`HNB_MTLS_ALLOWED_PEERS`、`HNB_MTLS_CERT_FILE`、`HNB_MTLS_KEY_FILE`、`HNB_MTLS_CA_FILE` 六个环境变量。
- 未设置任何变量：返回未启用，现有明文监听行为完全不变（`defaultEnabled: false`）。
- 任一变量非空：六个变量必须全部设置且合法；缺项、空列表项、通配/重复 peer、无效 mode、不可读 PEM 均 fail-closed 返回错误，调用方拒绝启动，不存在明文降级。
- 已接入服务端入口仅两处：`pkg/providerruntime/httpserver.go`（8 个 provider 共用的 HTTP 入口）与 `cmd/platform-api/main.go`；两者在启用时设置 `tls.Config` 并调用 `ListenAndServeTLS`，配置失败时分别返回错误 / `log.Fatalf`。
- 出站（client）侧：`ClientTLSConfigFromEnv` 复用同一组共享变量（`MODE/TRUST_DOMAIN/CERT_FILE/KEY_FILE/CA_FILE`，不要求 `ALLOWED_PEERS`），并要求单独设置 `HNB_MTLS_CLIENT_PEERS` 作为期望的服务端 SPIFFE ID 闭集（exact match）；若任一 `HNB_MTLS_*` 已设置但缺 `CLIENT_PEERS` 或缺共享变量，同样 fail-closed。已接入两处：`cmd/operation-worker/internal/driver/http.go`（`NewHTTPRunner` 未传 client 时）与 `cmd/apiserver/internal/handler/platform_client.go`（`ConfigureInternalMTLS` + `newInternalHTTPClient`，由 `cmd/apiserver/main.go` 启动时加载，失败 `log.Fatalf`）。
- 注意：client 配置是进程级 opt-in，一旦 apiserver 启用，所有经 `newInternalHTTPClient` 的出站请求（包括其调用 app-market、Prometheus 等非 HNB 服务的路径）都会使用该 mTLS 配置；这些目的端点若不在 `HNB_MTLS_CLIENT_PEERS` 中会被拒绝。完整灰度前需要按目的服务拆分 client 策略。
- Chart 侧 opt-in：`platform-api`（server 角色，`allowedPeers`）、`apiserver` 与 `operation-worker`（client 角色，`clientPeers`）三个 chart 各有一份字节一致的 `templates/_mtls.tpl`，values 中 `mtls.enabled` 默认为 `false`；关闭时不渲染任何 `HNB_MTLS_*` 变量、不挂载 `mtls-identities` 卷，现有明文行为不变。开启时模板校验 `mode ∈ {audit-only, enforce}`、精确 trust domain、非空 `existingSecret`、精确 `spiffe://{trustDomain}/ns/<ns>/sa/<sa>` peer（拒绝通配、重复、外部 trust domain、空列表），任何一项不满足即 `fail` 拒绝渲染；Secret 以只读 `defaultMode: 0440` 挂载到 `/var/run/hnb-mtls`，仅投影 `tls.crt` / `tls.key` / `ca.crt` 三个 key。审计 spool 卷同样是 opt-in（`mtls.audit.enabled` 默认 `false`，不渲染 `HNB_MTLS_AUDIT_FILE`、不挂载 `mtls-audit` 卷）：开启后校验绝对路径、不得与 `/var/run/hnb-mtls` 重叠、文件名为纯文件名、`existingClaim` 为 DNS-1123 名称；`enforce` 模式强制要求 `mtls.audit.enabled` 与非空 `existingClaim`（PVC），audit-only 在无 claim 时使用临时 `emptyDir`，否则使用指定 PVC。审计轮转同样可选：values 中的 `mtls.audit.maxBytes` / `mtls.audit.retention` 默认为空（使用 Go 默认值 64 MiB / 8 个文件），设置时必须是正整数并渲染为 `HNB_MTLS_AUDIT_MAX_BYTES` / `HNB_MTLS_AUDIT_RETENTION`，未启用 `mtls.audit.enabled` 时设置即拒绝渲染。`deploy/charts/hnb/test_mtls_values.py` 用 Helm 渲染验证默认关闭、server/client 开启渲染、审计卷渲染（emptyDir 与 PVC）、轮转覆盖变量渲染和审计卷/轮转非法配置拒绝。
- `NoPlaintextFallback` 在 env 路径固定为 `true`。审计回调签名是 `func(MTLSAuditEvent) error`：audit-only 未配置文件时经 `iam.MTLSLogAudit` 写进程日志；配置 `HNB_MTLS_AUDIT_FILE` 时由 `iam.OpenMTLSAuditFromEnv` 打开仅追加的 JSONL spool（`hnb.mtls-audit/v1`，每条记录 `fsync`、文件模式 0600、拒绝相对路径/目录/符号链接、并发写入按行原子），同时镜像到日志。enforce 模式必须提供审计回调且 `OpenMTLSAuditFromEnv` 要求设置 `HNB_MTLS_AUDIT_FILE`；任一审计写入失败都会传播到 TLS 握手并按失败关闭。四个接入入口（providerruntime、platform-api、apiserver、operation-worker）都改为先选审计回调再构造 TLS 配置。该 spool 会按大小轮转并保留有界数量：下一次写入会超过 `HNB_MTLS_AUDIT_MAX_BYTES`（默认 64 MiB，环境变量可覆盖）时，先 `Sync`/关闭当前文件，重命名为可排序的唯一文件名（`<base>.<UTC 时间戳>.<纳秒>Z[.counter]`），对目录 `fsync`，以 `O_EXCL` 新建 0600 后继文件并再次 `fsync` 目录，随后只清理匹配自身命名模式且超出 `HNB_MTLS_AUDIT_RETENTION`（默认 8，环境变量可覆盖）的轮转文件（不触碰无关文件，匹配到的符号链接/非普通文件直接拒绝）。任何轮转或清理失败都会永久将 sink 标记为失败关闭并传播到握手；两个覆盖变量必须是正整数，且未设置 `HNB_MTLS_AUDIT_FILE` 时设置即拒绝启动。该 spool 仍只是本地文件，不是 `security_audit_events` 行（TLS 握手没有可绑定的租户/主体），也没有集中采集或日志管道投递。
- 仍未做：其余控制面出站调用方（platform-api 当前没有出站 HTTP 调用点；apiserver 进程级 client 仍覆盖非 HNB 端点）、证书签发/轮换（SPIRE/Linkerd 未选型）、专用 ServiceAccount、sidecar/Workload API、审计文件集中采集/集群实际创建 PVC 并挂载并验证轮转、集群中打开 chart 开关、真实 audit-only 观察窗口；`rolloutSlice.enabledInCluster=false`、`rolloutSlice.chartWiring.defaultEnabled=false`、`rolloutSlice.auditPersisted=false`，4.4 复选框保持未勾。
