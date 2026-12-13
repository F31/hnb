# GitOps handoff contract (R0 6.4 / 6.5)

状态：v1alpha1，2026-12-12 落地。代码 `cmd/projection-controller/internal/gitops`、
`internal/httpapi`；门禁见 §9。相关：`docs/deployment/declarative-projection.md`（CRD 投影、
`HARD-006` 6.1~6.3）。

## 1. 交接物是什么，不是什么

一个**部署实例**（`applications` 的一行）在某个已发布 release 上，被渲染成一份**摘要固定**的
交付包；Argo CD 或 Flux 把它同步进租户命名空间。

不是：
- **不是指令**。渲染一份 bundle 不入队任何 Operation，也不改任何事实。执行真值仍在
  `RuntimeIntent → Operation → outbox`。
- **不是审批**。bundle 的审批信息是**抄自** `operations.approved_by` 与 `runtime_intent_id`
  的引用，写不回去。
- **不是 CRD 投影**。`applications` 是租户拥有的部署实例，不投影成 `platform.hnb.io` 的 CR。
  投影区只描述平台事实（目标、操作、发布、备份策略、维护策略）。

## 2. 为什么以 `applications` 为单位，而不是以 `releases`

`releases` 只说"发布了什么"，不说"谁把它部署到哪个命名空间"。GitOps 同步的是后者：
目标命名空间、租户、审批锚都在 `applications` 上（`namespace`、`tenant_id`、
`operation_id`、`runtime_intent_id`，迁移 023/025）。以 release 为单位会得到一份无法落地的
交付包——没有 destination。

`applications.tenant_id` 是**部署方租户**，不是发布方租户；因此这张表的查询不 join
`publishers`。这一点与 `Releases()`（按发布方租户归属）相反，是有意为之。

## 3. 事实映射

| bundle 字段 | 来源 |
|---|---|
| `unit.applicationId` / `tenantId` / `name` / `namespace` | `applications.id` / `tenant_id` / `name` / `namespace` |
| `release.version` / `digest` / `status` | `releases.version` / `manifest_digest` / `status` |
| `approval.operationId` / `operationType` / `approvedBy` / `planDigest` | `operations.id` / `operation_type` / `approved_by` / `plan_digest`，经 `applications.operation_id` |
| `approval.runtimeIntentId` | `applications.runtime_intent_id` |
| `delivery.chart` | `artifacts.metadata->'helm'->>'name'`，缺失时取 `artifacts.repository` 末段 |
| `delivery.digest` / `ociRef` | `release_artifacts.digest` + `artifacts.registry_url` + `artifacts.repository` |
| `artifacts[]` | `release_artifacts` 全部行（含 chart 以外的制品，便于审计） |

`release_artifacts` 只带 `digest`/`purpose`/`position`；registry、media type、
`artifact_type`、`verification_status`、`lifecycle_state` 来自 `artifacts`。交接必须看到
校验状态，所以这两张表都要读。

## 4. 拒绝规则（不是提示，是 422）

`Render` 在这些条件下**拒绝生成**，并逐条返回原因：

| 条件 | 原因 |
|---|---|
| `namespace` 为空 | 没有 destination 的交接包无法 apply |
| release `status != published` | 只有已发布 release 可交接 |
| `release.manifest_digest` 不是 `sha256:<64 hex>` | 摘要必须可固定 |
| `operation_id` 或 `approved_by` 为空 | **反绕过条款**：没有已批准的 Operation 就没有可交接的东西 |
| 没有 `artifact_type = helm_chart` 的制品 | v1alpha1 只交付 Helm chart |
| 有 2 个以上 `helm_chart` | 交付目标不唯一 |
| chart 制品未 verified / 非 active | 未校验的摘要不是交接材料 |
| chart 缺 `registry_url` 或 repository 不是安全 OCI 路径 | 无法构造 `oci://` 引用 |
| 任意制品 digest 不是 sha256 | 同第一条 |

**反绕过条款是 R0 6.7 的证据之一**：GitOps 路径想绕过审批，不是被"约定"拦住，而是根本
渲染不出交付包——没有 `operation_id`/`approved_by` 的单位连 bundle 都产不出来。

