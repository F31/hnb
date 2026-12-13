# HNB 可观测性接线（HARD-007 / 7.1–7.5）

## 范围

本文件描述 **SDK、Collector 接线、后端 values、SLO 定义与 burn-rate 告警**（R0 任务
7.1–7.5）：控制面四个入口和 providers 的 HTTP 请求获得 OTel server span，W3C
`traceparent` 与历史 `X-Trace-Id` 都能延续上游 trace；`deploy/monitoring/` 提供上游
charts 的 HA/retention values、机器可读 SLO 定义和由 SLO 派生的 burn-rate 告警。

`deploy/charts/hnb` 本身仍只渲染 OTLP 环境变量，**不安装** Collector、Tempo、
Prometheus、Grafana 或 Loki。后端是独立 release，由运维按本文件的值文件安装。

它**不**声称完成：

- 7.4/7.5 只交付 **SLO 定义、burn-rate 告警定义与静态门禁**，两者仍是
  `proposed`，G0.5 未批准；7.6–7.7（告警演练与证据报告）未完成。
- 真实集群安装、真实 Collector trace 采集、真实保留期回收与查询验证。

## 运行模式

`pkg/observability` 的默认配置是 **no-op**：没有 endpoint 时不构造 exporter、不启动 batch
goroutine、不发网络请求。这不是错误降级，而是未接 Collector 组件的正常状态。任何测试、
laptop 或 Minimal 安装因此都可以在零外部依赖下运行。

设置了 endpoint 且没有 `HNB_OTEL_ENABLED=false` 时，`Init` 构造 OTLP/gRPC exporter 和
`BatchSpanProcessor`；exporter 构造失败会直接返回错误，进程启动失败，而不是静默丢数据。
采样比例来自 `OTEL_TRACES_SAMPLER_ARG`，非法值回退为 1（全采），不会把 trace 全丢掉。

| 变量 | 用途 | 默认 |
| --- | --- | --- |
| `HNB_OTEL_ENABLED` | 总开关；`false` 优先于任何 endpoint | `true` |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | OTLP/gRPC 地址，允许 `http://host:4317` 或 `host:4317` | 空（no-op） |
| `OTEL_EXPORTER_OTLP_INSECURE` | gRPC 是否明文；集群内 Collector 用明文 headless Service | `true` |
| `OTEL_TRACES_SAMPLER_ARG` | 头采样比例，0–1 | `1` |
| `OTEL_SERVICE_NAME` | `service.name` 资源属性 | `hnb-unknown` |
| `OTEL_SERVICE_VERSION` | `service.version` | `dev` |
| `OTEL_DEPLOYMENT_ENVIRONMENT` | `deployment.environment` | `unknown` |
| `HNB_OTEL_EXPORT_TIMEOUT` | 单次导出/flush 超时 | `5s` |

## Chart 用法

```yaml
global:
  observability:
    enabled: true
    endpoint: hnb-otel-collector:4317
    insecure: true
    sampleRatio: 1
    environment: staging
    serviceVersion: 1.0.0
```

`hnb.otelEnv` helper 只在这两个值都存在时渲染环境变量；保持 `enabled: false` 或只填
endpoint 都可让 chart 的输出与改造前完全一致（no-op）。`OTEL_SERVICE_NAME` 由各子 chart
名字生成，不依赖镜像内的硬编码。helper 的定义按子 chart 各存一份（内容相同）：仓库的组件
测试会独立渲染子 chart，那时父 chart 的 named template 不可见。

已接入的组件：apiserver（BFF）、platform-api、operation-worker，以及通过
`providerruntime.RunHTTPServer` / `RunRoles` / `TracedHandler` 接入的 alert-manager、
app-market、backup-worker、extension-controller、edge-provider、kubernetes-provider、
runtime-target-lifecycle-provider、karmada-provider、gslb-controller、hnb-core-provider、
plugin-worker。服务端 span 名统一为 `<component>.http.request` / `provider.request`。

## 传播兼容

- 入站优先解析 W3C `traceparent`；同时接受合法的 32-hex `X-Trace-Id` 作为上游 trace ID。
- 畸形 `X-Trace-Id` 不会中断请求，OTel 会生成新的 root trace；测试断言两次畸形请求
  得到不同且合法的 trace ID。
- no-op provider 不回传 remote span context（OTel 的正常行为），因此提取到的 trace ID
  单独放在权威 context key 里，`TraceID(ctx)`、注入头、响应头与审计头都读同一个值。
- `InjectHeaders` 在 no-op 下仍合成 `traceparent`，以兼容用 `X-Trace-Id` 通信的旧调用方。

