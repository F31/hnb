# 声明式投影（platform.hnb.io）

本文记录 R0（`production-platform-hardening`）6.1 定下的五个 CRD 契约、它们的事实来源、交付路径，
以及**它们明确不是的东西**。对应需求 `HARD-006`，下游任务 6.2~6.7 在此之上实现投影控制器与漂移检测。

## 1. 边界：投影不是执行真值

CRD 是 PostgreSQL 事实的**只读投影**，不是输入：

- 创建或修改投影对象**不会**注册运行目标、不会排队 Operation、不会授权任何动作；
- 唯一写入者是投影控制器；`spec.provenance` 是事实锚，指不到活跃事实行的对象按**漂移**处理，不按事实处理；
- 执行写路径仍是 `RuntimeIntent → 已批准 Operation → outbox → Provider`（`HARD-006` 两个 Scenario 的直接约束）；
- 与 `portal-experience` 一致：用户不需要、也不应该直接编辑这些 CRD。

因此 schema 里没有"期望副本数""是否启用"这类**意图**字段。凡是能改行为的字段，都留在数据库与 Operation 路径上。

## 2. 交付路径：为什么放在 `templates/` 而不是 `crds/`

`helm` 的 `crds/` 目录**不会**被 `helm template` 渲染，除非显式传 `--include-crds`。而 hnbctl 的渲染路径是固定的：

```
cmd/hnbctl/internal/toolkit/render.go:  helm template <release> <chart.tgz> --namespace <ns> -f <overlay> -f <bindings>
```

没有 `--include-crds`。若把 CRD 放进 `crds/`，结果就是**打进了包里、永远装不上**——一个发布了却没人安装的 schema，
比没有 schema 更糟，因为所有人都会以为它生效了。所以：

- CRD 与其它模板同处 `deploy/charts/hnb/templates/crd-*.yaml`，由 `.Values.crdProjection.enabled` 控制；
- 渲染器对 `kind: CustomResourceDefinition` 已按集群级资源处理（不注入 `metadata.namespace`），与 Namespace/ClusterRole 同级；
- 应用走 `kubectl apply --namespace <ns> -f -`（`PlatformApplier`），每次安装/升级都会重新 apply schema，
  不存在"只在首装生效、之后陈旧"的问题；
- 卸载保护：CRD 带 `helm.sh/resource-policy: keep`。投影对象全部可从事实重建，但没有理由让一次 uninstall 连带删掉 schema 与 finalizer 状态。

代价：schema 变更会随每次 apply 生效，必须保持向后兼容（只增可选字段，不改既有字段语义）。
`v1alpha1` 期间允许破坏性调整，但需要同步 `12.4` 的迁移/回滚测试。

## 3. 五个对象与事实来源

| CRD | 事实表 | 关键投影字段 | 命名/作用域 |
|---|---|---|---|
| `RuntimeTarget` | `runtime_targets` | targetId、tenantId、targetType/connectionType、四态（lifecycle/health/connectivity/freshness）、observationGeneration/Revision、credentialRef（仅引用） | `runtimetargets.platform.hnb.io`，Namespaced，短名 `hrt` |
| `HnbOperation` | `operations`（+ `runtime_intents` 连接意图锚） | operationId、operationType、idempotencyKey、planDigest、approvedBy、policy{key,version,decision,staleOutcome}、steps、进度 | `hnboperations.platform.hnb.io`，短名 `hno` |
| `HnbRelease` | `releases` + `release_artifacts` | releaseId、productId、version、manifestDigest、releaseStatus、artifacts[].digest | `hnbreleases.platform.hnb.io`，短名 `hnr` |
| `HnbBackupPolicy` | `backup_policies` + `backup_tasks`（最近一次） | policyId、clusterId、policyStatus、backupMethod、nextBackupAt、lastTask | `hnbbackuppolicies.platform.hnb.io`，短名 `hnbp` |
| `HnbMaintenancePolicy` | `cluster_node_maintenance_policies` | clusterId、maxUnavailable（事实约束恒为 1）、drainTimeoutSeconds（60~86400）、requirePdbAck | `hnbmaintenancepolicies.platform.hnb.io`，短名 `hnmp` |

枚举值全部逐字取自数据库 `CHECK` 约束，不自行发明取值。

### 3.1 刻意**没有**投影的字段

预埋空字段等于让 schema 允许一个事实无法支撑的取值，所以这几处留空并登记：

