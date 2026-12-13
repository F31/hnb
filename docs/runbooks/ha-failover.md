---
schemaVersion: hnb.runbook/v1
id: RB-HA-001
title: HA failover (in-cluster-ha data plane)
status: blocked
scope: "LiteHA with backing in-cluster-ha: CloudNativePG 3 instances and JetStream 3 nodes"
owner: platform
requires:
  - maintenance-window
  - verified-backup
  - release-lock-digest
blockers:
  - "PLC-002: no three independent AZ, no worker nodes, no Harbor HA"
  - "production LiteHA preflight is BLOCKED; the only drill is a single-zone lab"
evidence:
  - level: lab
    report: docs/acceptance/reports/20261113-incluster-ha-failover.md
    observedAt: "2026-11-13"
    limitations: "3x2C/4GiB single-zone lab; one NATS node deleted; no etcd failure; no cross-AZ RPO"
  - level: functional
    report: docs/acceptance/reports/20261015-full-minimal-topolvm.md
    observedAt: "2026-10-15"
    limitations: "single-node topology and storage recovery only"
---

# HA Failover Runbook

> Status: **blocked for production**. The procedure below was executed once on
> real hosts (2026-11-13) but in a single-zone 3x2C/4GiB lab. The production
> closure register still lists PLC-002 as blocked, so following this document
> does not authorize a production HA claim. Every step that deletes a pod or
> drains a node is destructive: require a change record, a verified backup, a
> maintenance window, and a recorded correlation ID first.

## Preconditions

1. The installed profile is `LiteHA` with `global.backings=in-cluster-ha`, and
   `hnbctl matrix` reports LiteHA certified **for that backing**. A bundled
   backing is not HA; `HA_BUNDLED_NOT_HA` is a chart gate, not advice.
2. CloudNativePG reports `3/3` Ready instances and JetStream reports three
   ready nodes before you touch anything. If either is already degraded, this
   is an incident, not a failover drill.
3. The target is `FRESH` (`GET /api/v1/fleet/targets`, or the console target
   page). Stale inventory means the read model cannot confirm what is running.
4. A verified backup exists and its digest is recorded. Without continuous
   archiving, the backup is the only recovery point for the three databases.
5. You know which node hosts which pod, and whether that node carries a
   TopoLVM/HLVM local volume. Draining a node with a local volume loses data
   unless another replica exists.
6. The release lock digest, Chart digest and image digests match the approved
   change record.

Production use additionally requires the three AZs, dedicated workers and
Harbor HA that PLC-002 records as missing. None of them exists today.

## Abort conditions

Stop immediately, and do not delete another pod, if any of these is true:

- Fewer than two healthy CloudNativePG instances, or the JetStream meta group
  has no leader. Deleting one more pod then turns an outage into data loss.
- The old primary still accepts writes after promotion (split brain). Stop and
  collect logs; do not "fix" it by deleting pods.
- The pod you are about to delete is the only replica of a single-replica
  component **and** the maintenance window does not cover its downtime. Every
  component defaults to `replicaCount: 1` except `cluster-router` and `portal`;
  `availability.yaml` only renders a PDB when replicas are at least 2, so a
  single-replica component has no drain protection at all.
- The target node holds a local PV whose data has no other copy.
- The latest backup is older than the RTO/RPO you intend to claim.
- Identity or TLS material is unhealthy: a failover that also breaks login
  cannot be verified.

## Procedure

Record wall-clock timestamps at every step. The measured promotion time is the
only number you may report, and it belongs to this run, not to the 2026-11-13
report.

1. Capture the baseline:

   ```bash
   kubectl -n hnb-system get cluster postgresql \
     -o jsonpath='{.status.currentPrimary}{"\n"}{.status.readyInstances}{"\n"}'
   kubectl -n hnb-system get pods -l cnpg.io/cluster=postgresql -o wide
   kubectl -n hnb-system get pods -l app.kubernetes.io/name=nats -o wide
   hnbctl status --runs-dir <runs> --format json
   ```

2. Write a probe row through the platform API (an Operation or a known
   read/write marker) and record its identifier. Without it you cannot show
   that committed rows survived.

3. PostgreSQL primary failover: delete the current primary pod and let the
   operator promote.

   ```bash
   kubectl -n hnb-system delete pod <primary-pod>
   kubectl -n hnb-system get cluster postgresql -w
   ```

   Wait until `readyInstances` returns to 3 and `currentPrimary` names a new
   pod. Do not scale, patch or delete the Cluster resource during promotion.

4. JetStream node failover: delete exactly one NATS pod, never two.

   ```bash
   kubectl -n hnb-system delete pod <nats-pod>
   kubectl -n hnb-system get pods -l app.kubernetes.io/name=nats -w
   ```

   Confirm the stream count is unchanged. Do not `kubectl exec` a shell into
   the `*-scratch` image; it has no shell. Use the JetStream monitoring port or
   the platform API as the drill did.

5. Application layer: for each single-replica component that was on the lost
   node, wait for rescheduling. If a pod stays `Pending`, inspect the
   anti-affinity/PDB/scheduling reason before forcing anything. A single-replica
   component has no PDB, so nothing protects it during a drain; expect a short
   outage and say so in the change record.

6. Re-check the probe row, then confirm the control plane:

   ```bash
   hnbctl status --runs-dir <runs> --format json
   ```

## Verify

- CloudNativePG `3/3` Ready and `currentPrimary` is a different pod than the
  one you deleted.
- JetStream three nodes Ready, stream count unchanged.
- The probe row written in step 2 is still readable; that is the RPO=0 evidence
  for committed rows.
- Portal and public API login return 200; the Gateway probe passes.
- The target is `FRESH` again.
- Outbox drain resumes and no Operation is stuck in a non-terminal state.
- Measured promotion time (PG and NATS separately) is recorded with the run ID.

## Evidence

- `docs/acceptance/reports/20261113-incluster-ha-failover.md` — the single real
  drill: PG promotion 15,851 ms, NATS 12,523 ms, RPO=0 for committed rows.
  Its own boundary section says the environment is a lab, not a capacity or
  cross-AZ commitment.
- `scripts/production/ha-pdb-kind-drill.sh` — a kind drill that proves a
  `maxUnavailable: 1` PDB permits a drain without dropping below quorum. It
  runs on synthetic 3-replica workloads, **not** on product components whose
  default is one replica.

Neither is a production certificate. Do not attach these numbers to a
production RTO.

## Current limits

- Single zone, one NATS node deletion, no etcd failure, no cross-AZ RPO. PLC-002
  keeps production HA blocked.
- `Fused-3` remains blocked until real host-failure and zone evidence exists;
  this runbook does not cover it.
- Detection is mostly absent: a lost replica is visible in `kubectl` and in the
  fleet read model, but no rule watches restarts or failover events
  (`FM-001`/`FM-005` in the failure-mode matrix are `gap`).
- The 2026-11-13 run used self-signed or Traefik-default TLS, so a failover
  verification does not prove trusted TLS survives.