## 跨进程串链（7.2）

链路按以下顺序携带同一个 32-hex trace ID，且**不依赖**是否部署 Collector：

1. `platform-api`：请求 span 的权威 ID 写入 `IntentSubmitCommand.TraceID` 和
   `security_audit_events.trace_id`；`insertOutboxEvent` 把它盖进每条 outbox 的
   `payload.traceId`。审批发生在后续请求时，从同一 Operation 的 `intent_received`
   审计行取回原 trace，而不是改用审批请求的 trace。
2. `operation-worker` 的 relay：从 outbox payload 读出 trace ID，写入 NATS 头
   `traceparent` 与 `X-Trace-Id`，并放进 envelope 的 `traceId` 字段。NATS Header 是
   大小写敏感 map，注入使用精确小写键；提取端按大小写不敏感匹配。
3. `operation-worker` 消费者：从 NATS 头提取上下文（payload-only 的旧消息作为回退），
   起一个 client span，把 ID 放进 `ExecutionContext.TraceID` 与所有后续 outbox payload。
   `operation_audit.detail.traceId`、`security_audit_events` 与失败消息 payload 都引用同一 ID。
4. provider 调用：HTTP 驱动把 `traceparent` 与 `X-Trace-Id` 注入请求，provider 的
   `TracedHandler` 再提取，形成同一条 trace 上的 server span。

这里没有新增数据库列：`outbox_events.payload` 与既有审计表就是载体。畸形 trace ID
在任一入口都会被丢弃而不是被当成新权威值。

## 后端 HA values（7.3）

`deploy/monitoring/` 下的值文件按目标 chart 版本固定，均为独立 release，不进 HNB 主 chart：

| 文件 | 目标 chart | 关键配置 |
| --- | --- | --- |
| `kube-prometheus-stack-values.yaml` | `prometheus-community/kube-prometheus-stack 95.0.0` | Prometheus 2 副本 + 硬反亲和 + 15d/80GiB；Alertmanager 3 副本 + PDB(minAvailable=2) + 120h + Secret 挂载 webhook token；Grafana 2 副本 + 持久化 + Prometheus/Loki/Tempo 数据源互链 |
| `loki-values.yaml` | `grafana-community/loki 22.0.1` | SimpleScalable 的 gateway/write/read/backend 各 3 副本 + PDB；`replication_factor=3`；S3 + 720h retention；凭据经 Secret 环境变量注入 |
| `tempo-values.yaml` | `grafana-community/tempo 3.2.2` | 单二进制 3 副本 + 硬反亲和；S3 + 168h retention；OTLP gRPC 4317；凭据经 Secret 环境变量注入 |
| `otel-collector-values.yaml` | `opentelemetry-helm/opentelemetry-collector 0.184.3` | deployment 3 副本 + PDB；只收 OTLP；memory_limiter/resource/batch 后转发到 `hnb-tempo:4317`；不启用 debug exporter；自身指标由 Prometheus PodMonitor 抓取 |

版本来源：2026-12-12 查询的 ArtifactHub chart 页面；**没有**下载 chart 包或声明包 digest，
因此本轮只证明值文件的静态约束，不声称已通过上游 chart 的 `helm template`/schema 校验。
`SimpleScalable` 在 Loki 22.x 已标记 deprecated，选择它是为了在当前版本下保留独立的
read/write/backend 三副本；升级到 Loki 4 前必须重新评估该拓扑。

安装时先替换所有 `REPLACE_*`：存储类、集群 ID、S3 endpoint/region/bucket。凭据只放 Secret：
- `hnb-alertmanager-webhook/token` 供 Alertmanager webhook Bearer 认证；
- `hnb-loki-s3` 提供 `HNB_LOKI_S3_ACCESS_KEY_ID` / `HNB_LOKI_S3_SECRET_ACCESS_KEY`；
- `hnb-tempo-s3` 提供 `HNB_TEMPO_S3_ACCESS_KEY_ID` / `HNB_TEMPO_S3_SECRET_ACCESS_KEY`。

示例安装顺序（namespace 自行创建，release 名与文件内的 DNS 引用保持一致）：

```bash
helm upgrade --install hnb-observability prometheus-community/kube-prometheus-stack \
  --version 95.0.0 -n hnb-observability -f deploy/monitoring/kube-prometheus-stack-values.yaml
helm upgrade --install hnb-loki grafana-community/loki \
  --version 22.0.1 -n hnb-observability -f deploy/monitoring/loki-values.yaml
helm upgrade --install hnb-tempo grafana-community/tempo \
  --version 3.2.2 -n hnb-observability -f deploy/monitoring/tempo-values.yaml
helm upgrade --install hnb-otel-collector oci://ghcr.io/open-telemetry/opentelemetry-helm-charts/opentelemetry-collector \
  --version 0.184.3 -n hnb-observability -f deploy/monitoring/otel-collector-values.yaml
```