- `HnbOperation`：`trace_id`、`phase`、`failure_class`——`operations` 表**尚无**这些列，
  随 `HARD-007`（7.2 链路追踪）落地后按增量字段补入（`policy_decision` 已于 6.6 落列并投影，见 §10）；
- `HnbBackupPolicy`：仓库绑定、加密密钥引用、`retain_until`——属 `HARD-003`（3.1/3.2）的执行模型迁移，
  当前 `backup_policies` 只有 status/method/next_backup_at；
- `HnbRelease`：镜像 tag。发布身份是 digest，tag 可变，永不投影。

## 4. 身份与作用域

**作用域是 Namespaced，投影落在平台命名空间。** 不选 Cluster 级的原因：平台目前**没有**稳定的租户控制命名空间——
`pkg/core/namespace_mapper.go` 做的是「工作负载级」映射（部署时才创建 k8s 命名空间），提前要求每个租户一个命名空间会把
6.1 变成一次租户模型改造。落在平台命名空间还有两个直接好处：控制器只需命名空间级 RBAC；渲染器会自动补 `metadata.namespace`。

代价与补偿：

- 租户隔离不靠命名空间，而靠 `spec.tenantId` + 对象名前缀 + RBAC + 「唯一写入者是控制器」；
- 对象名建议 `<tenantShort>-<factId>`（`tenantShort` 取租户 id 前 8 位，与 `NamespaceMapper.shorten` 同一规则），
  避免同一命名空间内跨租户撞名；
- 租户侧的读取一律经 Portal/BFF 的读模型与 RBAC 过滤，不给租户直接 `kubectl` 平台命名空间的凭据。

**身份锚不可变**：`spec.<factId>` 与 `spec.provenance.factId` 都带 `x-kubernetes-validations: self == oldSelf`。
指错事实的对象只能删掉重建，不能被"改成另一条事实"——否则一次 apply 就能把投影悄悄指向别的 Operation。

## 5. 状态子资源与漂移

所有对象都开 `subresources.status`，`status` 只由控制器写：

- `status.observed.*`：观测事实（四态、心跳、generation/revision），`RuntimeTarget` 独有；
- `status.projection.*`：本次投影的版本、内容摘要、时间，用于判断"投影是否追上事实"；
- `status.drift.*`：检测到不一致时记录原因与首次发现时间。漂移**只上报**，不自动批准、不自动重放；
- `HnbRelease` 额外有 `status.artifactVerification`：把投影里的 digest 回查 `artifacts`，缺失即计数。验签通过**不等于**允许部署。

## 6. 验证门禁

| 门禁 | 命令 | 覆盖 | 本机可跑 |
|---|---|---|---|
| CRD schema 合法性 | `cd deploy/charts/hnb/crdvalidate && GOWORK=off go run . ../templates` | 结构 schema + 每条 `x-kubernetes-validations` 的 CEL 编译（与 apiserver 提交时的校验同一套代码） | ✅ 5/5 通过，含两个负向对照 |
| 渲染接线 | `python3 deploy/charts/hnb/test_crds.py` | 五个 CRD 出现在 `helm template` 输出、`crds/` 不存在、`crdProjection.enabled=false` 时只掉 schema 不掉负载 | ✅ WSL 内 3/3 通过（helm v4.2.4 + PyYAML 6.0.1） |
| 模板静态检查 | `helm lint deploy/charts/hnb` | CI `Helm Lint` 作业已在跑 | ❌ 该命令**在 HEAD 上同样失败**（`postgresql/statefulset.yaml` 默认 values 下 `$plane.database` 类型错误），与 CRD 无关；helm v4.2.4 复现 |
| 服务端准入 | `kubectl apply --dry-run=server -f <rendered>` | apiserver 真实准入（含 CRD 建立、CEL 运行时特性开关） | ❌ 无集群，未执行 |
| 反绕过（离线两层） | `cd cmd/projection-controller && GOWORK=off go test ./internal/e2e/` | 仓库无 CRD 消费者 + RBAC 无订阅动词 + 整轮调用只碰 `platform.hnb.io` + 手工对象不被裁剪 + 篡改被报漂移 | 9 个用例：8 通过 + 1 skip（集群层，见 §11.3） |
| 反绕过（真集群层） | `KUBECONFIG=… HNB_E2E_DSN=… go test ./internal/e2e/ -run TestAppliedProjectionDoesNotQueueWork` | apply 一个带完整审批锚的投影后，`operations`/`runtime_intents`/`security_audit_events` 行数不变 | ❌ 本机无 kube 上下文 → SKIP，未执行 |

