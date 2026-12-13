# HARD-001 Production Readiness Report (template)

> Status: **template**. A filled instance becomes evidence only when every
> referenced artifact is a real, approved, release-pinned production run and the
> `scripts/validate_production_readiness.py` gate recomputes
> `productionAuthorized=true`. Copying this file with placeholders proves nothing.

schemaVersion: hnb.production-readiness-report/v1
change: production-platform-hardening
generatedAt: "<UTC timestamp of the run that produced this report>"
release: "<immutable release / lock digest>"
verdict:
  productionAuthorized: false        # must match the recomputed gate verdict
  reasonCodes: ["GATE_BLOCKED"]      # stable codes from pkg/core/readiness
  machineReadableState: "/api/v1/production-readiness"

## Gate-to-evidence map

One row per P0 gate. `evidence` must name a real report under `docs/acceptance/reports/`
with a matching sha256; `functionalTest: true` or a missing/expired report keeps the
gate blocked. `rollback` must name the verified rollback path (runbook + test).

| Gate | Status | Evidence (report path + sha256) | functionalTest | Scope (os/arch/k8s/cni/backing) | Rollback (runbook + verified test) |
| --- | --- | --- | --- | --- | --- |
| HARD-001 | blocked | — | — | — | `docs/runbooks/rollback.md` |
| HARD-002 | blocked | — | — | — | `docs/runbooks/ha-failover.md` |
| HARD-003 | blocked | — | — | — | `docs/runbooks/backup-restore.md` |
| HARD-004 | blocked | — | — | — | `docs/runbooks/security-rollout.md` |
| HARD-005 | partial | — | — | — | provider SDK migration/rollback doc |
| HARD-006 | partial | — | — | — | GitOps disable path (12.2) |
| HARD-007 | blocked | — | — | — | observability evidence template |
| HARD-008 | blocked | — | — | — | capacity envelope template |
| HARD-009 | blocked | — | — | — | fleet evidence register |
| HARD-010 | blocked | — | — | — | runbooks + threat/failure matrix |
| HARD-011 | partial | — | — | — | manifest signature/attestation rollback |
| HARD-012 | partial | — | — | — | migration/rollback rehearsal |

## Promotion claims

A claim is certified only when **all** gates are certified and its exact cell lies
in every gate's evidence scope. Uncovered combinations stay blocked.

| Claim | Cell | Status | Evidence |
| --- | --- | --- | --- |
| minimal-ubuntu-k3s-bundled | ubuntu-26.04 / amd64 / k8s 1.36.5 / cilium / bundled | blocked | — |
| liteha-ubuntu-k3s-in-cluster-ha | ubuntu-24.04 / amd64 / k8s 1.36.6 / cilium / in-cluster-ha | blocked | — |

## Honesty checks

- [ ] `productionAuthorized` in this report equals the recomputed gate verdict.
- [ ] Every `evidence` cell is a real file with a matching sha256 (no placeholders).
- [ ] No row has `functionalTest: true` while claiming certification.
- [ ] Scope covers the exact matrix cell of every promotion claim it supports.
- [ ] Rollback path names an existing runbook and a test that was actually run.
- [ ] The CLI (`hnbctl install/upgrade`) and Portal report the same verdict codes.

Current authoritative state: `docs/acceptance/production-readiness-register.yaml`
recomputes to `productionAuthorized=false`, archive `blocked`. This template is
the mapping skeleton (1.3), not an authorization.
