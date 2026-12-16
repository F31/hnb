# 准入策略包（Kyverno + OPA Gatekeeper 等价策略，任务 4.5）

> 状态：**authored-not-applied**。本文件、`deploy/policies/kyverno/` 与
> `deploy/policies/opa/` 下的策略只是可审查、可门禁化的策略清单；仓库和任何
> 集群都没有部署 Kyverno 或 Gatekeeper 控制器，没有把策略应用到 API Server
> 准入链，也没有做过一次真实准入请求演练。不能把本交付描述为“准入控制已
> enforce”；Kyverno 全部为 Audit，OPA Gatekeeper 全部为 dryrun（Audit 等价）。

## 1. 范围

`docs/security/admission-policies.yaml` 是机器可读契约，绑定四个域：

| 域 | 策略文件 / ClusterPolicy | 覆盖 |
| --- | --- | --- |
| `image-source` | `deploy/policies/kyverno/image-source.yaml` / `hnb-image-source` | Pod 容器镜像必须来自白名单 registry（`registry.hnb.local/`）且带 `@sha256:` 摘要 |
| `tenant-namespace` | `deploy/policies/kyverno/tenant-namespace.yaml` / `hnb-tenant-namespace` | 租户命名空间 `t-<tenant>-w-<workspace>` 必须具备非空 `hnb.cloud/tenant-id`、`hnb.cloud/workspace-id` 标签；带租户标签的负载只能运行在租户命名空间 |
| `pdb` | `deploy/policies/kyverno/require-pdb.yaml` / `hnb-require-pdb` | `hnb-system` 中副本数 ≥2 的关键组件 Deployment 必须存在同名 PodDisruptionBudget |
| `quota` | `deploy/policies/kyverno/tenant-quota.yaml` / `hnb-tenant-quota` | 租户命名空间必须具备非空 `hnb.cloud/quota-profile` 标签；ResourceQuota 必须声明 core 硬限额 |

OPA/Gatekeeper 等价策略已编写在 `deploy/policies/opa/`，对应同样的四个域：

| 域 | 策略文件 | ConstraintTemplate / Constraint | 覆盖 |
| --- | --- | --- | --- |
| `image-source` | `deploy/policies/opa/image-source.yaml` | `hnbindimagesource` / `HnbImageSource` | Pod 容器（含 init/ephemeral）镜像必须匹配 `registryAllowlist` 前缀且满足 `@sha256:<64位十六进制>` 摘要模式 |
| `tenant-namespace` | `deploy/policies/opa/tenant-namespace.yaml` | `hnbtenantnamespace` / `HnbTenantNamespace` | 租户命名空间必须有非空 `hnb.cloud/tenant-id` 与 `hnb.cloud/workspace-id` 标签；带租户标签的 Pod 必须位于租户命名空间 |
| `pdb` | `deploy/policies/opa/require-pdb.yaml` | `hnbpdb` / `HnbRequirePdb` | `hnb-system` 中副本数 ≥ `minReplicas`（2）的关键组件 Deployment 必须有同名 PDB；通过 `data.inventory` 读取已同步 PDB，依赖 `deploy/policies/opa/sync-config.yaml` |
| `quota` | `deploy/policies/opa/tenant-quota.yaml` | `hnbtenantquota` / `HnbTenantQuota` | ResourceQuota 的 `spec.hard` 必须包含非空 `pods`、`requests.cpu`、`requests.memory`、`limits.cpu`、`limits.memory`；租户命名空间必须有非空 `hnb.cloud/quota-profile` 标签 |

`engine.opaGatekeeperEquivalents: authored-not-applied`；OPA 部分同样没有部署
控制器、没有 apply、没有真实准入请求。PDB 的 inventory 查询在缺少同步 Config
时结果为空并触发违规，属于 fail-closed 行为，而不是放行。

## 2. 失败关闭与默认动作