`crdvalidate/` 是独立小模块（不进 `go.work`、被 `.helmignore` 排除），只解决"schema 错误要到装的时候才暴露"这一件事。

关于 `helm lint`：它在 HEAD 上失败，说明这条 CI 门禁当前要么靠 helm v3 的不同行为通过、要么本身就是红的。本轮没有改动
`postgresql` 子 chart 的任何默认值，因此不把它算作本轮回归；但它意味着「CI 里 helm 相关门禁能兜住 CRD」这个假设**不能成立**，
CRD 的 schema 合法性只能靠 `crdvalidate` 兜。

## 7. 后续任务边界

- **6.2** 投影控制器：**已交付**，见 §9。`provenance.controller` 填 `projection-controller`；只写 `spec.provenance` 允许的字段与 `status`；
- **6.3** 删除或陈旧投影的重建测试：**已交付**（`TestDeletedProjectionIsRebuilt` / `TestTamperedSpecIsRestoredAndReported` /
  `TestProjectionVersionAdvancesOnlyWhenSpecChanges`）。范围是内存 writer 的单元级测试，没有跑真实集群；"重建不产生 Operation"
  在类型层面成立（Reader 无写方法），尚无集群级 e2e 断言；
- **6.4/6.5** GitOps 交接与漂移报告 API：漂移数据源就是 `status.drift`；
- **6.6** 策略决策引用接进 `HnbOperation` 与审计：**已交付**（迁移 118 + `spec.policy`，见 §10）；
- **6.7** 反绕过测试：**已交付**（三层证据，见 §11）。离线守卫（仓库里没有 CRD 消费者 + RBAC 无订阅动词）+
  fake 集群上的调用日志断言（整轮只碰 `platform.hnb.io`、无 `create`、手工对象不被裁剪、篡改被报告并恢复）+
  真集群骨架（无 kube 上下文即 skip，有则断言 `operations`/`runtime_intents`/`security_audit_events` 行数不变）；
- **12.1/12.2** `crdProjection.enabled` 是这条链的开关，关闭后 DB-only 路径必须完全可用（`test_crds.py` 已断言关掉后负载不减少）；
- **12.4** 每次 schema 变更补迁移/回滚测试。

## 8. 已知重名与取舍（评审请勿当成同一件事）

- **`RuntimeTarget` 是第五个同名概念**：仓库里已有 `pkg/core/target.go`、`pkg/network/types.go`、
  `cmd/platform-api/internal/store/store.go`、`staging/api/types.go` 四份 `RuntimeTarget` 结构。CRD 的
  `platform.hnb.io/v1alpha1 RuntimeTarget` 是**投影读模型**，既不是其中任何一个 Go 类型，也不取代它们。真正的合流（把四份收敛成一份外加投影）
  属独立议题，未在本轮处理。
- **`HnbMaintenancePolicy` 与告警的 `maintenance_windows` 无关**：后者（迁移 003）用于静默通知，前者是节点 drain/滚动升级契约。
  同名不同义，schema 里也用显式字段（`maxUnavailable`/`drainTimeoutSeconds`/`requirePdbAck`）而非泛化的 `windows` 列表表达。
- **`HnbRelease` 与 `CompositionRelease`**：前者是应用市场发布事实的投影；后者仍在 §5.9 的"一名三用"待定夺范围内，两者没有映射关系。

## 9. 投影控制器（6.2）

代码在 `cmd/projection-controller`，Chart 子 chart 在 `deploy/charts/hnb/charts/projection-controller`，
父 chart 默认 `projection-controller.enabled: false`（需要 CRD 已安装 + 集群写权限，属显式开关）。

### 9.1 单向：只读事实，只写 CR

`projection.Reader` 接口只有读方法（`RuntimeTargets`/`Operations`/`Releases`/`BackupPolicies`/`MaintenancePolicies`/
`VerifiedArtifactDigests`），`*facts.Store` 里没有任何 `INSERT`/`UPDATE`/`DELETE`。这条不是靠注释约束，而是靠类型：
控制器拿不到写事实的能力，"投影变成执行真值"在编译期就不可能。

写侧同理：`Writer` 只有 `Get`/`ApplySpec`/`ApplyStatus`/`ListManaged`/`Delete`，没有任何能创建 Operation 的方法。

### 9.2 每轮全量重读，没有本地状态

