# 应用 binding 创建 API 与 Operation 回写（2026-11-12）

- 状态：**partial**。API 与回写代码、sqlmock 单测、PostgreSQL 16 集成测试通过；
  尚未构建 0.1.8 镜像做真实 HTTP/租户 B 验收。

## 1. 创建 API

`POST /api/v1/application-deliveries`（`ActionCreate`，tenant 取自可信上下文）：

| 字段 | 规则 |
|---|---|
| `targetId` | 必填 UUID；FK 必须属于当前 tenant |
| `namespace` / `releaseId` / `releaseVersion` / `workloadName` | 必填且有长度上限 |
| `serviceName` / `ingressName` / `pvcName` | 可选，≤253 |
| `resourceUid` | 可选，默认 `pending` |
| `status` | 可选，默认 `Planned`，限制在既有状态集 |

- `revision` 由服务端按 `(tenant,target,namespace,release)` 取 `max+1`；
  唯一约束冲突返回 **409**，目标不属于 tenant 返回 **400**。
- `GET /api/v1/application-deliveries` 现同时返回 `workloadName` / `serviceName`。

## 2. Operation 回写

worker 在应用 Operation 终止时（`applicationDeliveryId` tag）回写绑定：

| 终止态 | status | resource_uid | operation_id | 观测水位 |
|---|---|---|---|---|
| deploy/upgrade/rollback 成功 | `Deploying` | 首个成功步骤 `step_output.uid` | 当前 Operation | 目标 gen/rev |
| delete 成功 | `Deleted` | 保留原 UID | 当前 Operation | 目标 gen/rev |
| failed/cancelled | `Failed` | 有部署步骤输出则更新 | 当前 Operation | 目标 gen/rev |

- readiness 验证 `ready=true` 时提升为 `Ready`；自动记录的 `not_run` 不会降级。
- 未引入迁移；复用既有 `application_delivery_bindings`。

## 3. 验证

- sqlmock：创建默认值/revision、非法 UUID、23505→409、23503→400、List 新字段。
- PostgreSQL 16（`HNB_TEST_DSN` 门控）：
  - 创建 → revision 1 / Planned / pending → List 可读 → 清理；
  - deploy 回写 → `Deploying` + 步骤 UID + gen/rev；delete 回写 → `Deleted` 且保留 UID。
- `go test ./cmd/apiserver/internal/handler/... ./cmd/operation-worker/internal/store/...` 通过；
  `go build` 通过。

## 4. 待办

- 构建/安装 0.1.8，走真实 HTTP 创建与 tenant B `ActionCreate` 403。
- upgrade/rollback 尚未更新 `releaseVersion`/新 revision。
- 真实 Operation 的端到端状态迁移需在 0.1.8 候选重跑。
