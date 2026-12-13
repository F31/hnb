# Fleet 后端兼容性

## 边界

HNB **不自建多集群调度器**（design D8）。调度、成员注册、成员凭据与工作负载传播由上游 fleet 后端负责；HNB 负责 Fleet UI、策略意图、交付绑定与证据。因此"HNB 兼容某个 fleet 后端"这句话必须可被机器验证，否则它只是文档里的一句话。

契约的唯一来源是 `deploy/compat/fleet-backend-compat.yaml`（`hnb.fleet-compat/v1`）。Go 侧的执行点是 `cmd/karmada-provider/internal/fleetcompat`，由 `cmd/karmada-provider/main.go` 在启动时调用。

## 当前状态

| 后端 | 适配器 | 状态 | 说明 |
| --- | --- | --- | --- |
| Karmada | `cmd/karmada-provider` | `supported-with-limits` | 适配器存在并受门禁约束，但只在 fake client 上跑过；**没有任何真实 Karmada 版本被验证**，因此 `testedUpstreamVersions` 为空 |
| OCM | 无 | `unsupported` | 只有设计里的名字。没有 Placement 写入器、没有 ManagedCluster 读取器；`FLEET_BACKEND=ocm` 会直接拒绝启动 |

`supported-with-limits` 不是"已认证"。契约里的 `evidence.realUpstreamRun: none` 是事实记录，不是待填占位符；把它改成已执行，必须同时填 `executedAt`、`upstreamVersionObserved`、`scenarioSuite`，否则一致性门禁会失败。

## 声明的 API 面

Karmada 适配器当前只允许读写这些 API：

| Group / Version | Resource | 访问 | 用途 |
| --- | --- | --- | --- |
| `policy.karmada.io/v1alpha1` | `propagationpolicies` | write | 传播策略的创建/更新/删除 |
| `cluster.karmada.io/v1alpha1` | `clusters` | read | 成员列表与 `Ready` 条件 |

`policy.karmada.io/v1alpha2` 被登记为 **未测试版本**：适配器不说这个版本。若后端只提供它，启动前置会以 `FLEET_BACKEND_VERSION_UNTESTED` 拒绝启动，而不是写一个升级后可能被 webhook 拒绝的旧对象。若后端同时提供两个版本，前置通过，但在日志里把 `v1alpha2` 列为 `untestedServed`——这是升级临近的信号，不是健康信号。

## 启动前置与失败语义

`karmada-provider` 在消费任何消息之前执行校验：

1. 读 `FLEET_BACKEND`（默认 `karmada`）。
2. 后端未在契约中声明 → `FLEET_BACKEND_UNKNOWN`。
3. 后端声明为 `unsupported` → `FLEET_BACKEND_UNSUPPORTED`，**并且不会去连集群**（有测试保证 discovery 源不被调用）。
4. discovery 失败 → `FLEET_BACKEND_DISCOVERY_FAILED`（通常是被 RBAC 挡住或 API server 不可达）。
   **例外**：若只是部分 API group 不可用（`ErrGroupDiscoveryFailed`），不直接失败——前置用已发现的部分继续校验必需 API，并把失败的 group 写进告警日志。否则一个无关的 aggregated API（例如 metrics）抖动就会让 fleet provider 反复 crashloop；而若失败的是 Karmada 自己的 group，第 6 步仍会以 `FLEET_BACKEND_API_MISSING` 拦住。
5. discovery 返回空 → `FLEET_BACKEND_DISCOVERY_EMPTY`。
6. 必需 group/version 缺失，或 group/version 在但 resource 不在 → `FLEET_BACKEND_API_MISSING`。
7. 只提供未测试版本 → `FLEET_BACKEND_VERSION_UNTESTED`。

任一条失败都让进程以非零码退出。这是刻意的：适配器在"半可用"状态下继续运行，会出现 Operation 已提交、PropagationPolicy 被拒的静默脑裂，比不启动更危险。

排障顺序：

```sh
kubectl --kubeconfig "$KARMADA_KUBECONFIG" api-resources --api-group=policy.karmada.io
kubectl --kubeconfig "$KARMADA_KUBECONFIG" api-resources --api-group=cluster.karmada.io
kubectl --kubeconfig "$KARMADA_KUBECONFIG" auth can-i list clusters.cluster.karmada.io
```

- 两个 group 都不存在：`KARMADA_KUBECONFIG` 指向了普通业务集群，不是 Karmada 控制面。
- `clusters` 不在：Karmada 的 cluster CRD 未安装或被裁剪。
- 只有 `v1alpha2`：后端已升级，适配器落后；不要通过修改契约"修复"，应升级适配器并补真实上游运行证据。

## 门禁

| 门禁 | 证明什么 | 不证明什么 |
| --- | --- | --- |
| `go test ./internal/fleetcompat` | 决策表：缺失 API、资源缺失、仅新版本、空 discovery、未知/不支持后端、未测试版本共存 | 上游兼容性 |
| `go test ./internal/provider -run ServedResources` | 前置真的走 discovery，而不是信任配置 | 真实 RBAC |
| `python3 -m unittest test_fleet_compat`（`deploy/compat`） | YAML 与 Go 常量、`propagator.go` 实际使用的 GVR、reason code、执行点路径一致；OCM 不得被写成可用；无证据不得标 approved | 契约本身的正确性 |

`test_fleet_compat.py` 会扫描 `propagator.go` 里的 `Group/Version/Resource` 字面量：如果适配器开始说一个契约里没声明的 API（例如悄悄加了 `ClusterPropagationPolicy`），门禁失败。这是"代码漂移"而不是"文档漂移"。

## 未执行

- 没有对任何真实 Karmada 控制面运行过：admission webhook 对不可变 label 的处理、成员 `Ready` 条件的实际取值分布、策略删除的级联行为都未被验证。
- 没有 OCM 适配器，也没有 OCM 兼容性声明；`candidateApis` 只是未来范围，不构成承诺。
- 没有集群升级场景演练（`v1alpha1` → 仅 `v1alpha2`），只有决策表覆盖。
- 因此 9.5 保持未勾选，验收证据归 9.6。