每轮把五类事实整体读一遍，重算五个对象，再按事实行去裁剪。因此：

- 删掉任何投影对象 → 下一轮重建（不需要"脏标记"或 local cache）；
- 事实行改了 → 摘要变 → 重写；
- 事实行没了 → 删除投影。`is_active=false` **不算消失**，仍投影，只是
  `status.observed.isActive=false` —— 退役是一个状态，不是删除。

### 9.3 写入用 server-side apply，status 走子资源

- `fieldManager=hnb-projection-controller`、`Force=true`：控制器声明"这几个字段归我"；
- spec 与 status 分两次 apply，status 走 `.../status` 子资源，所以一次 spec 写入不可能覆盖掉观测结果；
- 幂等靠内容摘要：`provenance.digest` 是 **spec 去掉 provenance** 之后的 sha256。摘要与对象上的一致、且 status 核心
  （去掉 `status.projection`）也一致时，这一轮**不写**。`status.projection.version` 只在 spec 真变化时 +1。

### 9.4 漂移三条判据

`status.drift` 只在下列三种情况出现，并且只上报、不自动批准、不转成 Operation：

1. **对象内容与其自身摘要不符**：把 spec 去掉 provenance 再算 sha256，与 `spec.provenance.digest` 不等。
   这条能抓到"改了字段但 digest 没动"的手工篡改——只比对 digest 字段本身是看不见的；
2. **spec 被别的 field manager 写过**：对象上的 `provenance.digest` 既不等于本控制器上次写入的
   `status.projection.digest`，也不等于本轮期望值；
3. **对象早于控制器存在**：有对象但 `status.projection` 为空。

三种情况都会被**立即纠正回事实**（spec 重写 + 版本 +1），漂移记录保留 `firstDetectedAt`；恢复一致后
`status.drift` 整体移除，不留一条"永久漂移"的假记录。

### 9.5 只删自己写的东西

裁剪前先比对 `spec.provenance.controller`，只删本控制器写的对象。标签（`platform.hnb.io/fact-table` +
`app.kubernetes.io/managed-by`）只用于缩小列举范围，不作为删除依据——标签是任何写入者都能贴的，provenance 才是身份。

### 9.6 RBAC：命名空间级，且只碰投影

子 chart 自建 ServiceAccount + **Role**（不是 ClusterRole），规则只有五类 CR 与其 `/status`：
主资源 `get/list/patch/delete`，子资源 `get/patch`。没有 Pod、Secret、Deployment 权限。
父 chart 的 `rbac.yaml` 那条 `apiGroups: * / resources: *` 的通配 ClusterRole **不**绑到这个 SA 上。

**6.7 收紧了三个动词**（原先还给了 `watch`/`create`/`update`）：代码里只有 `Get`/`List`/`Patch`/`Delete`，
另外三个没有一个调用点。其中 `watch` 的移除有实质意义——订阅投影状态就是"CRD 变成输入通道"的第一步；
`create` 是多余的直连 POST 路径（server-side apply 首次 apply 就建对象，走的是 `patch`）。
`internal/e2e` 的 `TestProjectionWriterHoldsNoSubscriptionVerbs` 断言这三个词不出现，且必需动词仍在。

### 9.7 已知限制（登记，不当成已解决）

- **单一写者靠部署形态**：`replicaCount: 1` + `strategy: Recreate`。没有 leader election；手工把副本调成 2 会让两个
  进程对同一对象 SSA，产生伪漂移。要扩副本必须先加选主。
- **全量重读、无分页**：每轮 `operations` / `operation_steps` / `release_artifacts` 全表读。事实表规模变大后是 O(n) 每轮，
  没有增量水位。分页/水位属独立工作，未做。
- **没有指数退避与限流**：某个 kind 失败就整轮返回错误，其余 kind 继续；不会重试单条事实。
- **`status.artifactVerification.verifiedAt` 不投影**：它与 `status.projection.projectedAt` 同义，每轮都变会让状态
  永远"有变化"，因此只投影 `verified/verifiedCount/missingCount/reason`。
- **`runtime_targets.projection_version` 列未被使用**：那是 platform-api 自己的读模型计数，与 CR 的
  `status.projection.version` 不是同一个东西，不复用。

### 9.8 本轮验证读数

