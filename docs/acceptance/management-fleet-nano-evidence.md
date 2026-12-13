# HARD-009 management fleet / Nano-Edge acceptance evidence (template)

**Status: NOT RUN.** This is a template for the register in
[`management-fleet-nano-evidence.yaml`](management-fleet-nano-evidence.yaml).
It is not proof that a management cluster was installed, that a fleet failed
over, that an edge node ran offline, or that a real Karmada was exercised. Do not
copy a filled copy of this file into a production closure entry until the real
run exists.

Gate: `python3 scripts/fleet_evidence.py --require-accepted`.

## What this gate refuses

The chart gates (`profile-gate.yaml`, `overlays/nano.yaml`) and the hnbctl shape
tests prove the **manifest boundary** — which components render, which replicas,
which backings. They do not prove runtime behaviour, and the gate rejects them:

| Rejected as proof | Why |
| --- | --- |
| `method: render` / `method: unit` | proves the template set, not a running cluster |
| `level: lab` | kind, single host, fixture, synthetic target |
| `level: functional` | real containers, but not the production topology |
| `functionalTest: true` | the record says itself it is not production |
| `productionAuthorized: false` | nobody authorized production use |
| a template or missing file as `reportPath` | there is no run report |
| an empty `artifactDigests` | nothing was captured |

Every record needs `level: production`, `functionalTest: false`,
`productionAuthorized: true`, `approvedBy`, `approvedAt`, a sha256
`releaseLockDigest`, a `targetUid`, an existing report with a sha256 digest, and
assertions proven by one of `live-drill` / `live-scan` / `measured` /
`upstream-run`. A record with a single defect counts for **nothing** — partial
credit would let an honest assertion carry a dishonest run.

## ManagementFleet assertions

| Assertion | Minimum proof | Method | Positive signal | Negative control that must fail |
| --- | --- | --- | --- | --- |
| `external-postgresql-bound` | management cluster serving platform data through a PostgreSQL outside the cluster | `live-scan` | server-side `pg_stat_activity` shows the management cluster's connections; `kubectl -n hnb get cluster.postgresql.cnpg.io` is empty | pointing `DB_DSN` back at the bundled CNPG instance |
| `external-jetstream-bound` | external JetStream carries outbox and commands | `live-scan` | `nats stream ls` on the external cluster shows the platform streams; no NATS StatefulSet in `hnb` | `global.backings.bundled` override |
| `bundled-data-plane-absent` | no in-cluster data plane stayed behind | `live-scan` | zero bundled PG/NATS workloads, zero matching PVCs | a leftover StatefulSet/PVC from a previous bundled install |
| `fleet-failover` | loss of one external data-plane node does not stall delivery | `live-drill` | recorded RTO/RPO for read model and command path; no duplicated command execution | a drill that only restarts a pod on the same host |
| `no-target-side-workloads` | management cluster runs no target-side workload | `live-scan` | no `cluster-agent` Deployment, no `hnb-core-provider`, no DaemonSet outside the documented node-level allow list | `--set cluster-agent.enabled=true` |
| `fleet-read-model-live` | a real tenant reads real targets | `measured` | `GET /api/v1/fleet/targets` returns the tenant's targets; `health` matches `runtime_targets` verbatim; `notModeled` lists `policies`/`drift` | inferring `healthy` from node counts or from "no alerts" |
| `fleet-upstream-real-run` | a real Karmada control plane serves the declared APIs | `upstream-run` | preflight passes; a `propagationpolicies` write takes effect on a member; recorded Karmada version | fake discovery; `realUpstreamRun: none` |

`fleet-upstream-real-run` is the blocking assertion today: the compatibility
contract declares Karmada `supported-with-limits` with
`evidence.realUpstreamRun: none`, and OCM has no adapter at all. A management
fleet cannot be certified while the scheduler it delegates to is unexercised.

## Nano assertions

| Assertion | Minimum proof | Method | Positive signal | Negative control that must fail |
| --- | --- | --- | --- | --- |
| `edge-node-install` | overlay installs on one real edge node | `live-drill` | eight single-replica workloads ready; core/tunnel/agent/rbac/runtime paths respond | portal, market, routing or CNI present |
| `offline-reconnect` | node survives a real network cut | `live-drill` | registered targets and queued commands survive; no duplicate execution on reconnect | a pause of the agent process instead of a link cut |
| `upgrade-direction-enforced` | upgrade is one-way | `live-drill` | Nano -> Minimal accepted and observes the new components; Minimal -> Nano rejected by `SupersetOf` | a downgrade that silently drops capabilities |
| `resource-budget` | measured footprint on the stated hardware | `measured` | CPU/memory/disk per component against a published budget | requested values, not measured usage |
| `single-node-no-ha-claim` | Nano is never counted as HA | `live-scan` | single replica per workload, bundled backings, no PDB/anti-affinity HA claim | a report describing Nano as highly available |

## Register record shape

```yaml
evidence:
  - requirementId: HARD-009
    profile: ManagementFleet
    level: production
    functionalTest: false
    productionAuthorized: true
    approvedBy: <name>
    approvedAt: 2026-12-20T09:00:00Z
    releaseLockDigest: <sha256 of the release lock used>
    targetUid: <management cluster target uid>
    startedAt: 2026-12-20T08:00:00Z
    finishedAt: 2026-12-20T11:30:00Z
    expiresAt: 2027-03-20T00:00:00Z   # optional; expired records are rejected
    result: passed
    reportPath: docs/acceptance/reports/20261220-management-fleet-acceptance.md
    artifactDigests:
      report: <sha256>
      scan: <sha256>
    assertions:
      - id: external-postgresql-bound
        method: live-scan
```

Then flip `status: accepted`, `certificationClaim: certified` and
`hnbctlEvidenceGateStatus: certified` **only** in the same change that flips
hnbctl `CurrentEvidence` — the gate fails with `GATE_DRIFT` if the register
outruns the CLI, because an installer that still refuses the profile must not be
described as accepting it.

## Current result

Both profiles are `blocked`, with 7 and 5 assertions respectively uncovered. No
report in this directory satisfies either profile.
