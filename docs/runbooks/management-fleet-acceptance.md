---
schemaVersion: hnb.runbook/v1
id: RB-FLEET-001
title: "Management fleet and Nano/Edge acceptance"
status: legacy
owner: platform
scope: "management fleet and Nano/Edge assertions, live scans, failover and evidence register"
---

# Management fleet and Nano/Edge acceptance

How to produce the evidence that `docs/acceptance/management-fleet-nano-evidence.yaml`
requires. The register starts `blocked`; it only becomes `accepted` when every
assertion is covered by production evidence **and** hnbctl's `CurrentEvidence`
says the same. Neither half alone moves the gate.

```bash
python3 scripts/fleet_evidence.py                        # current state, always exit 0
python3 scripts/fleet_evidence.py --require-accepted      # exit 1 while blocked
python3 scripts/fleet_evidence.py --report /tmp/fleet-gate.md
```

## 1. Management fleet install (9.1, 9.2)

Preconditions: an external PostgreSQL and an external JetStream endpoint outside
the management cluster, both reachable from it, plus a target cluster already
imported as a `RuntimeTarget`.

```bash
hnbctl install --profile ManagementFleet \
  --set global.backings=external \
  --set externalPostgresql.dsnSecretRef=... \
  --set externalNats.urlSecretRef=...
```

The install must fail closed if either backing is bundled or mixed
(`MANAGEMENT_FLEET_REQUIRES_EXTERNAL_BACKING`), and must refuse `cluster-agent`,
`hnb-core-provider` or an override that adds them
(`MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT`). Those are render-time refusals; they
are **not** the acceptance evidence.

## 2. Live scans (nine of twelve assertions start here)

Capture command output as artifacts, not prose:

```bash
kubectl -n hnb get deploy,sts,ds -o wide
kubectl -n hnb get cluster.postgresql.cnpg.io,statefulset,pvc
kubectl get ds -A                       # must match the node-level allow list only
kubectl -n hnb get pods -o jsonpath='{..image}' | sort -u
```

Then, from the external services:

```bash
psql "$EXTERNAL_DSN" -c "select client_addr, application_name, state from pg_stat_activity"
nats --server "$EXTERNAL_NATS" stream ls
```

`fleet-read-model-live` needs a real tenant token, not an admin token, and the
returned `health` must be compared against `runtime_targets` row by row — an
inferred `healthy` is a finding, not evidence.

## 3. Fleet failover (9.1)

Stop one external data-plane node, not a pod on the same host. Record:

- time from fault to first successful `GET /api/v1/fleet/targets`;
- commands submitted during the window that executed twice (must be zero);
- RTO/RPO for the read model and the command path.

A single-pod restart or a same-host restart is not a failover and will be
rejected as `live-drill` proof.

## 4. Real Karmada run (9.5)

The compatibility contract currently declares
`evidence.realUpstreamRun: none`, so `fleet-upstream-real-run` cannot be covered.
To cover it: point `FLEET_BACKEND=karmada` at a real control plane, confirm the
startup preflight logs no `FLEET_BACKEND_*` failure, apply one
`policy.karmada.io/v1alpha1 PropagationPolicy`, and show the workload landing on
a member cluster. Record the Karmada version actually served — not the version
the adapter was written against.

## 5. Nano edge exercise (9.3)

```bash
hnbctl install --profile Nano --backing bundled
```

- `edge-node-install`: eight single-replica workloads ready, core/tunnel/agent/
  rbac/runtime paths responding, no portal/market/routing/CNI.
- `offline-reconnect`: cut the node's link, queue commands, restore the link.
  Pausing the agent process is not a network cut.
- `upgrade-direction-enforced`: Nano -> Minimal succeeds; Minimal -> Nano must be
  refused by `SupersetOf`. Capture both.
- `resource-budget`: measured `kubectl top` / cgroup usage, not requests.
- `single-node-no-ha-claim`: the same run must not describe Nano as HA.

## 6. Recording

Fill the record shape in
[`../acceptance/management-fleet-nano-evidence.md`](../acceptance/management-fleet-nano-evidence.md),
attach the report under `docs/acceptance/reports/`, then run the gate with
`--require-accepted`. Flip `hnbctlEvidenceGateStatus` and hnbctl
`CurrentEvidence` in the same change; otherwise the gate reports `GATE_DRIFT`
and stays blocked.

## What this cannot prove

A green gate proves the register is coherent and every claim points at a real
production run. It does not re-execute the drill. Chart tests, overlay renders
and the shape tests on hnbctl are manifest-boundary checks and are rejected as
assertion proof on purpose.