另一半证据在 `docs/deployment/declarative-projection.md` §11：仓库级结构守卫（除投影模块外，
任何组件都不以字符串字面量引用 `platform.hnb.io`、任何其它子 chart 都不给该组授 RBAC）、
fake 集群上的调用日志断言（整轮只碰 `platform.hnb.io` 且无 `create`），以及一个**尚无集群可跑**
的真集群骨架（`KUBECONFIG` + `HNB_E2E_DSN` 缺失即 skip）。这一层的读数目前是 SKIP，不是 PASS。

## 5. bundle 结构

一次 GET 返回多文档 YAML：先是对象，最后是记录。

```
--- Application (或 OCIRepository + HelmRelease)
--- # hnb.io/gitops-handoff record
schemaVersion, contract, flavor, unit, release, approval, delivery, ownership, artifacts, objects, digest
```

- **摘要语义**：`digest` = 记录（去掉自己的 `digest` 字段）规范化 JSON 的 sha256。对象由记录
  **确定性渲染**（无时钟、无随机、无 map 迭代序），所以同一记录必然渲染出逐字节相同的 YAML；
  记录相同 ⇒ 交付相同。它**不**覆盖 YAML 字节本身——覆盖字节只会得到自指的循环。
- `flavor`：
  - `argocd`：一个 `argoproj.io/v1alpha1 Application`，`spec.source.repoURL` 是
    `oci://<host>/<repository>@<digest>`，`targetRevision` = 该 digest，`destination.namespace`
    = 部署命名空间。
  - `flux`：`source.toolkit.fluxcd.io/v1 OCIRepository`（`spec.ref.digest` 固定）+
    `helm.toolkit.fluxcd.io/v2 HelmRelease`（`chartRef` 指向它，`targetNamespace` = 部署命名空间）。
- **任何地方都不接受 tag**。tag 可以在审批之后被重新指向，这正是"审批了一个东西、部署了另一个
  东西"的来源。

## 6. 字段归属（PROV-012）

记录里的 `ownership` 把分工写成数据，而不只写在文档里：

- `clusterObjects: gitops` —— chart 渲染出的集群对象由交付控制器拥有。平台**没有**这些对象的
  写权限（子 chart 的 Role 只覆盖五类投影 CR 与 `/status`），所以不存在同字段双写。
- `platformFacts: hnb` —— 审批、投影、Operation 事实留在 PostgreSQL 与平台 CRD。
- `selfHeal` **默认 false**。在 `mode: Govern` 且声明了平台拥有某些工作负载字段的命名空间里，
  `selfHeal: true` 会让交付控制器把平台写入的字段revert掉，等于把"字段分工"变成一场拉锯。
  开启自愈是一个需要显式决定的取值，不是默认值。

## 7. 兼容性目标（上游版本是硬约束）

| 对象 | apiVersion | 上游项目 / 版本 |
|---|---|---|
| `Application` | `argoproj.io/v1alpha1` | `argoproj/argo-cd` `v3.6.6` |
| `HelmRelease` | `helm.toolkit.fluxcd.io/v2` | `fluxcd/helm-controller` `v1.7.3` |
| `OCIRepository` | `source.toolkit.fluxcd.io/v1` | `fluxcd/source-controller` `v1.10.3` |

这三个 apiVersion 在对应版本里是**唯一 served 的版本**。注意反例：source-controller
`v1.4.1`（Flux 2.4.x）只服务 `source.toolkit.fluxcd.io/v1beta2`，**装不了这份 bundle**。
所以 Flux 目标的最低版本是 source-controller `v1.5`，这是契约限制，不是模板缺陷。

上游的 structural schema 原样 vendor 在
`cmd/projection-controller/internal/gitops/testdata/upstream/`（来源、版本、sha256、重取命令见
同目录 `PROVENANCE.md`）。兼容性测试把**真实渲染出的对象**拿去跑这些 schema，用的是 apiserver
同一套 `apiextensions` 校验；两个负向对照（去掉 `spec.destination` 的 Application、`interval`
给整数的 OCIRepository）必须被拒，否则测试等于没测。

**一个实测发现**：`HelmRelease` 的 schema 在结构上**不要求** `chartRef`——去掉 `chartRef` 后
schema 仍然接受，要求是控制器在运行期强制的。这类"schema 过了但运行期会失败"的差别，是
schema 级兼容测试的固有上限，不要把它当成"bundle 一定可运行"的证明。

## 8. 漂移报告 API（`GET /api/v1/drift`）

