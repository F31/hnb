# Fleet 读模型

## 目的

`GET /api/v1/fleet/summary` 给出的是**聚合计数**（集群数、节点 Ready 数、降级 Provider 数、风险集群）。它不能回答"这一台目标现在到底是什么状态、为什么被列为风险"。`GET /api/v1/fleet/targets` 补的是**逐目标读模型**，供 Fleet 视图渲染行级状态。

两者都是只读投影，**不产生新事实**：所有健康字段来自 `runtime_targets` 的已存储列，不由节点数量、最后上报时间或"没有告警"反推。

## 数据来源

| 维度 | 来源 | 说明 |
| --- | --- | --- |
| 身份 | `runtime_targets` | `id/name/display_name/target_type/connection_type/agent_version` |
| 生命周期 | `runtime_targets.lifecycle_state` | `UNKNOWN/REGISTERING/PROVISIONING/ACTIVE/UPGRADING/FAILED/DELETING/TERMINATED` |
| 健康 | `runtime_targets.health_state` | `UNKNOWN/HEALTHY/DEGRADED/UNHEALTHY` |
| 连通性 | `runtime_targets.connectivity_state` | `UNKNOWN/CONNECTED/DISCONNECTED` |
| 新鲜度 | `runtime_targets.freshness_state` | `UNKNOWN/FRESH/STALE`，由投影按 `stale_threshold_seconds` 计算，读模型不再重算 |
| 节点 | `runtime_target_nodes` | 未删除节点的总数与 `Ready` 数 |
| Provider | `provider_bindings` | `phase='degraded'` 计数 |
| 交付 | `application_delivery_bindings` | 每个 `(namespace, release_id)` 取最大 `revision` 的最新状态；`Ready` 记就绪，`Failed`/`FailedVerification` 记失败，`Planned`/`Deploying`/`Deleting` 视为在途，不算失败 |

响应中的 `notModeled` 固定为 `["policies", "drift"]`：**逐目标的策略绑定与 GitOps 漂移不在 PostgreSQL 里**（漂移在 CRD `status` 中由 projection-controller 计算），因此本读模型不查询、也不返回"空数组"或 `0` 来假装二者正常。前端必须把这两个维度渲染成"未建模"，不能渲染成"无策略/无漂移"。

## attention 原因与顺序

`attention` 是稳定有序数组，顺序不依赖 map 迭代：

1. `lifecycle_failed` / `lifecycle_deleting` / `lifecycle_terminated` / `lifecycle_unknown` / `lifecycle_unrecognized`
2. `connectivity_disconnected`
3. `health_unhealthy` → `health_degraded`
4. `freshness_stale`
5. `nodes_not_ready`（`total - ready > 0`）
6. `providers_degraded`
7. `delivery_not_ready`（最新 revision 中失败数 > 0）
8. `connectivity_unknown` / `health_unknown` / `freshness_unknown`
9. `*_unrecognized`：数据库出现枚举外的值，属于 schema 漂移，必须显式暴露

`Unknown` 本身就是一条 attention 原因。从未被观测过的目标不会被渲染成健康，这是与 SLO/告警一致的"缺样本即 Unknown"口径。

## 契约

```json
{
  "code": 0,
  "message": "success",
  "data": {
    "targets": [
      {
        "id": "…",
        "name": "prod-a",
        "displayName": "生产 A",
        "targetType": "kubernetes",
        "connectionType": "agent",
        "agentVersion": "1.30.0",
        "health": {
          "lifecycle": "ACTIVE",
          "health": "DEGRADED",
          "connectivity": "CONNECTED",
          "freshness": "FRESH",
          "lastKnownStateAt": "2026-12-12T10:00:00Z",
          "observedAt": "2026-12-12T10:00:05Z"
        },
        "nodes": { "total": 3, "ready": 2, "notReady": 1 },
        "providers": { "degraded": 0 },
        "delivery": { "bindings": 4, "ready": 3, "notReady": 1 },
        "attention": ["health_degraded", "nodes_not_ready", "delivery_not_ready"]
      }
    ],
    "count": 1,
    "limit": 200,
    "truncated": false,
    "notModeled": ["policies", "drift"]
  }
}
```

- 单页上限 `200`。查询取 `limit+1` 行，超出时 `truncated=true` 并截断——不静默丢行。
- 未携带可信上下文返回 `401`；查询失败返回 `500`，**不会**退化成空列表。空列表只代表"该租户确实没有目标"。
- 授权：`GET /api/v1/fleet/targets` 映射到 `cluster:list`，与 `fleet/summary` 一致；未登记的路由一律 `403`。

## 路由登记守卫

apiserver 的核心路由注册在普通 `http.ServeMux` 上，重复注册会直接 panic（服务启动失败）。本轮修复了 4 处历史重复（`fleet/summary`、`diagnostics/summary`、`alerts/{id}:claim`、`alerts/{id}:silence`），并加了两条源码级门禁：

- `cmd/apiserver/internal/router/routes_test.go`：核心路由表不得有重复 pattern，`fleet/summary` 与 `fleet/targets` 各恰好一次。
- `cmd/apiserver/internal/middleware/route_coverage_test.go`：每个已注册的核心路由必须在 `apiserverRoutes` 中有授权元数据，否则运行期会以 `403 route is not authorized` 静默失败。

## 未覆盖

- 没有前端页面消费 `/fleet/targets`；现有 `ClusterList.vue` 的 fleet 条只消费 `/fleet/summary`。
- 没有 `POST /fleet/policies`（设计中的策略写入），也没有逐目标策略与漂移的真实数据源。
- 没有分页游标：`truncated=true` 时调用方只能收窄筛选条件，不能翻页。
- 未在真实租户数据上跑过；SQL 只经 sqlmock 验证。
- 逐目标的 `policies`/`drift` 未建模；后端侧（Karmada/OCM）的 API 兼容边界见 `docs/fleet-backends-compatibility.md`。
