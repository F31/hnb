# Worker DAG dependsOn 派发修复（2026-11-12）

- 状态：**partial（功能通过，未进入 release lock）**。
- 关联：`20261112-s3-app-action-service-route.md`、`20261112-s4-candidate-0.1.4-httproute.md`。

## 1. 根因

- `platform-api` 的 `dispatchReadySteps` 只在 Operation 创建/审批时选出
  `depends_on IS NULL OR depends_on = '{}'` 的步骤。
- worker 只消费 `step-requested`；步骤成功后没有重新派发依赖它的后续步骤，
  因此带 `dependsOn` 的步骤长期 `pending`。

## 2. 修复

- `cmd/operation-worker/internal/store/operations.go`：
  - `commitStepResult` 在步骤 `succeeded` 后调用 `dispatchDependentStepRequests`；
  - 查询同一 Operation 中所有依赖均已 succeeded 的 pending 步骤；
  - 为每个步骤写入 `hnb.command.operation.step-requested.v1` outbox 事件；
  - outbox 幂等键使用步骤自身 `idempotency_key`，并用
    `ON CONFLICT (tenant_id, message_type, idempotency_key) DO NOTHING` 去重；
  - 修复了 SQL `$8` 的 text/uuid 类型冲突与 correlation_id NOT NULL 问题。
- worker 镜像：`harbor.hnb.local/hnb/operation-worker:0.1.7`，
  digest `sha256:25d1ca3374d2ddcbe735fec5013efc0d1b8d49c7336537afe8f97f81cf6cf40e`。
- apiserver 0.1.7 恢复 app action 的 `dependsOn`（deploy→service→httproute）。

## 3. 验证

- Store 集成测试 `TestCommitStepSuccessDispatchesDependentStep`：
  - 前置步骤成功后为依赖步骤写入 step-requested；
  - 重复派发被唯一键去重（count=1）。
- 实时 deploy（apiserver 0.1.7 + worker 0.1.7）：
  - Operation `de768afa-18b1-4d14-b680-eea9832e48e4` **3/3 succeeded**；
  - 步骤按依赖顺序：deploy → service deploy → httproute deploy；
  - HTTPRoute Accepted/ResolvedRefs，外部 GET（Host `app-route5.hnb.test`）→ **200**。
- 实时 delete：
  - Operation `36403bd9-bd36-4bdb-be70-f85193273e8f` pending_approval → 批准 → **3/3 succeeded**；
  - Deployment `0/0`，Service/HTTPRoute 删除，外部 → **404**。

## 4. 未闭环

- worker/apiserver 0.1.7 未进入 release lock/Chart/conformance。
- 早期 0.1.5/0.1.6 产生的 stuck Operation 仍留在环境（未清理/未重放）。
- 0.1.7 干净安装、S2 3.5 跨租户、binding 创建 API/Operation 回写仍未完成。