| 项 | 命令 | 结果 |
|---|---|---|
| 投影映射与对账（18 个用例） | `cd cmd/projection-controller && GOWORK=off go test ./...` | ✅ 通过 |
| CRD schema 一致性（离线准入替代） | 同上，`TestRenderedObjectsSatisfyCRDSchema` | ✅ 五类渲染对象全部通过 chart 里那五份 CRD 的 structural schema；负向对照（枚举越界、缺 `tenantId`、digest 形状错）均被拒 |
| 删对象重建（6.3） | `TestDeletedProjectionIsRebuilt` | ✅ 删除后重建，摘要与事实一致，且不触碰其它 kind |
| 陈旧/篡改收敛 | `TestTamperedSpecIsRestoredAndReported`、`TestProjectionVersionAdvancesOnlyWhenSpecChanges` | ✅ 篡改被纠正并记录漂移，恢复后漂移清除；版本只在真变化时 +1 |
| Chart 渲染与整包约束 | WSL：`python3 -m unittest test_candidate_components.WholeChartDigestTests` | ✅ 22/22（新子 chart 计入 digest 固定、非 root、DB Secret 优先级等全包断言） |
| Profile 渲染 | WSL：`python3 -m unittest test_profiles` | 37/41 通过；4 个 ERROR 与 `git archive HEAD` 基线**逐条相同**（都是调 `go run ./cmd/hnbctl`，WSL 没装 go），非本轮回归 |
| SQL 与 DDL 一致 | 静态核对 9 条查询的每一列 | ✅ 引用列全部存在于迁移 DDL（逐表比对 `CREATE TABLE` + `ALTER TABLE ADD COLUMN`） |
| **真库执行 SQL** | — | ❌ 本机 `ppts_app` 对 `public` 无 CREATE 权限、无 postgres 超级用户口令，迁移装不进临时库；**9 条 SQL 从未在真实 PostgreSQL 上执行过** |
| **真集群准入** | — | ❌ 无集群。SSA 的字段归属、status 子资源、CEL 在准入时的实际拦截，均未验证 |
| `go test -race` | CI 用的口径 | ❌ 本机无 cgo/gcc，`-race` 起不来；CI 会跑 |
| 镜像构建 | `docker build -f cmd/projection-controller/Dockerfile .` | ❌ 本机无 docker CLI |

`test_candidate_components` 通过说明新子 chart 满足整包约束（digest 固定、非 root 65532、`fsGroupChangePolicy`、
Secret 挂载 0440、DB_DSN 走 `existingSecret`），但那只证明**渲染**正确，不证明进程能跑起来。

`test_profiles` 第一轮是 8 failures + 2 errors，原因不在模板而在 profile 的 **deny-list 约定**：那套测试先靠
`test_candidate_components.render_values()` 把所有子 chart 的 `enabled` 置真，再让每个 overlay 用 deny-list 关掉可选组件。
新组件不登记进 deny-list，就会出现在"启动只装 core"的断言里。已在 `overlays/{startup,minimal,management-fleet}.yaml`
补 `projection-controller: {enabled: false}`，复跑 0 failures；剩下的 4 个 ERROR 在 HEAD 基线上逐条相同（WSL 无 `go`，
容量 CLI 起不来），不是本轮回归。

## 10. 策略决策引用（6.6）

### 10.1 为什么需要它

6.6 之前，一次 Operation 只记得"谁发起"（`initiated_by`）与"谁批准"（`approved_by`），不记得"在哪个策略版本下被允许"。
唯一带策略痕迹的地方是 `security_audit_events.detail` 里的自由文本 `policy_version`，既不能 join，也不能用来判断
"这条 Operation 到底过没过策略门"。后果是：**新增一条绕过策略门的写入路径，不会在 Operation 行上留下任何缺口**——
而这正是 6.7 要测的东西。

### 10.2 落列（迁移 118）

`operations` 增四列，全部可空：

| 列 | 取值 | 说明 |
|---|---|---|
| `policy_key` | IAM 快照标签冒号前的部分 | 与 `policy_version` 成对 |
| `policy_version` | `BIGINT > 0` | 标签冒号后的数字；与 `(tenant_id, policy_key, version)` 一起可解析 `authorization_policy_versions` |
| `policy_decision` | `allow` / `deny` / `not_applicable` | 逐字抄 `security_audit_events.decision` 的 `CHECK`，不发明取值 |
| `stale_policy_outcome` | `allow` / `require_approval` / `queued_offline` / `deny` | 逐字抄 `cmd/platform-api/internal/stale/policy.go` 的 `stalepolicy.Outcome` |

约束：

