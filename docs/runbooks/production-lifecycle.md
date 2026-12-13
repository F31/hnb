---
schemaVersion: hnb.runbook/v1
id: RB-LIFECYCLE-001
title: "Production Lifecycle Runbook"
status: legacy
owner: platform
scope: "install/upgrade/rollback, node replacement, Harbor failure, offline patch, full-group recovery"
---

# Production Lifecycle Runbook

> Status: draft, code-path aligned, **not drill-certified**. Do not use this
> document to claim production readiness. Every destructive or HA-affecting step
> requires a change record, verified backup, maintenance window, and captured
> evidence. The current production closure register still reports blocked/partial
> requirements.

## 0. Common gates

Before any change:

1. Capture the active release lock digest, migration baseline, profile, backing,
   target IDs, and current Operation IDs.
2. Run `scripts/production/preflight-liteha.sh` and keep the full output.
   For Fused-3, set `HNB_TOPOLOGY=fused3` and label every fusion host
   `hnb.io/workload-host=true`; a control-plane NoSchedule taint or same-zone
   hosts remains a blocker.
   For 3+N, set `HNB_TOPOLOGY=ha3n` and `HNB_MIN_WORKERS=N` (N>1); both
   dedicated workers and extra workload-host fusion nodes are counted.
3. Verify the target lock with `hnbctl validate -f <config> --lock <lock>`.
4. Confirm a tested backup exists for every affected database plane.
5. Record the rollback lock and data compatibility decision before starting.
6. Use one correlation ID and idempotency key per Operation; never overwrite a
   terminal Operation in place.

Abort immediately if the release lock, Chart digest, image digest, migration
checksum, or compatibility matrix differs from the approved change record.

## 1. Installation

Follow `docs/deployment/s4-minimal-installation-runbook.md` for the certified
Minimal existing-cluster boundary. For LiteHA production candidates:

```bash
hnbctl validate -f hnb.yaml --lock release.lock.yaml
hnbctl render -f hnb.yaml --chart-package hnb-<version>.tgz \
  --bindings bindings.yaml --lock release.lock.yaml --output rendered.yaml
hnbctl install -f hnb.yaml --lock release.lock.yaml --runs-dir <runs> \
  --execute --chart-package hnb-<version>.tgz --bindings bindings.yaml \
  --migrations-dir migrations --yes --format json
hnbctl status --runs-dir <runs> --run-id <run>
```

Required evidence: preflight report, rendered image digests, migration baseline,
all workload readiness, identity login, target observation freshness, and the
final install run JSON. A rendered Chart is not an installation certificate.

## 2. Upgrade

```bash
hnbctl upgrade --to <Profile> -f hnb.yaml --format json
hnbctl upgrade --to <Profile> --execute --functional-test \
  --chart-package hnb-<version>.tgz --bindings bindings.yaml \
  --migrations-dir migrations --runs-dir <runs> --backup-verified
```

For a pinned platform change:

```bash
hnbctl platform upgrade --current-lock release-a.lock.yaml \
  --release-lock release-b.lock.yaml --api-reachable --db-compatible \
  --backup-digest <digest> --format json
```

Rules:

- Do not mix profile upgrade, backing change, and capability enablement in one
  window.
- Stop on any migration incompatibility or missing backup evidence.
- After the change, verify Portal/API/identity/tunnel/operation-worker, target
  freshness, storage, Gateway, and a read/write marker.
- Preserve the previous release lock and Operation history. Do not delete the
  old scan/SBOM/signature material.

## 3. Rollback

Rollback is a new Operation, never an in-place rewrite:

```bash
hnbctl platform rollback --current-lock release-b.lock.yaml \
  --release-lock release-a.lock.yaml --api-reachable --db-compatible \
  --backup-digest <digest> --format json
```

- Irreversible migrations block rollback unless an approved forward-fix exists.
- Restore data only from a verified backup whose content digest is recorded.
- Re-run readiness, target freshness, identity renewal, and application probes.
- Do not claim RTO/RPO until the measured restore report is stored.