- 所有策略默认 `validationFailureAction: Audit`、`background: true`；仓库中不允许出现
  `Enforce`。提升到 `Enforce` 需要先在集群完成 Audit 观察窗口并记录证据，由后续
  任务/变更把提升落到集群侧，而不是只改本文件。
- `image-source`：所有容器（含 init/ephemeral）必须同时匹配白名单 registry 与
  `@sha256:` 摘要模式，不接受 tag 或无摘要镜像；实际 registry 地址在集群上线前
  按安装的 `global.imageRegistry` 替换，本仓库只锁模式与占位值。
- `tenant-namespace`：租户命名空间标签用 `?*` 要求非空；负载规则用 `deny` 条件，
  同时要求“带 `hnb.cloud/tenant-id` 标签”和“命名空间名不匹配租户模式”才拒绝，
  不会误伤平台命名空间里的无租户标签负载。
- `pdb`：仅在 Deployment 副本数 ≥2 时触发（前置条件），通过 `apiCall` 读取同命名空间
  的 PDB 名称列表，并要求 Deployment 名称在列表中；单副本组件不触发，与 chart
  `availability.yaml` 只为 replicaCount≥2 生成 PDB 的规则一致。
- `quota`：ResourceQuota 的 `hard` 必须包含 `pods`、`requests.cpu`、`requests.memory`、
  `limits.cpu`、`limits.memory` 且非空；租户命名空间必须声明平台分配的
  `hnb.cloud/quota-profile` 标签。
- OPA Gatekeeper：所有 Constraint 固定 `enforcementAction: dryrun`，不允许改成
  `deny` 或 `warn`；ConstraintTemplate 固定 `templates.gatekeeper.sh/v1` 与
  `admission.k8s.gatekeeper.sh` target，Constraint 固定
  `constraints.gatekeeper.sh/v1beta1`；PDB ConstraintTemplate 使用
  `data.inventory` 查同命名空间 PDB，配套 `deploy/policies/opa/sync-config.yaml`
  声明 `policy/v1 PodDisruptionBudget` 同步。
- 静态门禁 `scripts/validate_admission_policies.py` 拒绝：任何 Kyverno 策略改成
  `Enforce` 或任何 OPA Constraint 改成 `deny`/`warn`、契约宣称
  `clusterApplied/controllerDeployed/liveAdmissionTested=true`、删除任一域/规则/
  关键守卫、篡改 OPA 参数/守卫/同步 Config、删除租户标签注入契约/接线/测试或
  宣称 `clusterVerified=true` 或 `quotaProfileClusterVerified=true`、删除 quota
  profile 闭集/合并规则/测试或把 `quotaProfileAssigned` 改成 false、把 4.5
  勾选或把 HARD-004 写成已认证。

## 3. 上线前仍需完成

- 安装 Kyverno 控制器并把 `deploy/policies/kyverno/` 策略以 Audit 模式应用到集群，
  收集 PolicyReport，处理未解释违规与策略错误。
- 安装 OPA Gatekeeper 并 apply `deploy/policies/opa/` 的 ConstraintTemplate、
  Constraint 与 `sync-config.yaml`（全部保持 dryrun），收集违规事件；未 apply
  同步 Config 时 PDB 策略会按 fail-closed 持续报违规，不能据此声称策略失效。
- 租户标签注入分两层落地（`pkg/tenantlabels` 为唯一标签契约，不依赖
  Kyverno/OPA 控制器）：`cmd/kubernetes-provider` 只对匹配租户命名空间模式
  `t-<tenant>-w-<workspace>` 的工作负载注入 `hnb.cloud/tenant-id`（写进
  Deployment labels 与 Pod template labels，不改不可变 selector，平台命名空间
  不受影响）；`pkg/network` 的 Kube-OVN/Cilium/Calico 租户隔离在命名空间上合并
  `hnb.cloud/tenant-id`、`hnb.cloud/workspace-id` 与 `hnb.cloud/quota-profile`，
  已有冲突标签或命名空间缺失一律 fail-closed。
