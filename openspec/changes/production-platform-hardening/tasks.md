## 1. Readiness Gate and Baseline

- [ ] 1.1 (HARD-001) Add machine-readable hardening gate reason codes and `productionAuthorized` computation.
- [ ] 1.2 (HARD-001) Add unit tests for blocked/expired/fixture-only evidence rejection.
- [ ] 1.3 (HARD-001) Add acceptance report template mapping each gate to evidence and rollback.
- [ ] 1.4 (HARD-001) Wire gate output into hnbctl install/upgrade and Portal readiness view.
- [ ] 1.5 (HARD-001) Run `openspec validate --all --strict` and record result.

## 2. Control-Plane HA and Single Points

- [ ] 2.1 (HARD-002) Add PDBs for apiserver, platform-api, operation-worker, portal, tunnel-server, Alertmanager.
- [ ] 2.2 (HARD-002) Add anti-affinity/topology spread and priorityClass for T0/T1 components.
- [ ] 2.3 (HARD-002) Make Alertmanager 3-replica capable and add notification idempotency test.
- [ ] 2.4 (HARD-002) Remove host-cluster static token path; migrate to enrollment/renewable session.
- [ ] 2.5 (HARD-002) Add single-point inventory and startup fail-closed checks for production profiles.
- [ ] 2.6 (HARD-002) Execute 3 AZ / 3 control-plane / 5-node HA3N install and single-node failure drill.
- [ ] 2.7 (HARD-002) Record RTO/RPO and attach evidence to the readiness gate.
- [ ] 2.8 (HARD-002) Add rollback verification for HA profile promotion.

## 3. Backup and Restore Execution

- [ ] 3.1 (HARD-003) Design additive execution schema for backup policy/task/restore/verification.
- [ ] 3.2 (HARD-003) Add migration and rollback for execution fields and retention/encryption references.
- [ ] 3.3 (HARD-003) Implement etcd snapshot executor and integrity verification.
- [ ] 3.4 (HARD-003) Implement PostgreSQL plane backup/PITR executor for platform/market/artifact.
- [ ] 3.5 (HARD-003) Implement NATS JetStream snapshot/restore executor.
- [ ] 3.6 (HARD-003) Implement Harbor metadata/object-store backup and restore executor.
- [ ] 3.7 (HARD-003) Implement secret/master-key backup and restore with encryption.
- [ ] 3.8 (HARD-003) Add restore verification checks for data, tenant identity, audit continuity, RTO/RPO.
- [ ] 3.9 (HARD-003) Add retention expiry candidate reporting and last-restore-point protection.
- [ ] 3.10 (HARD-003) Run clean-target restore drill and attach evidence.

## 4. Security and Supply Chain

- [ ] 4.1 (HARD-004) Add OIDC/LDAP/SSO configuration and group/role mapping contract.
- [ ] 4.2 (HARD-004) Add OIDC login/logout/refresh tests and tenant isolation tests.
- [ ] 4.3 (HARD-004) Add mTLS/SPIFFE design and service identity migration plan.
- [ ] 4.4 (HARD-004) Implement mTLS for control-plane internal calls with audit-only rollout.
- [ ] 4.5 (HARD-004) Add Kyverno/OPA admission policies for image source, tenant namespace, PDB and quota.
- [ ] 4.6 (HARD-004) Add cosign signature verification and Trivy/SBOM gate.
- [ ] 4.7 (HARD-004) Add secret/provider token rotation drill and revocation window test.
- [ ] 4.8 (HARD-004) Add security audit evidence and threat-model review checklist.

## 5. Provider Runtime Consolidation

- [ ] 5.1 (HARD-005) Extract shared provider runtime SDK contract and error/envelope package.
- [ ] 5.2 (HARD-005) Add SDK scaffold command and generated provider test harness.
- [ ] 5.3 (HARD-005) Migrate one read-only provider and one write provider to the SDK.
- [ ] 5.4 (HARD-005) Add multi-role binary mode for network/gateway/storage roles with role isolation tests.
- [ ] 5.5 (HARD-005) Add provider conformance compatibility tests for SDK-built providers.
- [ ] 5.6 (HARD-005) Document migration and rollback from independent provider processes.

## 6. Declarative Control, GitOps, and Policy

