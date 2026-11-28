# G4 Storage/Network Code Slice

- Date: 2026-11-27
- Evidence level: lab/code
- Production authorized: false
- Real cluster E2E: not executed

## Scope

This slice closes implementation gaps in the storage and network lifecycle paths:

- Typed `CreatePersistentVolumeClaim` routing in platform planner.
- Typed `CreatePersistentVolume` / `DeletePersistentVolume` intents and provider actions.
- Container storage page PV create/delete moved off the direct proxy.
- Storage target health summary UI for Health/Capacity/SMART, with `Unknown` never shown as `Healthy`.
- Provider profile mapping for `pvc-expand`, snapshot create/restore/clone/delete and PVC delete.
- BFF DNS resolution diagnostics for Gateway/HTTPRoute hostnames.
- Cross-namespace HTTPRoute backend `ReferenceGrant` enforcement.
- Optional `ca.crt` trust validation and `trustStatus` certificate diagnostics.
- Runtime-intent authorization mapping for new storage and gateway intents.
- Contract consistency tests for intent kinds and compatibility actions.
- CNI provider binding BFF API and network-page install/upgrade/uninstall controls.
- operation-worker result consumer that advances CNI bindings from installing to ready/degraded and deletes on successful uninstall.
- CNI install/upgrade is refused while another provider binding exists on the same cluster, preventing accidental CNI replacement.
- Snapshot creation waits for `ReadyToUse` and fails closed on timeout instead of returning a pending snapshot as success.
- Provider manifests may declare multiple actions; conformance registration merges action-specific evidence and keeps the earliest expiry.
- Added Cilium `CiliumClusterwideNetworkPolicy` apply/delete typed intents and provider action
  `clusterwide-policy`; the network page now lists CCNPs and supports apply/delete.
  Policy trace BFF/UI calls the active CNI provider over NATS; live Cilium E2E remains open.
- Added shipped runtime-target provider manifests, an API manifest drift/bootstrap
  script, and a compatibility-matrix contract test. Bootstrap refuses to overwrite
  certified manifests unless conformance reset is explicit.
- ops-evaluator alerts for degraded CNI bindings and bindings stuck in pending/installing for more than 30 minutes.

## Validation

Executed locally:

```text
platform-api all tests       PASS
apiserver tests              PASS
runtime provider tests       PASS
iam/core tests               PASS
Go vet                       PASS
container typecheck/build    PASS
container API/component      PASS
resource typecheck           PASS
JSON / git diff --check      PASS
```

## Limitations

- No real cloud deployment or live Provider Operation/E2E.
- `CreatePersistentVolume` supports only NFS with Retain reclaim policy.
- `DeletePersistentVolume` deletes only unbound HNB-managed PV objects; NFS backend data is not cleaned.
- Bound/Released PV sanitize/reclaim provider remains unimplemented.
- Provider manifest actions must include the new storage and PV actions before production operations can resolve.
- Certificate trust validates optional `ca.crt`; no live private CA/client trust-chain drill.
- CNI binding installation now has a code path, but live install/upgrade E2E, network provider health probe and conformance evidence remain open.
- ClusterwidePolicy, external DNS/TLS probes and backend HTTP probes remain open.