- `hnb.cloud/quota-profile` 的平台分配模型在 `pkg/tenantlabels/quotaprofile.go`：
  闭集 `small`/`standard`/`large` 三个档位，每档固定声明 `pods`、`requests.cpu`、
  `requests.memory`、`limits.cpu`、`limits.memory` 五个 ResourceQuota 硬限额；
  没有隐式默认档，空值或未知档位一律拒绝（`ErrUnknownQuotaProfile`）；
  `WithTenantNamespaceLabels` 合并会在标签冲突时失败关闭。隔离路径必须显式传入
  档位，验证或合并失败时不写入命名空间。
- `RenderTenantQuota` 把档位渲染成确定性的期望 `ResourceQuota` 对象
  `hnb-tenant-quota`（五个硬限额 + 租户/工作空间/档位标签，全部为副本）；
  `pkg/network` 的 `ensureTenantNamespaceIsolation` 先做只读预检
  （`prepareTenantNamespaceLabels` 解析档位并合并命名空间标签、
  `prepareTenantQuota` 渲染期望对象并与已有 ResourceQuota 比对），全部通过后
  才写：先 Update 命名空间标签，再对缺失的配额 Create；已存在的配额只在
  namespace、labels、hard limits 与渲染结果完全一致时通过，任何不一致（档位
  不同、硬限额被改、多出 hard key 或多余标签）一律 fail-closed
  （`ErrConflictingLabel`）且不覆盖，代码中不存在对 resourcequotas 的 Update。
  因此档位非法、命名空间标签冲突或已有配额冲突都不会产生任何写入（不会留下
  “标签已改、配额未建”的半写状态）。**边界**：两次写入不是 API Server 级
  原子操作——若命名空间 Update 成功而配额 Create 失败，重试会重跑完整预检并
  收敛（补建缺失配额）；渲染与 ensure 只在 fake dynamic client 单测中验证过，没有向任何真实集群 apply 或验证过该 ResourceQuota 对象，
  也没有在集群验证过准入策略或配额拒绝。**单位对照**：`ResolveQuotaProfileLimits`
  把档位解析为 `TENANT-011` 声明的显式存储单位（CPU 毫核、内存 MiB），
  `CheckCoreQuotaWithinProfile` 只按这些显式单位比对档位的 requests 上限
  （`0` 保持 `TENANT-011` 的「不限额」语义、负值拒绝、空/未知档位 fail-closed
  为 `ErrUnknownQuotaProfile`、超出返回 `ErrQuotaExceedsProfile`），不做任何
  隐式换算。**边界**：该对照已接入 apiserver 的命名空间配额写入路径，但只接受显式
  声明：创建/更新命名空间时提供 `quota` 必须同时提供 `quota_profile`（闭集档位），
  已有档位标签可复用但不能被静默放大；校验发生在仓储写入之前，失败返回 422 字段级
  错误，且不创建隐式默认档位、不做隐式换算。迁移 122 已为 `core.Quota` 增加
  `quota_schema_version` 标记，apiserver 按声明版本解释持久化数据并要求写入携带显式
  单位（见 `docs/api-quota-system.md`）。该接线只在 handler 层，仓储层与 `pkg/network`
  隔离路径仍不包含该检查；它不是准入控制器，也未在集群中验证，因此
  `quotaUnitCheckWired: true` 仅表示代码写入路径已接线，`quotaUnitClusterVerified: false`，
  `quota` 域仍不可直接切 Enforce，且注入路径尚未在任何集群验证。
- 将镜像白名单从占位 `registry.hnb.local/` 改为实际安装 registry。
- 记录 Audit→Enforce 的分阶段变更记录与回滚演练；在此之前 4.5 复选框保持未勾。

## 4. 与生产就绪的关系

本交付只是策略清单与静态门禁，不是准入控制实施，也不是 HARD-004 的关闭证据。
`production-readiness-register.yaml` 中 HARD-004 仍为 `blocked`，平台仍
`productionAuthorized=false`。
