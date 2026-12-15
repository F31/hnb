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
  宣称 `clusterVerified/quotaProfileAssigned=true`、把 4.5 勾选或把 HARD-004
  写成已认证。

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
  `hnb.cloud/tenant-id` 与 `hnb.cloud/workspace-id`，已有冲突标签或命名空间
  缺失一律 fail-closed。`hnb.cloud/quota-profile` 仍**没有**平台配额档位模型去
  分配，代码也未注入；因此 `tenant-namespace` / `quota` 仍不可直接切 Enforce，
  且注入路径尚未在任何集群验证。
- 将镜像白名单从占位 `registry.hnb.local/` 改为实际安装 registry。
- 记录 Audit→Enforce 的分阶段变更记录与回滚演练；在此之前 4.5 复选框保持未勾。

## 4. 与生产就绪的关系

本交付只是策略清单与静态门禁，不是准入控制实施，也不是 HARD-004 的关闭证据。
`production-readiness-register.yaml` 中 HARD-004 仍为 `blocked`，平台仍
`productionAuthorized=false`。