- [ ] 6.1 (HARD-006) Define CRD schema for RuntimeTarget, HnbOperation, HnbRelease, HnbBackupPolicy, HnbMaintenancePolicy.
- [ ] 6.2 (HARD-006) Implement projection controller from PostgreSQL facts to CRDs.
- [ ] 6.3 (HARD-006) Add reconcile/rebuild test for deleted or stale projections.
- [ ] 6.4 (HARD-006) Define GitOps handoff contract for release/OCI/approval output.
- [ ] 6.5 (HARD-006) Add Argo CD/Flux compatibility test and drift-report API.
- [ ] 6.6 (HARD-006) Add policy decision references to audit and Operation state.
- [ ] 6.7 (HARD-006) Verify CRD/GitOps paths cannot bypass RuntimeIntent/Operation approval.

## 7. Observability and SLO

- [ ] 7.1 (HARD-007) Add OpenTelemetry SDK/Collector wiring for BFF, platform-api, worker and providers.
- [ ] 7.2 (HARD-007) Propagate trace ID through NATS, outbox, audit and provider execution.
- [ ] 7.3 (HARD-007) Deploy Prometheus/Grafana/Loki/Tempo HA values and retention policy.
- [ ] 7.4 (HARD-007) Add SLO definitions for API, Operation, provider latency, alert delivery and restore RTO.
- [ ] 7.5 (HARD-007) Add burn-rate alerts and runbook links.
- [ ] 7.6 (HARD-007) Run 60-second critical alert drill and 72-hour soak.
- [ ] 7.7 (HARD-007) Attach trace/log/metric evidence to acceptance report.

## 8. Capacity and Performance

- [ ] 8.1 (HARD-008) Build benchmark harness for 1k targets / 10k operations / 100 concurrent submissions.
- [ ] 8.2 (HARD-008) Add PG/outbox/NATS/provider latency instrumentation to benchmark output.
- [ ] 8.3 (HARD-008) Measure baseline and publish supported capacity envelope.
- [ ] 8.4 (HARD-008) Optimize outbox batching, PG pooling/indexes and read-model projections based on measurements.
- [ ] 8.5 (HARD-008) Test outbox/NATS backlog recovery and duplicate-suppression bound.
- [ ] 8.6 (HARD-008) Evaluate Temporal/Cadence only if thresholds are exceeded; record decision.

## 9. Fleet and Lightweight Profiles

- [ ] 9.1 (HARD-009) Complete ManagementFleet profile install path with external PG/NATS.
- [ ] 9.2 (HARD-009) Verify ManagementFleet runs no target-side agent/CNI components.
- [ ] 9.3 (HARD-009) Add Nano/Edge capability boundary and fail-closed behavior.
- [ ] 9.4 (HARD-009) Add Fleet UI/read model for targets, policies, drift and health.
- [ ] 9.5 (HARD-009) Add Karmada/OCM integration compatibility tests.
- [ ] 9.6 (HARD-009) Record management-fleet and Nano/Edge acceptance evidence or keep blocked.

## 10. Documentation and Operability

- [ ] 10.1 (HARD-010) Generate architecture/module/migration/chart counts from repository facts.
- [ ] 10.2 (HARD-010) Fix README drift (Portal, migrations, module count, quick start).
- [ ] 10.3 (HARD-010) Add docs validation gate for stale architecture/supported matrix.
- [ ] 10.4 (HARD-010) Add threat model, failure-mode matrix and capacity model.
- [ ] 10.5 (HARD-010) Add support-bundle redaction/HTTPS/expiry tests.
- [ ] 10.6 (HARD-010) Add operator runbooks for HA, backup restore, security rollout and rollback.

## 11. Compatibility and Conformance

- [ ] 11.1 (HARD-011) Extend provider manifest with signature, expiry, compatibility and rollout fields.
- [ ] 11.2 (HARD-011) Enforce expired/unsigned/incompatible manifest fail-closed in planner.
- [ ] 11.3 (HARD-011) Add profile/evidence matrix tests for each promoted dimension.
- [ ] 11.4 (HARD-011) Add RuntimeTarget/Gateway/Edge/CRD compatibility tests.
- [ ] 11.5 (HARD-011) Add conformance renewal automation and drift alert.

## 12. Migration, Rollback, and Final Gate

- [ ] 12.1 (HARD-012) Add feature flags for CRD projection, SDK runtime, security enforcement and backup execution.
- [ ] 12.2 (HARD-012) Verify DB-only path works with CRD projection disabled.
- [ ] 12.3 (HARD-012) Verify security audit-only mode before enforcement.
- [ ] 12.4 (HARD-012) Add migration/rollback tests for every new schema/CRD.
- [ ] 12.5 (HARD-012) Run full Go/UI/chart tests, `go vet`, `openspec validate --all --strict`.
- [ ] 12.6 (HARD-001) Recompute production readiness and archive only with scoped evidence.
