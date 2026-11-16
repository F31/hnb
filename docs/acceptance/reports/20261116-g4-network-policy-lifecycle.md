# 2026-11-16 G4 NetworkPolicy provider-backed lifecycle

## Scope

- Environment: cloud target `host-cluster` (`00000000-0000-4000-8000-00000000000a`)
- Evidence level: functional / lab
- Production authorization: **false**
- Offline install certification: **false**

## Closed path

Two target-scoped RuntimeIntents were added:

```text
ApplyNetworkPolicy
DeleteNetworkPolicy
```

They flow through:

```text
apiserver BFF
  -> platform-api validation / IAM / planner / Operation
  -> operation-worker
  -> runtime-target.lifecycle.kubernetes
  -> target Kubernetes NetworkPolicy API
```

The provider step is:

```text
runtime_target.kubernetes.network-policy
```

Apply rejects takeover of a policy unless `hnb.io/managed-by=hnb-network-policy`.
Delete requires the expected UID and the same ownership label.

## Cloud evidence

Apply:

```text
operation: 12c13068-3499-4c4a-a519-fe1e8800788d
status: succeeded
policy: default/hnb-e2e-netpol
uid: 15727d6a-8b07-463f-bac2-961d0eabd560
labels: hnb.io/managed-by=hnb-network-policy
policyTypes: [Ingress]
```

Delete:

```text
operation: 436b5029-8bde-4b6b-acee-6e1a56acdb44
status: succeeded
GET networkpolicy after delete: HTTP 404
```

Both operations required and received explicit approval. Two earlier attempts
failed closed and are retained as negative evidence:

```text
8a708fad-...: pinned provider digest did not match operation-worker config
898cc28f-...: target credential lacked get networkpolicies permission
```

The negative failures did not mutate the target. The credential RBAC was then
extended for NetworkPolicy get/list/watch/create/update/patch/delete.

## Preview

`POST /api/v1/resources/clusters/{id}/network-policies:preview` remains the
non-mutating admission check. It rejects peers without a namespace selector with
`OVERBROAD_POLICY` and returns the normalized manifest plus digest.

Final re-verification after deploying `network-policy-v2` provider/platform and
`network-policy-v6` apiserver:

```text
apply Operation:  5f732ad7-9c37-46ed-80c1-6e55f2112ddd  succeeded
policy UID:       4e8bd8ec-14fe-4114-905b-f3a187ebc4c6
delete Operation: 712a752b-235e-4d0f-8d74-24e54bb8135c succeeded
post-delete GET:  404
```

## Portal full chain

The Container Portal NetworkPolicy form now:

```text
preview BFF -> ApplyNetworkPolicy/DeleteNetworkPolicy Intent
  -> Operation detail -> explicit approval -> success
```

Real-backend Playwright `web/e2e/real-network-policy-ui.spec.ts` passed on the
cloud target (final IDs):

```text
apply:  dda1f480-234b-49ae-a7cf-389e495544f1  config_change  succeeded
delete: 3b6f88bf-ef4f-492e-901f-8fe4fae81e1f  delete         succeeded
test:   1 passed (11.1s)
```

The run verifies the preview request, Intent submission, operation approval in
the Portal, the new policy appearing in the NetworkPolicy list, UI delete,
second approval, and the row disappearing. Container plugin routes were fixed
to carry `pluginId: 'container'`; previously direct and menu navigation failed
with `Component "Access" not found in plugin ""`. Intent submission now sets
`X-Trace-Id` equal to `X-Correlation-ID` so the request-id middleware cannot
rewrite the correlation and break header/body matching.

Lab-only setup used for this run:

- `host-cluster` bound to the default workspace;
- target `credential_ref` set to the 24h `host-cluster-node-manager` secret.

These are environment mutations, not chart defaults.

## One-step rollback

`RollbackNetworkPolicy` is a target-scoped Intent using the same
`runtime_target.kubernetes.network-policy` provider step. On every apply update,
the provider stores the previous spec and description in annotations:

```text
hnb.io/previous-spec
hnb.io/previous-description
```

Rollback requires the current UID and managed-by ownership, restores the stored
revision, and swaps the current revision into the previous slot so the action is
undoable. The Portal shows `回滚` only when a previous revision exists and routes
the Operation through approval.

Final real Portal run (create, update, rollback, delete):

```text
create:   b9133350-3a17-40f3-a211-82767db3e09c  config_change  succeeded
update:   d09f74ea-f0af-4a61-b656-4d206d5a8eed  config_change  succeeded
rollback: 6e9cc8d7-0442-42fb-a55e-74986b977ed6  config_change  succeeded
delete:   410c350a-02f4-4d61-9af7-190edde62511  delete         succeeded
Playwright: 1 passed (2.1m)
```

The E2E verifies description/port update, rollback restoring the prior
description, the rollback action only appearing after an update, and final
deletion. The agent's 5-minute service-token renewal causes 10-second proxy gaps;
the list verifier waits for reconnection and refreshes instead of treating the
transient 502 as a missing policy.

## Verification

```text
go test platform-api engine NetworkPolicy plan       PASS
go test apiserver BFF NetworkPolicy validation       PASS
go test runtime provider NetworkPolicy apply/delete  PASS
real apply Operation                                  succeeded
real delete Operation                                 succeeded
post-delete GET                                       404
```

## Limitations

- Portal create/update/delete/one-step rollback use preview + Intents; arbitrary
  version history and manifest diff are still missing.
- No ClusterwidePolicy; no rollback/policy-diff operation.
- The provider manifest action/evidence was added as lab metadata directly in
  PostgreSQL, and the operation-worker pinned digest was updated to match it.
  This is not a production conformance release process.
- The credential is the 24h `kube-system/hnb-node-manager` SA token.
- No production conformance, signing, HA or failure-domain evidence.
