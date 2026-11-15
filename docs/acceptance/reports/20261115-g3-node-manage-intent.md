# 2026-11-15 G3 node manage intent/BFF code slice

## Scope

Wired the first node lifecycle vertical in code: `ManageNode` intent through
platform-api engine/planner, apiserver BFF/IAM, and the Kubernetes lifecycle
provider. This covers cordon/uncordon only; no live Operation/Portal E2E and no
drain/upgrade.

## Contract

`ManageNode` is a target-scoped cluster intent:

```json
{
  "apiVersion": "hnb.io/v1",
  "kind": "ManageNode",
  "metadata": { "idempotencyKey": "...", "correlationId": "..." },
  "spec": {
    "targetId": "<uuid>",
    "targetKind": "KubernetesTarget",
    "expectedVersion": 1,
    "parameters": { "action": "cordon", "nodeName": "worker-1" }
  }
}
```

- `action`: `cordon` or `uncordon` only.
- `nodeName`: RFC-1123 subdomain, max 253 chars.
- Edge targets are rejected/UNSUPPORTED.

## Code changes

- Runtime-intent schema/kind enum and compatibility matrix add `ManageNode` /
  `node-manage`.
- Engine validation, planner step `runtime_target.kubernetes.node-manage`, and
  operation type `config_change`.
- Apiserver BFF allowlist/validation and IAM action (`cluster:update`).
- Provider `node-manage` action reads the parameters and patches
  `Node.Spec.Unschedulable`; cordon/uncordon unit test covers idempotent behavior.
- Contract schemas updated for the new kind, action enum and parameter shape.

## Verification

```bash
go test ./pkg/iam ./cmd/apiserver/internal/middleware ./cmd/apiserver/internal/handler \
  ./cmd/platform-api/internal/engine ./cmd/runtime-target-lifecycle-provider/internal/provider -count=1
go build ./cmd/platform-api ./cmd/apiserver ./cmd/operation-worker ./cmd/runtime-target-lifecycle-provider
```

Passed.

## Not done

- The live functional cluster was not rebuilt/redeployed, so no live Operation
  E2E was executed; an old apiserver accepted only the prior kind list.
- No Portal/Playwright node action, no drain, remove/replace or rolling upgrade.
- No conformance record bound to production target/image.
- No production evidence; G0 remains blocked.
