# 配额体系 API 规范

## 概述

配额体系提供租户 → 集群分配、工作空间、命名空间三级额度管理。所有配额字段都必须**显式声明单位与 schema 版本**；未声明的写入被拒绝，读取按持久化数据自己声明的版本解释，绝不按新单位静默解读旧数据（`TENANT-011`）。

## 单位模型与数据模型

内部统一存储单位（schema version `2`）：

| 字段 | 内部单位 | 说明 |
|------|----------|------|
| cpu | 毫核（millicores） | 1000 毫核 = 1 核 |
| memory | MiB | 1024 MiB = 1 GiB |
| storage | MiB | 1024 MiB = 1 GiB |
| vgpu | percent | 1–100，0 表示不限 |
| vram | MiB | 0 表示不限 |
| gpu | 块（cards） | 0 表示不限 |

`0` 恒为「不限额」，不参与上限校验，**不表示「不允许」**；负值拒绝，`vgpu > 100` 拒绝。

对外展示 MAY 换算为核/GiB/TiB，但换算规则必须显式且可逆（`核 × 1000 = 毫核`，`Gi × 1024 = MiB`）。当前 Web 控制台直接展示内部单位，未做隐式换算。

### 配额声明（wire shape）

配额读写端点使用带声明的对象；六个数值字段与 `schema_version`/`units` 位于同一 JSON 对象：

```json
{
  "schema_version": "2",
  "units": {
    "cpu": "millicores", "memory": "MiB", "storage": "MiB",
    "vgpu": "percent", "vram": "MiB", "gpu": "cards"
  },
  "cpu": 2000,
  "memory": 2048,
  "storage": 4096,
  "vgpu": 0,
  "vram": 0,
  "gpu": 0
}
```

- `schema_version` 只接受 `"1"`（旧单位）与 `"2"`（上表单位），其它值拒绝。
- `units` 必须包含全部六个字段，且值必须与所声明版本的闭集完全一致；缺失、空值、未知字段或不匹配均返回 422 字段级错误（`schema_version`、`units.cpu`、…、`cpu`、…）。
- 解析后才进行版本换算：v1 的 `cpu` 核 ×1000、`memory`/`storage` Gi ×1024；v1 的 `vram` 以十进制 MB 表示，无法无损换成 MiB，遇到非零值拒绝。换算代码在 `pkg/core/quota_units.go` 与 `pkg/core/quota_declaration.go`。
- 创建/更新请求中完全省略 `quota` 表示「未提供任何客户端数值」，按全 0（不限额）处理；一旦提供 `quota`，必须携带完整声明。

### 持久化与迁移

迁移 `122_quota_schema_version.sql` 为 `tenants`、`workspaces`、`namespaces`、`tenant_cluster_allocations` 增加：

```sql
quota_schema_version SMALLINT NOT NULL DEFAULT 1
CONSTRAINT <table>_quota_schema_version_check CHECK (quota_schema_version IN (1, 2))
```

迁移**不原地改写旧行**：既有行由 DEFAULT 明确声明为 v1（旧单位），换算由读取路径显式执行。apiserver 的写入统一写 `quota_schema_version = 2`。回滚前若存在 v2 行则拒绝回滚，避免丢弃标记后旧读者按旧单位解读造成 1000×/1024× 静默损坏。

租户/工作空间/命名空间列表响应中内嵌的 `quota` 对象是**已按声明版本换算后的 v2 规范值**，不附带 `units`；需要单位声明的配额管理端点见下。

## API 端点

### 租户配额

- `GET /api/v1/tenants/{tenant_id}/quota` → 返回完整配额声明（v2）。
- `PUT /api/v1/tenants/{tenant_id}/quota` → 请求体为完整配额声明；缺版本/单位、单位不匹配、负值、vgpu 越界返回 422 字段级错误。约束：所有工作空间配额之和 ≤ 租户配额（0 不限）。
- `GET /api/v1/tenants/{tenant_id}/cluster-allocations` → `items` 为各集群分配，`total_quota` 为 v2 声明。
- `PUT /api/v1/tenants/{tenant_id}/cluster-allocations/{cluster_id}` → `quota` 为配额声明；工作空间总和不得超出集群分配。

