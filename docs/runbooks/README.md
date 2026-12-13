# HNB Runbooks

| Runbook | Scope |
|---|---|
| `production-lifecycle.md` | install/upgrade/rollback, node replacement, Harbor failure, offline patch, full-group recovery |
| `slo-capacity-certificate.md` | SLO dashboard, capacity evidence, certificate expiry and rotation |
| `notification-delivery.md` | portal/webhook/email/SMS delivery, SMTP and retry evidence |
| `ops-alert-rules.md` | built-in target/node/outbox alert rules and resolution |
| `alert-drill.md` | controlled notification drill fire/resolve and evidence |
| `slo-burnrate-alerts.md` | proposed burn-rate alerts, blocked signals and response steps |
| `capacity-benchmark.md` | 1k/10k/100 benchmark harness, instrumentation and evidence grading |
| `management-fleet-acceptance.md` | management fleet and Nano/Edge assertions, live scans, failover and evidence register |
| `ha-failover.md` | in-cluster-ha data-plane failover (CloudNativePG, JetStream), abort conditions and lab boundaries — **blocked for production** |
| `backup-restore.md` | backup coverage, restore order, identity material, message-plane reconciliation — **blocked: functional restore only** |
| `security-rollout.md` | TLS, shared credentials, agent enrollment, RBAC and policy versions — **blocked: no trusted CA, plaintext control plane** |
| `rollback.md` | platform and application rollback, irreversible-migration rejection — **blocked: no production authorization route** |

Status: draft and code-path aligned; none of these documents is a drill
certificate. The four operator runbooks (`ha-failover`, `backup-restore`,
`security-rollout`, `rollback`) declare `status: blocked` and name their
blockers in front matter; the older prose documents are pinned as `legacy` and
are not yet converted to the schema. Production authorization requires separate
execution evidence.