- `operations_policy_ref_all_or_none`：三列要么全 NULL，要么全有值。半填的引用会被数据库拒绝，
  这样"写了一半"不会伪装成"记录过"；
- `operations_policy_key_not_blank`：`btrim(policy_key) <> ''`；
- `operations_policy_version_positive`、`operations_policy_decision_check`、`operations_stale_policy_outcome_check`；
- 历史行保持 NULL。迁移只对新写入提出义务，**不为不存在的历史编造策略记录**。

**不加 `policy_digest`**：`authorization_policy_versions` 以 `(tenant_id, policy_key, version)` 唯一，版本本身即不可变身份；
而内置默认策略（`default:1`）根本不在表里，加了这列也会永远是 NULL。一列可证明恒为 NULL 的字段不是证据。

### 10.3 写入路径

- `SubmitIntent`（`cmd/platform-api/internal/store/operations.go`）在事务内解析 `PolicyVersion` 标签：
  - 空标签 → 四列全 NULL（内部调用方没有 IAM 快照时仍然可用）；
  - 标签不合法（不是 `<key>:<version>`）→ 返回 `ErrPolicyVersionMalformed`，**不静默降级**：把坏标签当成"没有策略"会让
    一条不可审计的 Operation 看起来提交成功；
  - 合法 → 写入 `policy_key`/`policy_version`，`policy_decision` 固定 `allow`，理由见下。
- **`policy_decision` 在写入时恒为 `allow`**：`deny` 在请求被拒时就写审计并返回，永远走不到创建 Operation 那一行。
  这条不变量让 `policy_decision IS DISTINCT FROM 'allow'` 成为一个**缺陷信号**，而不是一种正常状态。
  CRD 的 `spec.policy.decision` 仍保留 `deny`（逐字抄数据库 `CHECK`）：schema 必须能**表示**这个缺陷，
  而不是在准入时把有缺陷的对象静默拒掉、让事实行看起来正常。
- `stale_policy_outcome` 只要有值就写（不再仅在 `riskConfirmation` 存在时写）：它是 `pending_approval` 与 `queued`
  之间的判据，解释状态的字段应与状态同在一行。
- 同一事务里的审计事件（`intent_received`）也写 `policy_version_id`：当版本在表里有行时用 UUID，否则留 NULL，
  标签仍在 `detail.policy_version` 里。两个引用同源，可以按身份 join 而不是按自由文本比对。
- **`deny` 侧补上生产者**：`authorize` 与 `hasAuthorizationCandidate` 两个拒绝点现在都写 `permission_denied`
  事件（`decision='deny'`、`reason_code` 取判定结果、`resource_kind`/`resource_id` 取路由与目标）。此前只有 allow 侧
  有审计行，`decision='deny'` 在库里**不可达**，"没有任何 Operation 是在 deny 下创建的"这句断言无从对照。
  审计写入失败只记日志，不改变响应——请求本来就被拒。

### 10.4 投影

`HnbOperation.spec.policy`（对象）：`key`、`version`、`decision` 必填，`staleOutcome` 可选。
**事实行没有引用时整个 `policy` 键被省略**，不写 `policy: {}`——空对象读起来像"记录过、但没值"。
`spec.approvedBy` 仍是批准事实；`policy` 是"被谁允许"，两者不可互相替代。

### 10.5 已登记的缺口（不要当成已解决）

- **非意图路径的 Operation 没有策略引用**：`cmd/apiserver`（集群运维）、`cmd/gslb-controller`（切换/演练）、
  `cmd/operation-worker` 各自 `INSERT INTO operations`，不经过 `SubmitIntent`，因此四列为 NULL。这些子系统有自己的审批模型
  （如 `switch_requests`），把它们的策略身份接进同一组列属独立工作，本轮未做。
- **内置默认策略没有实体行**：`default:1` 只存在于 IAM 快照里，`policy_version_id` 因此常为 NULL。
  这不是写入缺陷，是策略版本没有物化的既有事实。
- **`execution_plans.policy_result` 仍写 `'{}'`**：计划表早就有这个 JSONB 字段，但本轮没有往里写决策文档；
  `ExecutionPlan.PolicyDecisionRefs` 也仍为空切片。本轮做的是"Operation 行 + 审计"两条引用，计划级的策略结果属缺口。

### 10.6 本轮验证读数