### 工作空间配额

- `GET /api/v1/workspaces/{workspace_id}/quota` → v2 配额声明。
- `PUT /api/v1/workspaces/{workspace_id}/quota` → 完整配额声明；工作空间总和不得超租户在该集群的分配。
- `GET /api/v1/workspaces/{workspace_id}/namespaces/quota-remaining` → v2 配额声明（剩余额度，下限钳到 0）。
- `POST /api/v1/tenants/{tenant_id}/workspaces`、`POST /api/v1/workspaces` 的 `quota` 若提供，必须是完整声明；未提供则写全 0（不限额），不继承租户配额。

### 命名空间配额

- `POST /api/v1/tenants/{tenant_id}/namespaces`、`POST /api/v1/workspaces/{workspace_id}/namespaces`：`quota` 若提供，必须是完整声明并同时提供闭集 `quota_profile`（`small`/`standard`/`large`）；有 cluster_id 时校验集群分配。
- `PUT /api/v1/workspaces/{workspace_id}/namespaces/{namespace_id}`：`quota` 若提供必须是完整声明；省略时保留原配额（不会清零）。提供 `quota_profile`（或复用已有 `hnb.cloud/quota-profile` 标签）时按闭集档位校验写入值；仅更新元数据且已有档位时保持原标签。分配校验使用现有或指定的集群，不跳过。

### 应用组合预览

`POST /api/v1/application-plans:preview` 的 `resources` 必须携带 `schemaVersion`（`"1"`/`"2"`）与 `units`（`cpu`/`memory`/`storage`）；比较前换算到 v2 规范值，响中的 `resources` 回显 v2 声明。缺声明返回 `RESOURCE_UNITS_INVALID`（422）。

## 失败语义

- 未声明版本/单位：422 `validation failed`，`errors[]` 给出字段级原因；不写入任何记录。
- 持久化行的 `quota_schema_version` 不在闭集、JSON 非法、v1 的 vram 非零：读取 fail-closed（不返回被猜测的配额）。
- 三级配额逐级校验不可跳过；上限超出返回 400，且不写入。

## 边界与现状

- 这是 API/持久化层的版本化与换算实现，不构成真机或集群验证；准入策略仍为 Audit-only、未 apply 到任何集群（`docs/security/admission-policies.md`）。
- 命名空间创建/更新提供 `quota` 时必须同时提供闭集 `quota_profile`（`small`/`standard`/`large`）；apiserver 在写入仓储前用 `tenantlabels.CheckCoreQuotaWithinProfile` 按 TENANT-011 的毫核/MiB 校验 `cpu`/`memory`。已有 `hnb.cloud/quota-profile` 标签可复用；显式换档与已有标签冲突、空/未知档位或超出档位返回 422 字段级错误。没有档位声明时不提供 `quota` 仍是允许的“不限额”路径，不创建隐式默认档位。
- `quotaUnitCheckWired: true` 只表示上述 apiserver 写入路径已接线（`cmd/apiserver/internal/handler/quota_declaration.go`）；它仍不是准入控制器，`quotaUnitClusterVerified: false`，且没有 Audit/dryrun 观察窗口，`quota` 域不能直接切 Enforce。档位对照与 schema 版本读写是两个独立机制。
- 仓储层已在 Docker/CI PostgreSQL 之上演练 v1/v2 读、混合版本求和、v2 写回与 fail-closed（`TestPostgresQuotaSchemaVersionReadWrite`，CI integration job 运行）；数据库迁移演练在 `database/postgresql/scripts/test-migrations.sh` 中以 Docker `postgres:16` 执行。这不构成 HTTP API 全链路或任何真机/集群验证，完整三级配额链的上线证据仍未发布。