## 4. Node replacement

Use the server-authoritative node Operation path; do not edit the read model
directly.

1. Cordon the node and record its UID, zone, roles, and workload evidence.
2. Ensure critical workloads have replacement capacity and the target has no
   single-zone dependency.
3. Use the Portal/API node replace request with expected version, idempotency
   key, and correlation ID. The current CLI exposes `hnbctl node add`; a
   certified generic node-remove/replace CLI is not yet available.
4. Drain/remove only after the replacement node is observed `ACTIVE`, `HEALTHY`,
   `CONNECTED`, and `FRESH`.
5. Verify PVC/VolumeAttachment recovery, Gateway endpoints, and Operation
   completion before uncordoning or deleting old node evidence.
6. Target retirement/decommission revokes pending enrollment credentials and
   active agent sessions in the same terminal operation transaction; audit
   rows are retained. Verify enrollment fails on the retired target.

Current limit: this remains a code-reviewed path, not a completed 3-zone node
replacement drill.

## 5. Harbor failure

1. Confirm Harbor readiness from `scripts/production/preflight-liteha.sh`; LiteHA
   requires at least two ready endpoints or an external HA endpoint.
2. Check trusted TLS and registry access from management and target nodes. A
   plain-HTTP fallback is not allowed.
3. Stop new release/install work; do not rewrite image references to tags.
4. If the registry is read-only or degraded, keep already-running workloads and
   use cached verified material only.
5. Restore the registry/backing store, then verify manifests by digest, signature,
   SBOM references, and pull-through on a disposable target.
6. Record the outage window, affected operations, cache state, and post-recovery
   digest verification.

No Harbor failover execution evidence exists yet in the production register.

## 6. Offline patch

Build/verify the transport bundle only from the approved lock:

```bash
scripts/production/build-airgap-bundle.sh \
  --config hnb.yaml --lock release.lock.yaml \
  --cache-dir <cache> --output <output>
hnbctl bundle verify --lock release.lock.yaml \
  --cache-dir <cache> --manifest <output>/bundle.json --format json
hnbctl bundle import --lock release.lock.yaml \
  --cache-dir <cache> --manifest <output>/bundle.json \
  --target-dir <isolated-target-cache> --format json
```

Import to the isolated environment, verify closure again, then apply the pinned
patch through the normal upgrade path. The bundle builder explicitly reports
`offlineInstallCertified=false`; local material completeness is not an offline
installation certificate.

## 7. Full-group recovery

1. Declare the recovery scope: platform DB, market DB, artifact DB, registry,
   object storage, identity/KMS, NATS, and target state.
2. Verify original install inputs and backup manifest without mutating anything:

```bash
hnbctl recovery verify -f hnb.yaml --receipt <receipt> \
  --backup-manifest <recovery-backup.json> --backup-dir <backup-dir> --format json
```

3. A production restore executor is not available. The functional PostgreSQL
   restore route is explicitly non-production:

```bash
hnbctl recovery restore -f hnb.yaml --backup-manifest <manifest> \
  --backup-dir <dir> --execute --functional-test --yes
```

4. For the current manual PostgreSQL procedure, follow `docs/restore-runbook.md`.
5. Restore in dependency order; keep target agents fenced until the control plane
   and identity are healthy.
6. Re-enroll agents, verify source-reset/generation behavior, then run application,
   storage, Gateway, alert, and SLO probes.
7. Record measured RTO/RPO, data-loss window, skipped objects, and residual risk.
   Do not mark recovery certified without independent evidence.

## 8. Evidence checklist

- Approved change record and maintenance window.
- Release lock digests, migration checksums, compatibility decision.
- Preflight output and backup digest.
- Operation IDs, correlation IDs, idempotency keys, terminal states.
- Post-change readiness, target freshness, storage, Gateway, alert/SLO probes.
- Rollback decision and measured RTO/RPO if recovery was exercised.
