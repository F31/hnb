# Production evidence grading

## Levels

| Level | Allowed environment | Production use |
|---|---|---|
| `lab` | kind, single host, fixture, mock, WSL, synthetic target | never |
| `functional` | real Kubernetes/containers but not the production topology; output must include `functionalTest=true` and `productionAuthorized=false` | never |
| `production` | formal release lock/bundle, real Ubuntu 24.04/amd64, 3 independent AZ, trusted CA/DNS, Harbor HA,禁公网, approved SLO | yes, only for the tested matrix |

## Required fields for a production evidence record

- `requirementId`: stable `PLC-*` ID from the spec.
- `level`: `production` only after all environment conditions are met.
- `releaseLockDigest`, `chartDigest`, `cliDigest`, `imageDigests`, `migrationChecksums`.
- `profile`, `backing`, `os`, `kubernetes`, `cni`, `csi`, `gateway`.
- `targetUid`, `namespace`, `environment` (AZ/host/network isolation).
- `startedAt`, `finishedAt`, `result`, `reportPath`, `operator`.
- `approvedBy`, `approvedAt` for SLO/GA evidence.

## Rules

1. `kind`, `fixture`, `mock`, `synthetic release`, single-host, same-host registry,
   network block only without failure-domain proof are `lab/functional` only.
2. `functionalTest=true` or `productionAuthorized=false` evidence cannot satisfy a
   production closure item.
3. Every `done` item in `docs/acceptance/production-closure-register.yaml` MUST
   reference at least one `production` evidence record.
4. Evidence is invalid when the release digest, target UID, profile, OS/K8s,
   CNI/CSI/Gateway, or environment no longer matches.
5. Expired conformance, stale evidence, missing reports, or secret leakage cause
   fail-closed `blocked`.
6. Production evidence reports are immutable; corrections create a new report and
   mark the old one superseded.
7. Evidence must not contain Secrets, private keys, tokens, customer data or raw
   credentials; scanner output is redacted.

## Storage layout

```text
docs/acceptance/reports/<date>-<topic>.md
docs/acceptance/evidence/<release>/<requirement>/<run>/report.json
docs/acceptance/production-closure-register.yaml
```

## Functional evidence already on file

The 2026-11-14 install/upgrade/rollback/restore/RTO/RPO/registry/Harbor reports are
`functional` or `lab`. They must keep their non-production markers and cannot be
copied into a production closure entry.