| 项 | 命令 | 结果 |
|---|---|---|
| 标签解析与空值写入（表驱动 + NULL 断言） | `cd cmd/platform-api/internal/store && GOWORK=off go test ./ -run 'PolicyVersion\|PolicyRefColumns\|ErrPolicyVersionMalformed'` | ✅ 通过 |
| 拒绝写入审计（`deny` 有生产者） | `go test ./internal/api/ -run TestIntentsRequireExecutePermission` | ✅ 403 同时落 1 条 `permission_denied`，`policy_version` 取判定实际使用的快照（委派解析器的 `default:2`，不是认证器的 `default:1`） |
| platform-api 编译/vet/测试 | `GOWORK=off go vet ./...`、`go test ./internal/store/ ./internal/api/ ./internal/engine/` | ✅ 通过 |
| 投影渲染（含 `policy` 省略与 `staleOutcome` 省略） | `cd cmd/projection-controller && GOWORK=off go test ./...` | ✅ 通过（新增 `TestRenderOperationPolicyRef`） |
| CRD schema 一致性 + 负向对照 | 同上，`TestRenderedObjectsSatisfyCRDSchema` / `TestSchemaValidationRejectsBadProjections` | ✅ 正向对象带 `spec.policy` 仍通过；`decision`/`staleOutcome` 越界与 `version: 0` 均被拒 |
| CRD 合法性（结构 schema + CEL 编译） | `cd deploy/charts/hnb/crdvalidate && GOWORK=off go run . ../templates` | ✅ 5/5 |
| 迁移目录纳入与事务包裹 | `cd pkg/db && GOWORK=off go test ./ -run TestRealMigrationDirectoryHasUniqueVersions` | ✅ 迁移数 116→117、末版本 117→118；该用例同时用 `transactionalBody` 校验每个文件的事务布局（含 118 的 `DO $$ … $$`） |
| **真库执行迁移 118** | — | ❌ 本机无 superuser PostgreSQL（`ppts_app` 对 `public` 无 CREATE），迁移与写入 SQL **从未在真实 PostgreSQL 上执行过** |
| **真集群准入** | — | ❌ 无集群；`spec.policy` 的 CEL 规则未在 apiserver 上跑过 |

## 11. 反绕过证据（6.7）

需求是一句话：CRD 或 GitOps bundle **不能**替代已批准的 Operation。"不能"是关于"代码里到底存在什么"的性质，
写不出单条断言，所以证据分三层，每层回答不同的问题。

### 11.1 三层各证什么

| 层 | 文件 | 问题 | 需要集群/库吗 |
|---|---|---|---|
| 结构守卫 | `internal/e2e/guard_test.go` | 仓库里有没有任何组件**消费**这些 CRD？ | 不需要 |
| 调用日志 | `internal/e2e/bypass_test.go` | 一轮 reconcile 有没有碰到投影对象以外的东西？ | 不需要（fake dynamic client） |
| 真集群 | `internal/e2e/cluster_test.go` | 在真 apiserver 上 apply 一个投影，会不会排队工作？ | 需要（缺则 skip） |

**为什么第一层是主力**。"消费"才是把 manifest 变成执行的东西。没有消费者，apply 就只能是写入一个对象。
所以守卫直接读仓库：`platform.hnb.io` 的**字符串字面量**只允许出现在 `cmd/projection-controller/`（本模块）；
其余子 chart 的模板不得出现该组（RBAC 是唯一拿到对象的途径）；父 chart 只有 `crd-*.yaml` 可以写这个 API。
扫描用 `go/parser` 读 `ast.BasicLit`，注释不算——`crdvalidate` 的包注释会提到这个组，那是文档不是调用。

**第二层不在意图上验证，而在 API 调用上验证**。它不读控制器想要做什么，只读它实际发出了哪些请求：
整轮动作的 `Group` 必须全是 `platform.hnb.io`，动词必须落在 `get/list/patch/delete` 内，且不得出现 `create`。
任何 Pod/Job/HelmRelease/Deployment 请求都会让它红——那正是"投影变成执行通道"的样子。
另外两条：手工创建的同标签对象在本控制器看来是别人写的（`provenance.controller` 不匹配）→ **不裁剪**；
篡改字段但保留 `provenance.digest` → **报漂移并写回事实值**（只比 digest 字段看不见这种篡改，必须重算对象自身的 sha256）。

