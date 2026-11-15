# 2026-11-15 G3 node cordon/uncordon provider slice

## Scope

Implemented the first G3 code slice: Kubernetes provider actions for node
cordon/uncordon, with unit tests. This is not yet end-to-end: no Intent/BFF/Portal
wire-up, no drain/upgrade, and no Operation E2E.

## Changes

- `runtime_target.lifecycle.kubernetes` profile now exposes:
  - `runtime_target.kubernetes.node-cordon` -> `node-cordon`
  - `runtime_target.kubernetes.node-uncordon` -> `node-uncordon`
- `KubernetesManager.Apply` handles both actions:
  - requires `parameters.nodeName`;
  - reads the target node through the resolved kubeconfig client;
  - patches `Node.Spec.Unschedulable` true/false;
  - is idempotent when already in the desired state;
  - returns `nodeName`, `unschedulable`, `changed`.
- Unit test covers cordon and uncordon against a fake Kubernetes client.

## Verification

```bash
go test ./cmd/runtime-target-lifecycle-provider/internal/provider -count=1
```

Passed.

## Not done

- No new runtime intent kind, BFF handler or authorization mapping.
- No drain (pod eviction/PodDisruptionBudget/DaemonSet handling).
- No node remove/replace/rolling upgrade.
- No Operation/Portal/Playwright E2E or production conformance.
- No G0 3 AZ/worker environment.

This slice is provider-only and must not be counted as a completed node lifecycle.