HNB chart 侧再把 endpoint 指向 Collector：`global.observability.endpoint=hnb-otel-collector:4317`。
Grafana 的 Tempo 数据源用 `tracesToLogsV2`/`tracesToMetrics` 关联到 Loki/Prometheus；这是
查询跳转配置，不是已采集到的关联证据。

## SLO 定义（7.4）

`deploy/monitoring/hnb-slos.yaml` 给出五个机器可读 SLO：API 可用性、Operation 成功率、
provider 步骤延迟、P1 告警投递和 restore RTO。每个定义带 SLI 表达式、窗口、目标、
错误预算公式、burn-rate 窗口（供 7.5 消费）、runbook 路径和证据 `readiness`。

口径要点：

- 30d 窗口；只允许排除**已批准**维护窗口；无样本/查询失败/零分母一律 `Unknown`，
  不能当作 `100%` 或 `0`。
- 比率型错误的预算 = `1 - 目标`；99.9% / 30d = 43.2 分钟，99% / 30d = 432 分钟，
  95% / 30d = 2160 分钟。burn-rate 的短窗 1h×14.4、长窗 6h×6 分别消耗 2% 和 5% 预算。
- P1 映射为 `alert_instances.severity='critical'`；投递时钟是
  `notification_jobs.scheduled_at` → `delivery_records.delivered_at`，不是人工确认时间。
- RTO 是逐次事件门槛（≤1800s，零容忍），不是比率；现有 33s 来自 PostgreSQL-only 受控
  演练，`readiness: drill-only`，不能冒充生产 RTO 或完整恢复集结论。
- Operation 成功率与 P1 投递率已有真实表列支撑（`readiness: available`）；API 可用性
  的 `probe_success` 与 provider 延迟直方图在当前仓库**没有生产者**，明确记为
  `blocked`，静态门禁会拒绝把它们改标为可用。

定义本身 `status: proposed`；G0.5 的批准人、支持时段与业务探针未签字，不能把这份文件
当作生产 SLO 已生效的证明。

## Burn-rate 告警（7.5）

`deploy/monitoring/hnb-burnrate-alerts.yaml` 是告警定义的唯一来源，由 `hnb-slos.yaml`
派生：每个比率型 SLO 恰好两条告警——fast（1h × 14.4，消耗 2% 预算，critical/page）
与 slow（6h × 6，消耗 5% 预算，warning/ticket）。阈值是
`multiplier × (1 - objectivePercent/100)`，严格 `>` 才算触发；样本少于 `minEvents=20`
或没有分母时保持 `Unknown`，绝不伪装成健康或已确认的燃烧。`restore-rto` 是事件型
SLO（零容忍、按次演练），没有滚动窗口 burn-rate，刻意不生成告警。

每条告警都带 service / window / burn rate / runbook 四个 annotation，静态门禁会拒绝
缺项或相对 SLO 的漂移。`backend: prometheus` 的四条由 `burnrate_alerts.py` 渲染成
`hnb-burnrate-prometheusrule.yaml`（`release: hnb-observability`，匹配 KPS 95 的
`ruleSelector.matchLabels.release`）；`backend: postgresql` 的四条带可运行 SQL，
Prometheus 无法执行，因此不塞进 PrometheusRule。

诚实边界：两条 Prometheus 告警对应的 SLO 仍是 `readiness: blocked`（`probe_success`
没有 blackbox exporter，provider 延迟没有 histogram/spanmetrics），规则在没有序列时
保持 inactive，**不会**真的分页；两条 PostgreSQL 告警需要尚不存在的 SLO evaluator
执行 SQL。告警定义与规则清单都是 `proposed`，没有真实告警或 Alertmanager 投递证据。
详见 `docs/runbooks/slo-burnrate-alerts.md`。

## 已执行验证

- `go test ./...`：`pkg/observability`、`pkg/providerruntime`、`cmd/platform-api`、
  `cmd/operation-worker` 通过；providers（edge/kubernetes/karmada/gslb/hnb-core/
  alert-manager/app-market/extension-controller/plugin-worker）通过。
- `pkg/observability`：14 个用例，覆盖 no-op 零网络、kill switch、ratio 回退、
  traceparent/X-Trace-Id 提取、未 Init 回退、注入、父子 span、span kind/attribute。