**第三层是骨架，不是已完成的读数**。它要求 `KUBECONFIG` 与 `HNB_E2E_DSN` 同时存在，缺任一即 `t.Skip` 并打印原因，
所以默认 `go test ./...` 在没有集群的机器上照样绿。有集群时它会 apply 一个**带完整审批锚（`approvedBy`、`operationId`）**
的 HnbOperation——最有说服力的伪造尝试——然后在 1.5s / 3.0s 两个采样点断言
`operations`、`runtime_intents`、`security_audit_events` 三张表的行数**一个都没涨**。
平台里任何执行路径都会先写审计行，所以行数不变比"没有重启"之类的间接指标更硬。

### 11.2 fake client 的语义偏差（别把绿灯读大）

fake dynamic client **不是** apiserver，`bypass_test.go` 自己装了 apply 处理器，原因有两条：

- fake tracker 要求对象**先存在**才能 patch，而 apiserver 在首次 server-side apply 时会建对象；
- fake 的 apply 走 strategic merge，对 unstructured 的 `metadata` 键直接报
  `unable to find api field in struct Unstructured for the json field "metadata"`。

替代实现是**顶层键整体覆盖**（payload 命名的键取自 payload，没命名的键不动），`metadata` 按键合并
（否则 status 子资源的 apply 会把 spec apply 写下的 label 抹掉，下一次 `ListManaged` 就看不见对象）。
因此第二层证明的是"控制器每轮会重写自己拥有的内容"，**不**证明字段归属与冲突解决——那是第三层的事。
`fake` 的 List 在客户端侧按 label 过滤，这一点与集群一致，不是偏差。

### 11.3 已知缺口（登记，不当成已解决）

- **第三层从未在集群上跑过**：本机无 kube 上下文，`TestAppliedProjectionDoesNotQueueWork` 本次是 `SKIP`。
  报告里写"skip"而不是"pass"，是因为跳过不等于通过。
- **CRD 装不装由部署方决定**：骨架测到 CRD 不存在时会 skip 并提示"install the hnb chart"，它不替部署方装 chart。
- **GitOps 侧的运行时证据仍只有渲染前置条件**：`Render` 的拒绝规则在单测里覆盖（无 `operation_id`/`approved_by` 即 refusal），
  真 Argo/Flux 控制器行为未验。
- **守卫会挡合法的第二消费者**：将来若真有组件需要读投影，必须先改这条守卫并说明它为何不构成执行通道。
  这是刻意的摩擦，不是遗漏。
- **`cmd/apiserver` 的集群运维路径**有自己的 RBAC 与审批，不受本守卫约束——它不读 `platform.hnb.io`，走的是 provider 通道。

### 11.4 本轮验证读数

| 项 | 命令 | 结果 |
|---|---|---|
| 结构守卫（3 个用例） | `cd cmd/projection-controller && GOWORK=off go test ./internal/e2e/ -run 'TestNoComponentConsumesProjectionCRDs\|TestProjectionWriterHoldsNoSubscriptionVerbs\|TestNoWorkloadKindIsGranted'` | ✅ 通过 |
| 守卫的负向对照 | 临时在 `alert-manager` 模板写 `platform.hnb.io` / 在 `pkg/db` 写同名字符串 / 在 rbac 加 `"watch"` | ✅ 三处分别红在预期断言行，恢复后复绿（探针文件已删除） |
| 调用日志与裁剪/漂移（5 个用例） | 同上，`go test ./internal/e2e/` | ✅ 通过：整轮动作全在 `platform.hnb.io`、无 `create`；手工同标签对象未被裁剪；篡改被报 `spec content does not match its recorded digest` 且写回事实值；apply 失败被如实返回 |
| 真集群骨架 | `KUBECONFIG=… HNB_E2E_DSN=… go test ./internal/e2e/ -run TestAppliedProjectionDoesNotQueueWork` | ⏭ `SKIP`：本机无 kube 上下文（`invalid configuration: no configuration has been provided`）。**未执行，不计为通过** |
| RBAC 收紧后的整包约束 | WSL：`python3 -m unittest test_candidate_components` | ✅ 32/32 |
| CRD 渲染接线 | WSL：`python3 -m unittest test_crds` | ✅ 25/25 |
| Profile 渲染 | WSL：`python3 -m unittest test_profiles` | 41 项 0 failure，4 个 ERROR 与 HEAD 基线逐条相同（调 `go` 时 `FileNotFoundError`，WSL 没装 go） |
| 模块编译/vet/全量测试 | `cd cmd/projection-controller && GOWORK=off go vet ./...`、`go test ./...` | ✅ 全绿 |