同一进程、同一个 mux（`/healthz`、`/readyz`、`/api/v1/drift`、`/api/v1/handoff/{applicationId}`）。
只读：两个 GET，没有写端点，`POST` 一律 405。

报告由**上一轮 pass 的快照**构成：投影计数与漂移对象（来自
`projection.ResourceReport`）+ 交付漂移（来自 `gitops.Assess`）。

交付漂移的判据，按优先级：

| state | 含义 |
|---|---|
| `refused` | 该实例过不了 §4 的拒绝规则，因此**没有**可比较的 bundle |
| `unassessed` | 没有读到交付控制器状态（未开启、API 不服务、pass 失败），**不是**"无漂移" |
| `missing` | 命名空间里没有对应对象 |
| `source-drift` | 对象的 `spec.source.targetRevision` 不等于已批准 digest（含被改成 tag 的情形） |
| `bundle-drift` | 对象上的 `hnb.io/bundle-digest` 注解指向另一份 bundle，即从旧/异 bundle 应用来的 |
| `out-of-sync` | 交付控制器自报 `OutOfSync` |
| `unknown` | 交付控制器尚未给出同步结果 |
| `in-sync` | revision 与 bundle 都对得上，且 `Synced` |

`read: false` 与"0 漂移"在载荷里是两个字段，前者才是"没查"。这条区分是刻意的：一个
"全绿"的看板覆盖一次没跑过的检查，是这里最坏的失败模式。

**不做的判断**：不解释 `status.sync.revision`（OCI digest 在该字段里的表示语义未在本环境核实）、
不判断健康度含义、不做 Flux 漂移（`HelmRelease`/`OCIRepository` 的状态语义未核实，开启
`flavor=flux` 会落到 `unassessed` 并给出原因，不假装支持）。

## 9. 门禁与读数

| 项 | 命令 | 结果 |
|---|---|---|
| 契约渲染 + 拒绝规则 | `cd cmd/projection-controller && GOWORK=off go test ./internal/gitops/` | 通过 |
| 上游 schema 兼容 + 2 负向对照 | 同上（`TestBundlesSatisfyUpstreamSchemas`） | 通过 |
| HTTP 契约（200/404/422/400/405、digest 头） | `go test ./internal/httpapi/` | 通过 |
| 投影 + CRD schema 一致性（6.1~6.3 回归） | `go test ./...` | 通过 |
| 子 chart 渲染（env、可选 ClusterRole） | WSL `helm template` | 通过 |
| **真集群**：SSA 归属、Argo 实读、CEL 准入 | — | **未执行**（无集群） |
| **真库**：11 条 SQL 执行 | — | **未执行**（本机无 superuser），仅逐列静态核对 DDL |

## 10. 重名与边界的登记

1. **`handoff` 在本仓库是第六个同名概念**：`cmd/hnbctl handoff` 指"首次纳管交接"（把 runtime
   target 注册进平台）；本节讲的是"发布物的 GitOps 交接"。两者无关，代码里没有共享类型。
2. `Application` 在规格库零定义（§5.11 已登记），与 Argo CD 的 `Application` 只是名字撞车：
   这里的对象是 Argo 的 CR，平台的部署实例在 PostgreSQL 的 `applications` 表。
3. bundle **不推送**到 OCI 或 git：端点只负责按事实渲染。推送/落盘是交付管道的职责，
   `pkg/appstore/storage/oci.go` 已有 `Push`，但把它接进来属于另一件事，未做。

## 11. 未纳入 v1alpha1 的部分（登记，不是遗忘）

- **`applications.config` 不作为 Helm values 传出**。`config` 是自由 JSONB，语义未定义；
  在没确认它与 chart 的 `values.yaml` 对应关系之前，把它当 values 传出去就是把未校验的输入
  放进交付路径。当前 bundle 只用 chart 默认值，并在 `delivery` 里记录 digest。
- **非 Helm 交付**（纯 manifest / OLM / Helm chart 之外的形态）不在契约内。
- **`purpose` 枚举没有新增取值**。`release_artifacts.purpose` 默认 `'runtime'`，契约用
  `artifacts.artifact_type = 'helm_chart'` 选择交付对象——用的是既有 `CHECK` 约束里的值，
  不发明新枚举。
- **无 `HnbHandoff` CRD**。bundle 是产物不是事实，不给它建投影类型，避免出现"投影的投影"。