- `pkg/providerruntime`：新增 `TestTracedHandlerCarriesUpstreamTrace`，断言上游
  traceparent 同时出现在 handler context、请求头与响应头。
- `cmd/platform-api`：新增 `TestSubmitIntentTraceIDSpanAuditsAndResponseAgree`，断言
  span、审计行与 HTTP 响应里的 trace ID 一致。
- Helm：`python3 -m unittest test_candidate_components test_crds test_profiles` 共 99 项，
  95 通过；4 个 error 都是 WSL 无 `go`、无法运行 `hnbctl capacity` 的子进程（本机既有环境
  限制，与本次改动无关）。新增用例
  `test_profiles.ProfileTests.test_otel_env_is_opt_in_and_names_each_service` 通过：默认
  渲染 0 个 OTel 变量，开启 endpoint 后 minimal profile 的 10 个组件各得到一组
  `HNB_OTEL_ENABLED` / `OTEL_SERVICE_NAME` / `OTEL_EXPORTER_OTLP_ENDPOINT` 等变量。
- 7.5 告警：`cd deploy/monitoring && python3 -m unittest -v test_burnrate_alerts` 22/22 通过，
  含 11 个负向控制（窗口/倍数/service/预算分数漂移、缺 annotation、阈值漂移、
  runbook URL 漂移、readiness 不一致、event SLO 冒充、SQL interval 漂移、blocked 缺 gap、
  status 提升），并断言提交的 PrometheusRule 与生成器逐字一致、PostgreSQL 告警不混入。
  三个监控测试模块合并 45/45 通过。
- 7.4 SLO：`cd deploy/monitoring && python3 -m unittest -v test_slo_definitions` 16/16 通过，
  含 9 个负向控制（缺 SLO、目标越界、预算与目标不一致、无生产者却标 available、
  PG 列漂移、信号脱离查询、event SLO 冒充比率、未批准却标 approved、Unknown 被改成健康值）。
- 7.3 values：`cd deploy/monitoring && python3 -m unittest -v test_observability_values` 7/7 通过，
  包括 4 个负向控制（Loki 单副本、明文 S3 凭据、错误的 Alertmanager `storageSpec`、
  Collector `debug` exporter 均被拒绝）。测试只查提交的值文件，不拉取/渲染上游 chart。
- 独立构建：10 个依赖 `providerruntime` 的模块在 `GOWORK=off` 下全部 `go build ./...` 通过
  （补齐了 observability / iam / providerruntime 的本地 replace 与 go.sum）。
- 7.2 传播证据：`pkg/observability` 新增 `ExtractHTTP` / `WithRemoteTraceID` 的
  traceparent/X-Trace-Id/畸形值测试；platform-api 与 worker 各有用例验证 outbox
  payload 的 `traceId` 盖章；worker NATS 用例验证 outbox→NATS 头→worker context 往返；
  driver 用例断言 provider 请求同时带正确 `traceparent` 与 `X-Trace-Id`。
  `go test ./...` 对 observability / platform-api / operation-worker 全绿，`go vet` 全绿。

## 未执行 / 已知环境失败

- 没有真实 OTLP Collector、Tempo/Loki/Prometheus 或集群，未采集真实 trace、未验证
  retention 实际回收与跨数据源查询；7.3 的证据是静态 values 门禁，上游 chart 未渲染。
- 7.4/7.5 只验证定义、纯函数预算算术与规则结构：没有真的执行 SQL/PromQL，没有采集
  探针或 provider 直方图，没有跑 30d burn-rate 评估、真实告警触发或 Alertmanager 投递；
  `blocked` SLI 不会被伪装成已测，PostgreSQL 告警也没有 evaluator 在跑。
- 7.2 未在真实 NATS/JetStream 或真库上端到端跑过：本机无 superuser PostgreSQL，
  `nats_integration_test` / store 集成测试依赖外部服务，本轮只做纯函数与 fake 层断言。
- 以下测试在本机 Windows 失败，并在 pristine HEAD 复现（与本次改动无关）：
  apiserver `TestAgentOnboardingTunnelClosedLoop`（0600 token 文件权限 Windows 不生效）、
  app-market `TestSessionDirConfinement`（POSIX 绝对路径语义）、
  runtime-target-lifecycle-provider 的两个 key manifest 权限用例。
  backup-worker 的 `TestDumpPostgresAndPrune` 需要 `pg_dump`，本机不可用。
- 本仓库无 `go test -race` 条件（无 cgo）；CI 的 `-race` 读数不能与本机混用。
