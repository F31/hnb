## 1. Readiness Gate and Baseline

- [x] 1.1 (HARD-001) Add machine-readable hardening gate reason codes and `productionAuthorized` computation.
    - 2026-12-13 slice: the verdict lived only in a CI Python script (12.6); the runtime
      had no machine-readable readiness state. Added `pkg/core/readiness` — pure Go,
      zero new deps — with a closed reason-code vocabulary (15 codes), `GateState`/
      `EvidenceLevel`, fail-closed `Evaluate`/`EvaluateAll`, and
      `CurrentHardeningGates()`/`CurrentReadiness()` snapshots mirroring the register
      (6 blocked/6 partial, no production evidence). Kept as a dependency-free
      subpackage so a `GOWORK=off` build does not drag core's nats/prometheus deps.
    - Verified: `go test ./readiness/` in pkg/core passes; `GOWORK=off GOOS=linux
      go build ./...` clean for hnbctl (new `pkg/core/readiness` require+replace,
      no go.sum churn).
- [x] 1.2 (HARD-001) Add unit tests for blocked/expired/fixture-only evidence rejection.
    - `pkg/core/readiness/readiness_test.go`: all-production-gates positive control
      (proves not hard-coded false), plus blocked/partial/fixture/lab/synthetic/
      no-evidence/functional-test/stale/expired/uncovered-scope/missing-gate/
      blank-ID rejection, deterministic ordering and closed-vocabulary checks.
    - Verified: full readiness suite green on Windows Go 1.27 and under GOWORK=off.
- [x] 1.3 (HARD-001) Add acceptance report template mapping each gate to evidence and rollback.
    - `docs/acceptance/production-readiness-report-template.md`: one row per P0 gate
      with evidence path+sha256, functionalTest flag, scope cell and rollback path;
      promotion-claim table and honesty checklist. Indexed from acceptance README.
    - Boundary: a template, not evidence; current register still computes
      `productionAuthorized=false`.
- [x] 1.4 (HARD-001) Wire gate output into hnbctl install/upgrade and Portal readiness view.
    - Real bug fixed: install reported `productionAuthorized=!opts.functionalTest &&
      executed` and upgrade `!functionalTest` — a real non-functional install would
      claim production authorization with every P0 gate blocked. Both now use
      `readiness.CurrentReadiness().ProductionAuthorized` + emit stable reason codes.
    - platform-api exposes `GET /v1/production-readiness` (Public, read-only) with the
      Go verdict; Portal dashboard gains a read-only readiness view (`ProductionReadiness.vue`
      + `productionReadinessApi.ts`, route/menu/i18n) that renders the same codes and
      cannot promote a gate. `scripts/validate_readiness_wiring.py` (11 negative-control
      tests) binds the CLI call sites and the Go status snapshot to the register.
    - Verified: hnbctl `GOWORK=off GOOS=linux go build ./...` clean; platform-api build +
      `/v1/production-readiness` endpoint tests pass; Portal component vitest 2/2;
      wiring gate coherent on real tree with 11/11 fixture tests.
    - Boundary: no live install/upgrade was run against a cluster, and the Portal view
      was unit-tested with a mocked API client, not in a running console.
- [x] 1.5 (HARD-001) Run `openspec validate --all --strict` and record result.
    - Result recorded honestly: the active change passes `--strict`; the whole repo
      `--all --strict` is 27 passed / 17 failed — all 17 are pre-existing long-text
      (>500 char) warnings in unrelated specs/changes, not introduced here. Per 12.5's
      decision, CI runs this change in strict mode + the whole repo in non-strict mode;
      the 17 legacy strict warnings remain an open debt and were NOT modified to force green.

## 2. Control-Plane HA and Single Points

- [x] 2.1 (HARD-002) Add PDBs for apiserver, platform-api, operation-worker, portal, tunnel-server, Alertmanager.
  - Verified 2026-12-13: `availability.yaml` emits maxUnavailable=1 PDBs for all six named
    components (only when replicaCount>=2); `test_profiles.py` asserts coverage and
    drain/quorum math. `scripts/validate_ha_hardening.py` locks the component list,
    budget, replicated-only guard and chart tests (negative controls included).
  - Boundary: chart-render proof only; no live node-drain against a running cluster.
- [x] 2.2 (HARD-002) Add anti-affinity/topology spread and priorityClass for T0/T1 components.
  - Verified 2026-12-13: deployments emit `topologySpreadConstraints` (hostname + zone)
    and `priorityClassName` (critical/standard); `global.scheduling` in values.yaml
    pins the knobs; `test_candidate_components.py` binds the assertions. Gate locks all.
  - Boundary: render-time proof; no scheduler simulation under real zone failure.
- [x] 2.3 (HARD-002) Make Alertmanager 3-replica capable and add notification idempotency test.
  - Verified 2026-12-13: `lite-ha.yaml` sets `alert-manager.replicaCount: 3`;
    `deploy/monitoring/drill_evidence.py` rejects reused idempotencyKey/eventId/jobId
    across cycles. Gate locks both needles.
  - Boundary: static dedup assertion; no live 3-replica Alertmanager duplicate-delivery drill.
- [x] 2.4 (HARD-002) Remove host-cluster static token path; migrate to enrollment/renewable session.
  - Verified 2026-12-13: no static-token mint/consume pattern in non-test Go (gate scans
    pkg/ + cmd/); tenant credential source documents no static fallback; agent onboarding
    uses a signed session via `AgentTunnelTokenSigner`; single-use enrollment exchanges
    into renewable sessions with key-manifest rotation. Gate locks all four.
  - Boundary: static scan; no live token-revocation/rotation drill (see 4.7).
- [x] 2.5 (HARD-002) Add single-point inventory and startup fail-closed checks for production profiles.
  - Verified 2026-12-13: new `docs/acceptance/ha-single-point-inventory.yaml`
    (`hnb.ha-single-points/v1`) inventories five single points (PG/NATS/Alertmanager/
    provider/Harbor) with backing mode, mitigation and honest evidence states;
    every gateRef resolves in `profile-gate.yaml` and every componentRef is a real
    chart dir (Harbor = external). Existing fail-closed guards (HA_CONTROL_NODES_INSUFFICIENT,
    HA_BUNDLED_NOT_HA, IN_CLUSTER_HA_UNCONFIGURED, EXTERNAL_BACKING_MISCONFIGURED,
    MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT, STARTUP_REQUIRED_COMPONENT_MISSING) are
    locked by the gate. 17 negative-control tests prove no assertion is a rubber stamp.
  - Boundary: documentation + static binding, not a certified HA topology; evidence
    states are not-drilled/functional-drill/blocked, never "certified".
    Real HA3N install + single-node failure drill (2.6), RTO/RPO evidence (2.7),
    HA promotion rollback (2.8) remain OPEN and gated.
- [ ] 2.6 (HARD-002) Execute 3 AZ / 3 control-plane / 5-node HA3N install and single-node failure drill.
- [ ] 2.7 (HARD-002) Record RTO/RPO and attach evidence to the readiness gate.
- [ ] 2.8 (HARD-002) Add rollback verification for HA profile promotion.

## 3. Backup and Restore Execution

- [x] 3.1 (HARD-003) Design additive execution schema for backup policy/task/restore/verification.
- [x] 3.2 (HARD-003) Add migration and rollback for execution fields and retention/encryption references.
- [x] 3.3 (HARD-003) Implement etcd snapshot executor and integrity verification.
- [x] 3.4 (HARD-003) Implement PostgreSQL plane backup/PITR executor for platform/market/artifact.
  - [x] 3.4a Logical plane backup for all three planes, digest-verified, replayed into an isolated scratch database on a real PostgreSQL 16 rehearsal.
  - [x] 3.4b Physical base backup + WAL replay (PITR): `postgres-physical` kind (cluster-wide, plane rejected), migration 121 binds the `PG_LSN` anchor to the engine, and the `HNB_PG_PHYSICAL_DRILL=1` rehearsal replays a real base backup to an LSN taken between two writes, proving the second is withheld.
- [x] 3.5 (HARD-003) Implement NATS JetStream snapshot/restore executor: `pkg/core/backup/nats` (stdlib-only, drives the `nats` CLI), one artifact per stream selected by scope, live stream-state probe + digest/tar-entry-set/stream-binding cross-check on verify, credentials never persisted, restore refuses live/same server and reports 3.8 semantic checks as failed; tagged skippable drill + gate assertions added.
- [x] 3.6 (HARD-003) Implement Harbor metadata/object-store backup and restore executor: `pkg/core/backup/harbor` (stdlib-only, drives pg_dump/pg_restore + object CLI), both halves bound into one cluster-wide bundle (scope refused), inner metadata/object digests + member count cross-checked on verify, host-only provenance with credential rejection on read, restore needs isolated scratch targets distinct from live sources and rejects path traversal, 3.8 semantic checks fail-closed; tagged skippable drill + gate assertions added.
- [x] 3.7 (HARD-003) Implement secret/master-key backup and restore with encryption: `pkg/core/backup/secrets` (stdlib-only, drives the `age` CLI), one artifact per secret by scope, encrypt-only (plaintext removed before promotion, age armor verified), keyRef scheme:// pointer with no inline credentials, backup-id→secret binding + rehash cross-check on verify, restore requires isolated scratch target distinct from source, 3.8 semantic checks fail-closed; tagged skippable drill + gate assertions added.
- [x] 3.8 (HARD-003) Add restore verification checks for data, tenant identity, audit continuity, RTO/RPO: `pkg/core/backup/verification.go` (six check keys, 8 fail-closed verdict reasons, required-vs-budget split, no "skipped" outcome) wired through `EvaluateRestore` in every executor; gate locks the grading and that semantic checks stay failed until the real clean-target drill produces observations.
- [x] 3.9 (HARD-003) Add retention expiry candidate reporting and last-restore-point protection: `pkg/core/backup/retention.go` (report-only candidate decisions, ungoverned backups rejected, last verified restore point protected unless explicitly opted in, order preserved); gate locks the behavior. Actual expiry execution remains a separate audited pass.
- [x] 3.10 (HARD-003) Run clean-target restore drill and attach evidence: `pkg/core/backup/postgres/restoredrill_evidence_test.go` (`//go:build restoredrill`, DSN-gated) executed against a fresh isolated PostgreSQL 16 container with source/clean-target as distinct databases (`targetTableBeforeRestore=0`); all three planes recovered 250/250 rows, tampered dumps rejected, and `EvaluateRestore` re-graded each restore to `check_failed` (four 3.8 semantic checks still carry no production observations). Machine evidence `docs/acceptance/restore-drill-evidence.json` + report `docs/acceptance/reports/20261214-clean-target-restore-drill.md`; `validate_backup_execution.py` re-derives the verdict from the recorded checks so a hand-written pass is rejected. Functional/lab only — `productionAuthorized=false`, not a production SLO certificate.

## 4. Security and Supply Chain

- [x] 4.1 (HARD-004) Add OIDC/LDAP/SSO configuration and group/role mapping contract: `pkg/iam/external_identity.go` (stdlib-only) defines ProviderKind {oidc,ldap,sso}, ClaimSet (subject/tenant/groups), GroupRoleMapping→RBAC built-in roles/scopes, fail-closed `Validate` (inline secrets/non-https OIDC/missing claims/non-positive TTL/wildcard/duplicate/unknown-role/scope-mismatch all rejected), deterministic deny-by-default `Resolve`, and `NewLoginAllowed` (new logins denied when IdP unavailable). 11 named Go tests; functional config reference `deploy/rbac/external-idp-contract.yaml` + doc `docs/deployment/external-identity.md` (indexed). `validate_external_identity.py` (28 checks, 18 negative controls) locks closed-set parity with RBAC/Go, active guards and the non-production boundary; wired into CI. Explicitly the platform-consumes-IdP direction, distinct from `oidc-config-reference.yaml` (platform-as-issuer). Boundary: contract + functional reference only -- no live IdP handshake (4.2), no group-mapping rollout, `productionAuthorized=false`.
- [x] 4.2 (HARD-004) Add OIDC login/logout/refresh tests and tenant isolation tests: `pkg/iam/external_session.go` (stdlib-only, no network) is the fail-closed session lifecycle DECISION contract that turns 4.1 into login/refresh/logout + tenant isolation: `SessionState` closed set, `EvaluateLogin` (IdP outage/invalid-config/wildcard-tenant/issuer-mismatch/no-binding/stale-claim all denied), `EvaluateRefresh` (fresh assertion must match subject/tenant/issuer; sliding expiry capped at `authTime + MaxExternalSessionLifetime` 12h; no offline refresh), `CompleteRefresh` (re-checks immutable binding against pre-refresh session), `EvaluateLogout` (terminal/idempotent), `CanResume`, `EnforceTenantIsolation` (cross-tenant/wildcard/subject-drift denied). 16 named positive/negative Go tests; config `sessionLifecycle` section + doc "Session lifecycle decision contract" chapter (indexed). `validate_external_identity.py` 28→41 checks, 13 new negative controls, CI-wired. Boundary: fail-closed decision unit tests, NOT a live authorization-code/JWKS/end-session handshake or production evidence; HARD-004 stays blocked, `productionAuthorized=false`.
    - 2026-12-15 OIDC client slice: `pkg/iam/oidc_client.go` (stdlib-only) adds the relying-party client: discovery fetch+cache (exact issuer, all endpoints https/no userinfo/no fragment), JWKS fetch+cache with kid rotation, RS256-only ID-token verification (`none`/HMAC rejected before key lookup, RSA modulus >= 2048, `rsa.VerifyPKCS1v15`), issuer/audience/azp/exp/nbf/iat/nonce claim checks, PKCE S256 + state/nonce generation, authorization-code and refresh-token exchange, `CompleteLogin`/`CompleteRefresh` delegating to the 4.2 decision contract, and RP-initiated `LogoutURL`; HTTP redirects are never followed, response bodies bounded to 1 MiB, HTTP timeout 10s, client secret only in Basic auth. `pkg/iam/oidc_client_test.go` runs 8 tests against a local TLS fake IdP (`httptest.NewTLSServer`, RS256 key rotation, invalid alg/signature/nonce/issuer/audience/expiry/claims, wrong state, non-JSON token response, tenant-drift refresh denial). `deploy/rbac/external-idp-contract.yaml` adds `oidcClient` (`status: local-fake-idp-only`, `liveIdPTested: false`, `productionAuthorized: false`); doc section added. `validate_external_identity.py` 41→46 checks, negative controls 31→42. Boundary: exercised only against a local fake IdP; no real Dex/Keycloak/LDAP server was contacted, no keyless flow, not wired into an HTTP handler and not production evidence.
- [x] 4.3 (HARD-004) Add mTLS/SPIFFE design and service identity migration plan: `docs/security/mtls-spiffe-design.yaml` + `docs/security/mtls-spiffe-design.md` pin the canonical `spiffe://{trust_domain}/ns/{namespace}/sa/{service_account}` shape, exact peer matrix for six control-plane workloads, short-lived SVID targets, no plaintext fallback, and an audit-only → read-enforce → write-enforce migration with rollback; `pkg/iam/spiffe_identity.go` (stdlib-only, no TLS/network) is the reusable decision contract (`audit-only` observes, `enforce` denies, invalid config always denies, closed reason codes) with named Go tests. `scripts/validate_security_hardening.py` binds the YAML/Go/doc/test/task boundary (35 checks total, 11 new negative controls in `test_validate_security_hardening.py`). Boundary: design + decision contract only; SPIRE/Linkerd selection, ServiceAccount provisioning, sidecars, certificate issuance, mTLS enforcement and revocation propagation are not implemented or measured; HARD-004 stays blocked, `productionAuthorized=false`, 4.4 remains unchecked.
- [ ] 4.4 (HARD-004) Implement mTLS for control-plane internal calls with audit-only rollout.
    - 2026-12-15 slice: added `pkg/iam/mtls_transport.go` (stdlib-only crypto/tls, no external mesh dependency): `LoadMTLSTransport` loads cert/key/CA PEM, `ServerTLSConfig` sets `tls.RequireAndVerifyClientCert` with TLS 1.3 minimum and a post-chain SPIFFE URI SAN decision, `ClientTLSConfig` verifies the server chain explicitly via `x509.VerifyOptions` plus SPIFFE URI SAN instead of DNS/IP trust, and both sides reuse the 4.3 `EvaluateSPIFFEPeer` contract. Audit-only emits `observed` events through an injected hook without accepting an untrusted chain; enforce emits `deny` and fails the handshake. Added `PEER_CERT_UNTRUSTED` to the reason closed set.
    - Verified: `pkg/iam/mtls_transport_test.go` runs real local CA/TLS handshakes covering allowed exact peer, unlisted peer deny/observe, missing client cert, missing SPIFFE SAN, untrusted server chain and invalid material; `go vet` + targeted Go tests pass. At the transport-slice time `validate_security_hardening.py` was 37 checks / 31 negative tests.
    - 2026-12-15 wiring slice: `pkg/iam/mtls_env.go` adds `ServerTLSConfigFromEnv` (reads `HNB_MTLS_*`; unset = disabled and the existing plaintext listener is unchanged; any partial/invalid set fails closed; `NoPlaintextFallback: true` pinned) and `MTLSLogAudit`. Wired only into `pkg/providerruntime/httpserver.go` (shared provider HTTP entry) and `cmd/platform-api/main.go`; when enabled both set `TLSConfig` and call `ListenAndServeTLS`. `pkg/iam/mtls_env_test.go` adds 6 tests (unset, missing-var, blank/wildcard peer, missing files, real handshake + audit event, log format). At that slice the gate was 41 checks / 37 negative tests; `mtls-spiffe-design.yaml` pins `rolloutSlice.enabledInCluster=false`.
    - 2026-12-15 client slice: `ClientTLSConfigFromEnv` reuses the shared `HNB_MTLS_*` variables (without requiring `ALLOWED_PEERS`) and requires `HNB_MTLS_CLIENT_PEERS` as the exact expected-server SPIFFE list; unset = disabled, partial/invalid = fail closed. Wired into `cmd/operation-worker/internal/driver/http.go` (`NewHTTPRunner` nil-client path) and `cmd/apiserver/internal/handler/platform_client.go` (`ConfigureInternalMTLS` + `newInternalHTTPClient`, loaded in `cmd/apiserver/main.go`, `log.Fatalf` on error). 4 more client tests in `pkg/iam/mtls_env_test.go`, including a real server-env/client-env handshake and deny on a mismatched expected server. Gate is 41 checks / 41 negative tests. Boundary: process-wide client opt-in (apiserver's internal client factory applies mTLS to every outbound call it makes, including non-HNB endpoints not listed in `HNB_MTLS_CLIENT_PEERS`); no chart values/secret mounts, no platform-api outbound wiring, no durable audit sink, no certificate issuance, no cluster enablement.
    - 2026-12-15 chart slice: three charts expose the same opt-in through values `mtls.enabled` (default `false`) and a byte-identical `templates/_mtls.tpl`: `platform-api` (server role, `allowedPeers`), `apiserver` and `operation-worker` (client role, `clientPeers`). Disabled renders no `HNB_MTLS_*` env and no Secret mount; enabled validates mode, exact trust domain, non-empty `existingSecret` and exact non-duplicate SPIFFE peers or fails the render, and mounts an owner-group `0440` read-only Secret at `/var/run/hnb-mtls` projecting only cert/key/CA keys. `deploy/charts/hnb/test_mtls_values.py` renders the whole chart to prove default-off, server/client env+mount output and 8 invalid-config rejections; CI runs it with the chart tests. Gate is 42 checks / 46 negative tests; `rolloutSlice.chartWiring.defaultEnabled=false`.
    - 2026-12-15 audit sink slice: `pkg/iam/mtls_audit.go` adds an opt-in append-only JSONL audit spool (`hnb.mtls-audit/v1`, one fsynced record per decision, mode 0600, relative path/directory/symlink rejected, concurrent line-atomic writes) selected by `HNB_MTLS_AUDIT_FILE` through `OpenMTLSAuditFromEnv`. The audit callback now returns an error: enforce mode refuses to start without an audit sink and requires `HNB_MTLS_AUDIT_FILE`; any audit write failure fails the handshake closed (audit-only observed decisions included). All four wired entry points select the audit callback before building TLS config. `pkg/iam/mtls_audit_test.go` (9 tests, symlink case skips on Windows) plus `TestMTLSEnforceRequiresAuditSink` and `TestMTLSTransportFailsClosedWhenAuditSinkFails` prove the behaviour. Gate is 44 checks / 58 negative tests. Boundary: local JSONL spool only — not a `security_audit_events` row (a handshake has no tenant/subject), no rotation/central shipping, no chart volume or cluster enablement.
    - 2026-12-15 chart audit volume slice: values now carry `mtls.audit` (`enabled: false`, `mountPath: /var/run/hnb-mtls-audit`, `fileName: audit.jsonl`, `existingClaim: ""`) in all three charts, and the shared `_mtls.tpl` renders `HNB_MTLS_AUDIT_FILE` plus a writable `mtls-audit` mount only when enabled. Enforce mode refuses to render unless `mtls.audit.enabled` is true, and requires a DNS-1123 `existingClaim` (PVC) for durable storage; audit-only accepts an existing claim or falls back to an ephemeral emptyDir. The template rejects relative/overlapping mount paths, path-traversal file names and invalid claim names, and rejects `mtls.audit.enabled` while mtls itself is disabled. `deploy/charts/hnb/test_mtls_values.py` grows from 7 to 11 tests (audit default-off offsets, enforce guard, emptyDir/PVC rendering, 7 invalid audit-spool rejections). Gate is 44 checks / 62 negative tests. Boundary: renders an opt-in volume surface only -- no cluster enables it, no PVC is created by the chart and no cluster mounts an audit volume.
    - 2026-12-15 audit rotation slice: `pkg/iam/mtls_audit.go` now bounds the spool by size and retention. `MTLSAuditRotation` (defaults `MTLSAuditDefaultMaxBytes=64 MiB`, `MTLSAuditDefaultRetention=8`, validated positive) is applied by `OpenMTLSAuditFileSinkWithRotation`; when the next record would exceed the limit the sink fsyncs/closes the current file, renames it to a unique sortable name (`<base>.<UTC timestamp>.<nanoseconds>Z[.counter]`), fsyncs the directory, opens a fresh mode-0600 successor with `O_EXCL`, fsyncs the directory again and prunes matching rotated files beyond the retention count (unrelated files untouched, matching symlinks/non-regular files rejected). Any rotation or prune error permanently marks the sink failed closed and is returned to the TLS handshake. `HNB_MTLS_AUDIT_MAX_BYTES` and `HNB_MTLS_AUDIT_RETENTION` override the defaults through `OpenMTLSAuditFromEnv`; non-positive/non-integer values, and overrides without `HNB_MTLS_AUDIT_FILE`, are rejected at startup. Three charts expose optional `mtls.audit.maxBytes`/`retention` overrides (empty by default, positive-integer validation, rejected without `mtls.audit.enabled`) rendered as those env vars. `pkg/iam/mtls_audit_test.go` grows to 13 tests (record preservation across rotations, retention prune + unrelated-file preservation, fail-closed rotation failure, env validation); `deploy/charts/hnb/test_mtls_values.py` grows to 13 tests. Gate is 44 checks / 68 negative tests. Boundary: local rotation only -- still no central shipping to a log pipeline or `security_audit_events`, no cluster volume enabled or rotation exercised on a real PV.
    - NOT executed: no ServiceAccount/certificate provisioning, no Workload API/SPIRE/Linkerd wiring, no platform-api outbound wiring (platform-api currently has no outbound HTTP call site), no central audit shipping/DB persistence or cluster verification of rotation, no chart is enabled in any cluster and no live audit-only rollout has run. The checkbox stays open until those are implemented and exercised.
- [ ] 4.5 (HARD-004) Add Kyverno/OPA admission policies for image source, tenant namespace, PDB and quota.
    - 2026-12-15 policy bundle: `deploy/policies/kyverno/{image-source,tenant-namespace,require-pdb,tenant-quota}.yaml` (four ClusterPolicies, all `validationFailureAction: Audit`, `background: true`) + machine contract `docs/security/admission-policies.yaml` (`status: authored-not-applied`) + doc `docs/security/admission-policies.md`. Images must use the allowlisted registry with an `@sha256:` digest; tenant namespaces `t-<tenant>-w-<workspace>` need `hnb.cloud/tenant-id` and `hnb.cloud/workspace-id` labels and tenant-labelled Pods are confined to them; replicated (>=2) critical Deployments in hnb-system need a same-named PDB via apiCall; ResourceQuota needs core hard limits and tenant namespaces need `hnb.cloud/quota-profile`. `scripts/validate_admission_policies.py` (8 checks) + negative tests lock the Audit default, domain guards and non-application boundary.
    - 2026-12-15 OPA Gatekeeper equivalent slice: `deploy/policies/opa/{image-source,tenant-namespace,require-pdb,tenant-quota}.yaml` add ConstraintTemplates (`templates.gatekeeper.sh/v1`, target `admission.k8s.gatekeeper.sh`) plus Constraints (`constraints.gatekeeper.sh/v1beta1`) for the same four domains, every Constraint pinned to `enforcementAction: dryrun` (Audit equivalent). `deploy/policies/opa/sync-config.yaml` declares the `policy/v1 PodDisruptionBudget` inventory sync required by the PDB lookup; with no synced inventory the lookup is undefined and the policy reports a violation fail-closed. `docs/security/admission-policies.yaml` records `opaGatekeeperEquivalents: authored-not-applied` and the OPA bundle map; doc/README/register updated. `scripts/validate_admission_policies.py` grows from 8 to 10 checks (`POLICY_OPA_EQUIVALENTS_BOUND`, `POLICY_OPA_DOMAIN_GUARDS`) and its negative controls from 19 to 28. Boundary: authoring + static gate only -- no Gatekeeper controller, no apply, no Rego evaluation against live admission.
    - 2026-12-15 label injection slice: new stdlib-only module `pkg/tenantlabels` is the single source for the policy label keys (`hnb.cloud/tenant-id`, `hnb.cloud/workspace-id`, `hnb.cloud/quota-profile`), the `^t-[a-z0-9-]+-w-[a-z0-9-]+$` namespace pattern and fail-closed merge helpers (conflicting existing labels rejected, values validated against the Kubernetes label grammar). Wired into two real code paths: `cmd/kubernetes-provider/internal/provider/provider.go` injects `hnb.cloud/tenant-id` into Deployment and Pod template labels only for namespaces matching the tenant pattern (immutable selector and platform namespaces untouched, invalid tenant id rejected); `pkg/network/tenant_namespace_labels.go` labels the namespace with `hnb.cloud/tenant-id`/`workspace-id` (alongside the legacy `hnb.io/*` labels) for all three isolation providers (Kube-OVN, Cilium, Calico), failing closed on conflict or a missing namespace. `docs/security/admission-policies.yaml` records `labelInjection` (`partial-code-not-cluster-verified`, `quotaProfileAssigned: false`); `scripts/validate_admission_policies.py` grows from 10 to 11 checks and its negative controls from 28 to 34. Boundary: `hnb.cloud/quota-profile` is still not assigned by any code path (no platform quota-profile model exists), nothing is verified in a cluster, and no policy is applied; the checkbox stays open.
    - 2026-12-16 quota-profile slice: `pkg/tenantlabels/quotaprofile.go` adds the closed quota-profile catalog (`small`, `standard`, `large`) with the five ResourceQuota hard keys (`pods`, `requests.cpu`, `requests.memory`, `limits.cpu`, `limits.memory`) and fixed values per profile; values are returned as copies so the catalog cannot be mutated, `WithQuotaProfile` merges `hnb.cloud/quota-profile` via fail-closed `merge` (conflicts rejected), and `WithTenantNamespaceLabels` merges tenant/workspace/quota-profile in one pass. There is no implicit default profile: empty, whitespace, wrong-case or unknown names all return `ErrUnknownQuotaProfile`. `pkg/network` namespace labelling now requires an explicit `quotaProfile` argument: `ensureTenantNamespaceLabels` resolves the profile before any `Get`/`Update` (so an empty/unknown profile fails closed without touching the namespace), merges through `WithTenantNamespaceLabels` and writes the label; `TenantIsolationManager.ApplyTenantIsolation` and the Kube-OVN/Cilium/Calico implementations take `quotaProfile string`. `docs/security/admission-policies.yaml` records `quotaProfileLabel: assigned-from-closed-catalog`, `quotaProfileProfiles`, `quotaProfileModel`, `quotaProfileAssigned: true`, `quotaProfileClusterVerified: false`; `scripts/validate_admission_policies.py` grows from 11 to 12 checks (`POLICY_QUOTA_PROFILE_MODEL_BOUND`) and its negative controls from 34 to 41. Boundary at that point: this was a code model for label assignment and quota numbers only -- no ResourceQuota object was rendered, applied or verified in any cluster.
    - 2026-12-16 quota object slice: `tenantlabels.RenderTenantQuota` renders the deterministic desired ResourceQuota `hnb-tenant-quota` (`TenantQuotaName`) for a tenant namespace from the closed profile (five hard limits + tenant/workspace/quota-profile labels, all copies; invalid identity or unknown/empty profile rejected); `pkg/network/tenant_namespace_labels.go` adds `ensureTenantQuota`, called by Kube-OVN/Cilium/Calico right after the namespace labels: an absent quota is created via the dynamic client, an existing quota is accepted only when its namespace, labels and hard limits exactly match the rendered profile (`tenantQuotaMatches`: no extra keys/labels, no mutated values), otherwise it fails closed with `ErrConflictingLabel` and nothing is overwritten (the function contains no Update call). 2 new tenantlabels tests (`TestRenderTenantQuotaMatchesClosedProfile`, `TestRenderTenantQuotaRequiresValidIdentityAndProfile`) and 6 new network tests (create, idempotent re-apply, conflicting existing profile, mutated hard limit, extra hard key, rejected profile creates nothing). `docs/security/admission-policies.yaml` records `quotaObjectName`, `quotaObjectRenderer`, `quotaObjectRendered: true`, `quotaObjectClusterApplied: false`, `quotaObjectClusterVerified: false`; gate stays 12 checks and negative controls grow to 48. Boundary: rendering and ensure are exercised only against a fake dynamic client -- the ResourceQuota is not applied to or verified in any real cluster, the namespace quota API (`core.Quota`) is not mapped to profiles, and the `quota` domain still cannot be promoted to Enforce.
    - 2026-12-16 preflight-before-write slice: `pkg/network/tenant_namespace_labels.go` replaces the write-then-check pair with `ensureTenantNamespaceIsolation`: both read-only preflights run first (`prepareTenantNamespaceLabels`: resolve closed profile, read namespace, merge tenant/workspace/quota-profile labels; `prepareTenantQuota`: render desired quota, compare with any existing ResourceQuota), and only then are the two writes issued -- namespace Update followed by quota Create when absent. A rejected profile, a conflicting namespace label or a conflicting existing quota therefore performs no write at all (the previous ordering could update the namespace label and then fail on the existing quota, leaving label and quota disagreeing); no code path calls Update on resourcequotas. The two writes are not atomic at the API-server level: if Update succeeds and Create fails, a retry re-runs the full preflight and converges. Tests replaced/extended to 9 network tenant/quota tests including `TestEnsureTenantNamespaceIsolationRejectsConflictingQuotaWithoutLabelWrite` and `TestEnsureTenantNamespaceIsolationNoResourceQuotaUpdate`; gate `POLICY_QUOTA_PROFILE_MODEL_BOUND` now pins the preflight call order (label prep < quota prep < namespace Update < quota Create), and negative controls grow to 50.
    - 2026-12-16 quota unit model slice: `pkg/tenantlabels/quotaprofile.go` adds `QuotaProfileLimits` + `ResolveQuotaProfileLimits` (closed profile parsed into the explicit `TENANT-011` storage units: CPU millicores at 1000m = 1 core, memory MiB; an empty/unknown profile fails closed with `ErrUnknownQuotaProfile`, a catalog value that cannot be parsed fails closed with `ErrQuotaExceedsProfile` rather than being treated as unlimited) and `CheckCoreQuotaWithinProfile(quotaProfile, cpuMillis, memoryMiB)` which compares caller-supplied quota values in those units against the profile's `requests.cpu`/`requests.memory` limits (`0` keeps the `TENANT-011` "unlimited" meaning and is not treated as exceeding the profile, negative values are rejected, no implicit unit conversion is performed, over-limit returns `ErrQuotaExceedsProfile` naming the field). 2 new tests (`TestResolveQuotaProfileLimitsExplicitUnits`, `TestCheckCoreQuotaWithinProfileFailsClosed`). `docs/security/admission-policies.yaml` records `quotaUnitModel`, `quotaUnitModelUnits: [cpu-millicores, memory-mib]`, `quotaUnitCheck: tenantlabels.CheckCoreQuotaWithinProfile`, `quotaUnitCheckAvailable: true`, `quotaUnitCheckWired: false`, `quotaUnitClusterVerified: false`; gate stays 12 checks, the unit model/checks/tests and the unwired boundary are pinned by `POLICY_QUOTA_PROFILE_MODEL_BOUND` + `POLICY_LABEL_INJECTION_BOUND`, and negative controls grow from 50 to 62. Boundary at that point: the unit check was library code only and was NOT wired into the apiserver namespace quota path; `core.Quota` persisted units disagreed with the `TENANT-011` storage units and no schema-versioned migration existed yet, so silently reinterpreting existing values was refused. The profile check stays unwired regardless of the later schema-version migration (see the next slice).
    - 2026-12-16 schema-versioned quota persistence slice: migration `122_quota_schema_version.sql` adds `quota_schema_version SMALLINT NOT NULL DEFAULT 1` plus a closed `IN (1, 2)` CHECK to `tenants`, `workspaces`, `namespaces` and `tenant_cluster_allocations` without rewriting old rows; rollback refuses when any v2 row exists (`quota_schema_version_rollback_test.sql`, `test-migrations.sh` `[1e/6]`). `pkg/core/quota_declaration.go` adds `QuotaDeclaration` with required `schema_version`+`units`, `ResolveQuotaDeclaration` (missing/unknown version, missing/mismatched units, negative values and vgpu>100 rejected as field issues; no defaulting; zero stays unlimited) and explicit v1→v2 conversion. The apiserver repository reads `quota_schema_version` on every quota path, interprets v1 by its declared legacy units, fails closed on unknown versions/malformed JSON and writes canonical v2; quota write endpoints require the declaration and return 422 field errors, namespace updates no longer clear an omitted quota, and the application-plan validator/planner compare declared resource units in the same canonical space. Web quota forms send/consume v2 declarations and display canonical units (millicores/MiB) without hidden conversions. Gate grows to 13 checks (`POLICY_QUOTA_SCHEMA_VERSION_BOUND`); docs `api-quota-system.md` rewritten around the declared-unit contract. Boundary: the `tenantlabels` profile check stays unwired (`quotaUnitCheckWired: false`) and no policy, ResourceQuota or quota API path is verified in a cluster; migration drill is Docker `postgres:16` only.
    - 2026-12-16 PostgreSQL quota read/write rehearsal: `cmd/apiserver/internal/application/tenant/quota_postgres_integration_test.go` (`TestPostgresQuotaSchemaVersionReadWrite`, skipped unless `HNB_TEST_POSTGRES_DSN` is set) seeds v1 legacy-unit and v2 TENANT-011-unit rows in `tenants`, `workspaces`, `namespaces` and `tenant_cluster_allocations` of a migrated `postgres:16` database and asserts every repository read interprets the row by its declared version (v1 CPU cores→millicores, memory/storage Gi→MiB; v2 values preserved). It checks mixed-version allocation summation at the exact limit and one millicore over, then verifies tenant/workspace/allocation/namespace writes stamp `quota_schema_version=2` in the database, that negative quotas and uninterpretable quota shapes fail closed without changing the row, and that a restored row reads back canonically. CI integration job now applies migrations and runs this test against its PostgreSQL service; `POLICY_QUOTA_SCHEMA_VERSION_BOUND` pins the CI step and negative controls grow to 71. Boundary: this is Docker/CI PostgreSQL persistence evidence only -- no Kubernetes API server, admission controller, ResourceQuota or live cluster is involved.
    - 2026-12-16 CLI boundary check: `hnbctl application plan --composition-file FILE` reads user-authored composition JSON and forwards it unchanged to `POST /api/v1/application-plans:preview`; hnbctl has no tenant/workspace/namespace/allocation quota write command and no code path that constructs `core.Quota` or composition `resources`. There is therefore no client-side quota declaration slice to wire: the apiserver preview validator remains authoritative and returns 422 field errors for undeclared `resources`. No CLI file is changed by this check.
    - 2026-12-16 apiserver profile-check wiring slice: `cmd/apiserver/internal/handler/quota_declaration.go` adds `resolveNamespaceQuotaProfile` as the only apiserver bridge to `tenantlabels.CheckCoreQuotaWithinProfile`. All three namespace write handlers (`CreateTenantNamespace`, `CreateNamespace`, `UpdateNamespace`) accept an optional closed-set `quota_profile`; a supplied `quota` requires either that field or an existing `hnb.cloud/quota-profile` label, validates the named profile and compares the already-canonical v2 `cpu`/`memory` values against its requests limits before any repository write, and persists the profile into `namespaces.labels`. Unknown/blank profiles, conflicts with a stored profile and over-limit values return 422 field errors (`quota_profile`/`cpu`/`memory`); metadata-only updates reuse the stored profile without rewriting it, and no quota/profile declaration remains an unlimited zero write with no implicit default. The web namespace form selects and displays the closed profiles and refuses to send a quota without one; because the backend rejects a declared profile that conflicts with the stored label (the rendered `hnb-tenant-quota` has no update path), the edit form locks the selector to the loaded profile and shows an immutability hint instead of offering a change that would always 422. sqlmock handler tests prove the profile JSON reaches the `namespaces.labels` insert, an over-limit profile is rejected before any repository call, and an update reuses the stored profile in canonical v2 units. Gate `POLICY_QUOTA_PROFILE_MODEL_BOUND` now requires this handler wiring, the web declaration fields and named tests, keeps `tenantlabels` out of the network helper and tenant repository, and records `quotaUnitCheckWired: true`, `quotaUnitCheckDeclaredOnly: true`; `quotaUnitClusterVerified: false` and the Audit-only boundary remain unchanged.
    - NOT executed: no Kyverno/OPA controller is deployed, no policy is applied to any cluster, no admission request was exercised and no Rego/admission evaluation was executed. Tenant/workspace labels and the `hnb.cloud/quota-profile` label are assigned only on the paths described above and remain unverified in a cluster; the `hnb-tenant-quota` ResourceQuota is rendered and ensured only against a fake client, never applied or verified in a cluster; the quota unit check is wired only into the three apiserver namespace write handlers and is gated by an explicit closed-set profile declaration; it is not an admission controller, has no cluster evidence, and the storage and network-isolation layers still do not contain the check (schema-versioned quota persistence is a separate mechanism). The checkbox stays open until a cluster Audit/dryrun observation window and promotion/rollback evidence exist.
- [ ] 4.6 (HARD-004) Add cosign signature verification and Trivy/SBOM gate.
    - 2026-12-15 offline verifier slice: `pkg/supplychain` (Go 1.24.0, stdlib-only) adds `CanonicalSignaturePayload` + `VerifySignature` for a cosign simple-signing payload (`cosign container image signature`) with `ecdsa-p256-sha256` over the exact `docker-reference` + `docker-manifest-digest`, `VerifySBOM` for SPDX/CycloneDX JSON with manifest sha256/file-name/package-count binding, `EvaluateTrivy` for Trivy schema v2 with a closed severity set and non-weakenable CRITICAL/HIGH block, and `EvaluateGate` requiring complete, non-extra, non-duplicate evidence for every locked image. `docs/security/supply-chain-gate.yaml` (`status: offline-verifier-not-integrated`) + `.md`; `scripts/validate_supply_chain_gate.py` (10 checks) + negative tests lock the offline boundary.
    - 2026-12-15 CLI preflight slice: `pkg/supplychain/bundle.go` adds strict JSON `hnb.supply-chain-evidence/v1` decoding (unknown fields/trailing content/empty images rejected, 64 MiB cap); `cmd/hnbctl/internal/toolkit/supply_chain.go` maps every locked `PinnedImage.Ref+Digest` and loads the evidence from a regular non-symlink file with size bounds; `hnbctl release verify|register --supply-chain-evidence <file>` now run `EvaluateGate` offline. Default stays `supply-chain=not-evaluated` (closure behavior unchanged); when supplied, any input/signature/SBOM/Trivy failure is fail-closed and register refuses before contacting the platform. 5 new CLI tests (8 fail-closed subtests) + 2 toolkit tests; contract status `offline-verifier-opt-in-cli-preflight`, doc and gate extended (11 checks / 31 negative-control tests).
    - 2026-12-16 install/upgrade execute preflight slice: shared opt-in helper `cmd/hnbctl/internal/cli/supply_chain_preflight.go` (`evaluateSupplyChainPreflight`) is now called by `hnbctl install --execute` (existing-cluster and bootstrap paths, via `run.go`/`quick_install.go`) and `hnbctl upgrade --execute` (`profile_lifecycle.go`) before any history run creation, chart render, applier, migration, platform request or cluster/node action. Default without the flag stays `not-evaluated`; supplied evidence that fails input/signature/SBOM/Trivy checks is fail-closed; `--supply-chain-evidence` without `--execute` is rejected as invalid input. 9 new CLI tests (`execute_supply_chain_test.go`: default, valid, tampered signature, Critical CVE bootstrap refusal, missing execute) + contract/doc/gate extended (13 checks / 38 negative-control tests). Boundary: still an optional CLI execution preflight, not a deployment/admission enforced gate.
    - NOT executed: no `cosign verify`, no `trivy image`/Syft run, no OCI Registry or Rekor/transparency-log lookup, no keyless OIDC verification, no production signing identity, no SBOM/CVE evidence for a formal release lock, and no deployment/admission enforcement wiring (the CLI flag stays optional and is not evaluated when omitted). The checkbox stays open until live signature/scan evidence and non-optional enforcement exist.
- [x] 4.7 (HARD-004) Add secret/provider token rotation drill and revocation window test.
  - Verified 2026-12-13: rotation/revocation drill + report already exist
    (`docs/acceptance/reports/20261017-agent-session-rotation-revocation.md`) with a
    half-life rotation + fail-closed stop (`agent_session_source.go`), ForceReenroll,
    exact tenant+cluster revoke (`TunnelServer.Revoke` / `CloseRevoked`), a DELETE
    agent-session endpoint, and a signing-key overlap window. New
    `scripts/validate_security_hardening.py` locks all of those + the named tests
    (17 negative controls); rotation at half-life and revoke-scope tests bound.
  - Boundary: local unit/race/integration drill only; explicitly NOT a real cloud
    host, cross-TTL/HA, or 5s/60s propagation test. No production revocation drill.
- [x] 4.8 (HARD-004) Add security audit evidence and threat-model review checklist.
  - Verified 2026-12-13: new `docs/security/security-audit-evidence.yaml`
    (`hnb.security-audit-evidence/v1`) is a REVIEW CHECKLIST, not an audit: binds
    `security_audit_events` real columns + immutable trigger + deny reason/trace,
    and mirrors threat-model.yaml's exact 7 enforced / 5 partial / 3 gap (15 total).
    Gate rejects a false approver, externalAudit=true, a promoted gap, or a
    distribution drift; derived distribution matches the source today.
  - Boundary: no external reviewer, no penetration test, approver=null. threat
    T-005(RLS)/T-011(audit admin)/T-013(plaintext HTTP/cookie Secure)/T-014(cosign/
    Trivy) remain partial/gap; NOT production authorization. 4.1-4.6 (OIDC/LDAP/SSO,
    mTLS/SPIFFE, Kyverno/OPA, cosign/Trivy) stay OPEN: their core implementations do
    not exist in-tree or require external systems (IdP, service mesh, admission
    controller, signing toolchain) and cannot be honestly closed in code alone.

## 5. Provider Runtime Consolidation

- [x] 5.1 (HARD-005) Extract shared provider runtime SDK contract and error/envelope package. (SDK contract pre-existed; now pinned by validate_provider_sdk.py: closed envelope fields, fail-closed retryable, exact audience, fail-closed role supervision.)
- [x] 5.2 (HARD-005) Add SDK scaffold command and generated provider test harness. (cmd/provider-scaffold, stdlib-only; renders gofmt-checked skeleton + generated conformance harness; real conformance run remains open.)
- [x] 5.3 (HARD-005) Migrate one read-only provider and one write provider to the SDK. (Migration landed in earlier SDK-refactor commits; now pinned by validate_provider_sdk.py: read/write providers bootstrap auth/tracing through the SDK + multi-role provider uses SDK supervision. No live conformance run claimed.)
- [x] 5.4 (HARD-005) Add multi-role binary mode for network/gateway/storage roles with role isolation tests. (New RunRolesIsolated: a failed/disabled role no longer cancels peers, each outcome carries a distinct provider identity with immediate audit callback; hnb-core-provider wired with buildRoleSpecs + negative controls. Real multi-role conformance run remains open.)
- [x] 5.5 (HARD-005) Add provider conformance compatibility tests for SDK-built providers.
  - Added `pkg/providerruntime/conformance.go` — a shared, in-process v2 contract
    suite every SDK-built provider is measured against: success/failure envelope
    checks, execution anchors echoed unchanged, retryable derived from HTTP
    status (5xx true / 4xx false, never hard-coded), three health routes and a
    manifest-actions check. `ConformanceReport.Passed()` is fail-closed: an empty
    or nil suite never passes. The gate binds an in-process boundary — the
    checker never dials a live provider.
  - `cmd/provider-scaffold` generated `provider_test.go` now calls
    `RunCompatibilitySuite` directly, so a generated provider runs the same suite
    as a hand-migrated one; `TestGeneratedHarnessRunsSharedCompatibilitySuite`
    binds the wiring. End-to-end verified: scaffold CLI rendered a provider and
    `go test ./...` passed in a temporary workspace; a real negative control
    (corrupting the generated `writeOK` schemaVersion) turned BOTH harness tests
    red, then green on restore.
  - Go negative controls in `conformance_test.go`: empty suite, anchor drift,
    wrong schemaVersion, success carrying retryable, 4xx-as-retryable, 5xx
    without retryable, missing errorCode, missing health route, empty/non-array
    manifest. `scripts/validate_provider_sdk.py` grew from 31 to 37 checks with
    6 new negative-control unit tests (40 total with 5.6).
  - Boundary: this is an in-process contract compatibility check, NOT a live
    conformance registration, provider registration renewal, or HARD-005
    acceptance. No real provider was registered or drilled.
- [x] 5.6 (HARD-005) Document migration and rollback from independent provider processes.
  - Added `docs/deployment/provider-sdk-migration.md` (status: procedure, not
    evidence): what the SDK owns after migration, the v1→v2 wire mapping
    (snake_case/`X-Fencing-Token`/`/version` → camelCase envelope + health
    routes), a 9-step migration procedure (freeze wire contract → dual-run →
    cutover → separate live conformance), and an explicit SDK→independent-process
    rollback procedure. States plainly that the in-process suite is necessary
    but not sufficient and is not a conformance registration. Indexed from
    `docs/README.md`.
  - `scripts/validate_provider_sdk.py` now has 40 checks; three more
    negative-control unit tests break the index, a wire-mapping needle and the
    in-process boundary and confirm the gate fails.
  - Boundary: a procedure document, not execution. No provider was actually
    migrated or rolled back; the dual-run and live-conformance steps remain open.

## 6. Declarative Control, GitOps, and Policy

- [x] 6.1 (HARD-006) Define CRD schema for RuntimeTarget, HnbOperation, HnbRelease, HnbBackupPolicy, HnbMaintenancePolicy.
  - 2026-12-11 schema slice: `deploy/charts/hnb/templates/crd-*.yaml` defines all five CRDs as
    `platform.hnb.io/v1alpha1`, Namespaced, with a `status` subresource and
    `helm.sh/resource-policy: keep`. Enums are copied verbatim from the PostgreSQL `CHECK` constraints.
  - Placement is `templates/`, not `crds/`: `cmd/hnbctl/internal/toolkit/render.go` runs `helm template`
    without `--include-crds`, so a `crds/` directory would be packaged and never installed.
    `crdvalidate` fails if a `crds/` directory reappears.
  - Only fact-backed fields are projected. Deliberately absent: `operations.trace_id`/`phase`/`failure_class`/
    `policy_decision` (columns did not exist at 6.1; HARD-007 7.2 and HARD-006 6.6 -- 6.6 landed them, see below), backup repository/encryption/`retain_until`
    (HARD-003 3.1/3.2), and release image tags. Rationale and mapping table:
    `docs/deployment/declarative-projection.md`.
  - Verified: `cd deploy/charts/hnb/crdvalidate && GOWORK=off go run . ../templates` -> 5/5 pass using the same
    apiextensions validation the API server runs (structural schema + CEL compilation). Two negative controls
    rejected as expected: misspelled `oldSlef` in a validation rule, and a property without `type`.
  - Verified (WSL, helm v4.2.4 + PyYAML 6.0.1): `python3 -m unittest test_crds.ProjectionCRDTests` -> 3/3 pass,
    including that disabling `crdProjection` removes the schema without dropping workloads.
  - `helm lint deploy/charts/hnb` fails on `postgresql/templates/statefulset.yaml` (default values), and the same
    failure reproduces on a pristine `git archive HEAD` copy, so it is pre-existing and unrelated to the CRDs.
    Consequence: the CI helm gate cannot be assumed to cover CRD schema validity; `crdvalidate` is the only gate.
  - NOT executed: `kubectl apply --dry-run=server` (no cluster), so acceptance by a real apiserver, and the CEL
    rules actually firing at admission, remain unverified. No controller exists yet to write projections.
  - Not started in that slice: 6.2 and 6.3 (delivered in the 2026-12-12 slice below), and 6.4-6.7
    (6.4/6.5 delivered in the later gitops slice of the same day; 6.6/6.7 still open).
    `crdProjection.enabled` gates only the schema; the controller has its own
    `projection-controller.enabled` switch, because it needs the CRDs to exist.
- [x] 6.2 (HARD-006) Implement projection controller from PostgreSQL facts to CRDs.
  - 2026-12-12 controller slice: `cmd/projection-controller` (new module, `go 1.24.0`, deps `lib/pq` +
    `client-go v0.34.5`) + subchart `deploy/charts/hnb/charts/projection-controller`
    (parent default `enabled: false`). Added to `go.work` and to the `.dockerignore` allowlist.
  - One-way by type, not by comment: `projection.Reader` has only read methods and `facts.Store` contains no
    INSERT/UPDATE/DELETE, so the controller cannot write a fact; `projection.Writer` has no method that could
    queue an Operation. A projection therefore cannot become an execution path.
  - Every pass re-reads all five fact tables and re-renders every object, so a deleted projection is rebuilt with
    no stored state, and `is_active=false` stays projected (`status.observed.isActive=false`) instead of being
    pruned: retirement is a state, not a deletion.
  - Writes use server-side apply (`fieldManager=hnb-projection-controller`, `Force=true`) with status on the
    `/status` subresource, so a spec write cannot clobber an observation. Idempotency is content-based:
    `provenance.digest` is the sha256 of the spec *without* provenance, and a pass whose spec and status core are
    unchanged writes nothing; `status.projection.version` advances only on a real spec change.
  - Drift has three triggers and is only reported: (a) the object's spec no longer hashes to its own recorded
    `provenance.digest` (catches an edit that leaves the digest field intact), (b) the recorded digest matches
    neither this controller's last write nor the expected value (another field manager wrote it), (c) the object
    predates the controller (`status.projection` empty). Each case is corrected back to the fact and flagged;
    `status.drift` is removed once the object agrees again, so a fixed projection does not keep claiming drift.
  - Pruning checks `spec.provenance.controller` rather than trusting the label: labels only narrow the list call,
    and any writer can set a label.
  - RBAC is a namespaced Role limited to the five kinds plus their `/status` (get/list/watch/create/patch/delete,
    get/patch/update). No Pod, Secret or workload verbs. The parent chart's wildcard ClusterRole is not bound to
    this ServiceAccount.
  - Verified: `cd cmd/projection-controller && GOWORK=off go test ./...` -> 18 cases pass, including the CRD
    conformance test that validates the rendered objects against the structural schema in
    `deploy/charts/hnb/templates/crd-*.yaml` (with negative controls: out-of-enum `targetType`, missing
    `tenantId`, malformed `provenance.digest`). Verified (WSL): `python3 -m unittest
    test_candidate_components.WholeChartDigestTests` -> 22/22, so the new subchart satisfies the whole-chart
    digest-pinning, non-root and DB-secret-precedence assertions. `test_profiles` needed one fix that is a convention, not
    a template bug: that suite renders every subchart enabled and lets each overlay disable optional components by
    deny-list, so `projection-controller: {enabled: false}` was added to `overlays/startup.yaml`, `overlays/minimal.yaml`
    and `overlays/management-fleet.yaml`. After that: 37/41 pass, 0 failures, and the 4 remaining ERRORs are an identical
    set on a pristine `git archive HEAD` copy (they invoke `go run ./cmd/hnbctl`, and WSL has no Go toolchain).
  - Column safety checked statically: every column referenced by the nine queries exists in the migration DDL
    (per-table `CREATE TABLE` + `ALTER TABLE ... ADD COLUMN`).
  - NOT executed: any of the nine queries against a real PostgreSQL (this box has no superuser and `ppts_app`
    cannot create in schema `public`, so migrations cannot be installed into a scratch database), any admission
    by a real apiserver (SSA field ownership, status subresource behaviour and CEL enforcement at admission are
    all unverified), `go test -race` (no cgo locally; CI runs it), and `docker build` (no docker CLI here).
  - Known limits, recorded rather than solved: single writer relies on `replicaCount: 1` + `strategy: Recreate`
    (no leader election); full re-read with no pagination or watermark; no per-fact retry or rate limiting;
    `status.artifactVerification.verifiedAt` is deliberately not projected because it would change every pass.
  - Not started in that slice: 6.4-6.7 (6.4/6.5 delivered in the 2026-12-12 gitops slice below).
    `crdProjection.enabled` still gates only the schema; the controller has its own
    `projection-controller.enabled` switch, because it needs the CRDs present to do anything.
- [x] 6.3 (HARD-006) Add reconcile/rebuild test for deleted or stale projections.
  - `TestDeletedProjectionIsRebuilt` deletes the object and asserts the next pass recreates it with the same
    digest as the fact, touching no other kind.
  - `TestTamperedSpecIsRestoredAndReported` edits `spec.displayName` while leaving `provenance.digest` intact,
    asserts drift is reported, the spec is restored, and `status.drift` disappears on the following pass.
  - `TestProjectionVersionAdvancesOnlyWhenSpecChanges` covers the stale case: an idle pass must not bump the
    version, a real fact change must move it to 2.
  - Scope: in-memory writer, not a cluster. "Rebuild produces no Operation" holds by type (the Reader has no write
    methods); a cluster-level e2e assertion is still missing and belongs with 6.7/12.x.
- [x] 6.4 (HARD-006) Define GitOps handoff contract for release/OCI/approval output.
  - Contract: `docs/deployment/gitops-handoff.md`; renderer: `cmd/projection-controller/internal/gitops`
    (pure functions, no cluster, no clock, no database). One handoff unit is one `applications` row, not
    one release: a release says what was published, the application says who deploys it where, and
    `namespace`/`tenant_id`/`operation_id`/`runtime_intent_id` all live on `applications` (023/025).
  - `applications.tenant_id` is the deploying tenant, not the publisher's, so the queries do not join
    `publishers` — the opposite of `Releases()` in the projection reader, deliberately.
  - Every reference is a digest. `argocd` renders one `Application` whose `spec.source.repoURL` is
    `oci://<host>/<repository>@<digest>` with `targetRevision` set to that digest; `flux` renders
    `OCIRepository` (pinned `spec.ref.digest`) + `HelmRelease` (`chartRef` to it). No field accepts a tag:
    a tag can be repointed after approval, which is exactly the bypass this contract exists to prevent.
  - Refusal rules (HTTP 422, reasons listed): no destination namespace; release not `published`; release
    digest not sha256; **no approving Operation (`operation_id` + `approved_by`)**; no or multiple
    `helm_chart` artifacts; chart not `verified`/`active`; missing registry URL; unsafe OCI repository;
    any artifact digest not sha256. The approval rule is half of 6.7's evidence: a GitOps path cannot
    bypass approval because it cannot render a bundle at all.
  - `ownership` is recorded in the bundle (PROV-012): cluster objects belong to the delivery controller,
    platform facts stay with HnB. `selfHeal` defaults to `false` because self-heal in a `Govern` namespace
    would revert fields the platform is declared to own.
  - Not in v1alpha1, recorded rather than forgotten: `applications.config` is not passed as Helm values
    (free-form JSONB, semantics undefined, would put unvalidated input on the delivery path); non-Helm
    delivery; no new `purpose` enum value (the chart is selected by `artifacts.artifact_type = 'helm_chart'`,
    an existing CHECK value); no `HnbHandoff` CRD (a bundle is an artifact, not a fact).
  - The bundle is served, not pushed: `/api/v1/handoff/{applicationId}` renders from current facts.
    Pushing to OCI or git is the delivery pipeline's job and is not wired here.
- [x] 6.5 (HARD-006) Add Argo CD/Flux compatibility test and drift-report API.
  - Compatibility test validates the **actually rendered** objects against the upstream structural
    schemas, vendored under `internal/gitops/testdata/upstream/` with source URL, tag, sha256 and the
    extraction command in `PROVENANCE.md`: `argoproj.io/v1alpha1` from argo-cd `v3.6.6`,
    `helm.toolkit.fluxcd.io/v2` from helm-controller `v1.7.3`, `source.toolkit.fluxcd.io/v1` from
    source-controller `v1.10.3`. Those are the only served versions at those tags.
  - Negative controls keep the test honest: an `Application` without `spec.destination` and an
    `OCIRepository` with an integer `interval` are both rejected. A real finding from the run: the
    `HelmRelease` structural schema does **not** require `chartRef` — the controller enforces that at
    runtime — so schema-level compatibility is an upper bound, not proof that a bundle will apply.
  - Version floor recorded: source-controller `v1.4.1` serves only `source.toolkit.fluxcd.io/v1beta2`,
    so a Flux target older than `v1.5` cannot consume this bundle.
  - Drift API: `GET /api/v1/drift` on the existing server, next to `/healthz`, `/readyz` and
    `/api/v1/handoff/{applicationId}`. GET-only; POST answers 405. The payload is the last pass snapshot:
    projection counts and drift objects, plus delivery drift per unit.
  - Delivery drift states, in priority order: `refused` (fails the contract, so there is nothing to
    compare), `unassessed` (delivery state not read — a distinct field from "zero drift"), `missing`,
    `source-drift` (object's `targetRevision` is not the approved digest, including a repointed tag),
    `bundle-drift` (the object carries a different `hnb.io/bundle-digest` annotation), `out-of-sync`,
    `unknown`, `in-sync`.
  - Deliberately not judged: `status.sync.revision` for OCI digests (representation unverified here),
    health semantics, and Flux drift (enabling `flavor=flux` reports `unassessed` with that reason
    instead of pretending to support it).
  - Cluster read is one `list` of `argoproj.io/v1alpha1 applications` per pass through a single-method
    read interface (`ClusterReader.Applications`); a missing CRD maps to `ErrFlavorAbsent`, never to a
    failure and never to a clean state. RBAC stays namespaced by default; the optional read-only
    ClusterRole for the Argo namespace is off unless `gitops.rbac.clusterRole=true`.
  - Verified: `go test ./internal/gitops/` (render determinism, digest binding to approval and delivery,
    every refusal rule, drift states, Argo reader mapping, absent-resource mapping) and
    `go test ./internal/httpapi/` (200/404/422/400/405, `X-Hnb-Bundle-Digest` header, `readyz`).
    NOT executed: any real Argo CD instance, any real apiserver admission, any of the 11 SQL queries
    against a real PostgreSQL (columns checked statically against the migration DDL instead).
- [x] 6.6 (HARD-006) Add policy decision references to audit and Operation state.
  - Migration `118_operation_policy_decisions` (+ rollback) adds four nullable columns to
    `operations`: `policy_key`, `policy_version` (BIGINT > 0), `policy_decision`
    (`allow`/`deny`/`not_applicable`, copied verbatim from the `security_audit_events.decision`
    CHECK) and `stale_policy_outcome` (copied from `stalepolicy.Outcome` in
    `cmd/platform-api/internal/stale/policy.go`). `operations_policy_ref_all_or_none` refuses a
    half-populated reference; historical rows stay NULL because the migration creates an obligation
    for new writes instead of inventing policy history for operations that predate it.
  - No `policy_digest` column: `authorization_policy_versions` is UNIQUE on
    (tenant_id, policy_key, version), so the pair is already the immutable identity, and the
    built-in default policy (`default:1`) has no row at all -- the column would be provably always
    NULL, which is not evidence.
  - `SubmitIntent` resolves the IAM snapshot label (`<policy_key>:<version>`, split at the last
    colon so keys may contain colons) inside the existing transaction. A blank label writes NULLs
    so internal callers without a policy snapshot keep working; a malformed label returns
    `ErrPolicyVersionMalformed` instead of degrading to "no policy", because an unauditable
    Operation that looks submitted is the failure mode this task exists to remove.
  - `policy_decision` is always `allow` on a created row: a `deny` is audited and returned before
    Operation creation, so `policy_decision IS DISTINCT FROM 'allow'` is a defect signal rather
    than a normal state. `stale_policy_outcome` is now written whenever the stale-target gate ran
    (previously only when `riskConfirmation` was present), since it is the field that explains
    `pending_approval` vs `queued`.
  - Audit side: the `intent_received` event now also writes `policy_version_id` (the UUID when the
    version has a row, NULL otherwise; the label stays in `detail.policy_version`), so audit and
    Operation reference the same identity instead of a free-text label. `AppendSecurityAudit` no
    longer hardcodes `resource_kind = 'runtimeTarget'` for every event -- callers declare the kind,
    empty writes NULL. Side finding fixed here: secret registration was being audited as a runtime
    target.
  - The `deny` side now has a producer: `authorize` and `hasAuthorizationCandidate` write a
    `permission_denied` event (`decision='deny'`, reason code from the decision, resource kind and
    id from the route) before answering 403. Before this, `decision='deny'` was unreachable in
    `security_audit_events`, so "no Operation was created under a deny" had nothing to compare
    against. An audit write failure is logged and does not change the response. Note recorded from
    the test: the logged label is the snapshot the decision actually used (the delegated resolver's
    `default:2`), not the authenticator's `default:1`.
  - The CRD schema keeps `deny` in `spec.policy.decision` even though a created Operation can
    never carry it: an enum that mirrors the database CHECK verbatim must be able to represent the
    defect, otherwise admission would silently reject the faulty object and the fact row would look
    healthy.
  - Projection: `HnbOperation.spec.policy {key, version, decision, staleOutcome?}`. The whole
    `policy` key is omitted when the fact row has no reference; `policy: {}` would read as
    "recorded, no values". `spec.approvedBy` remains the approval fact and neither substitutes for
    the other. The CRD comment that called `runtime_intents` "`intent_commitments`" is corrected.
  - Registered gaps, not resolved: Operations created outside the intent path (`cmd/apiserver`
    cluster ops, `cmd/gslb-controller` switch/drill, `cmd/operation-worker`) do not go through
    `SubmitIntent` and carry NULL policy columns; the built-in default policy has no materialised
    row so `policy_version_id` is usually NULL; `execution_plans.policy_result` still receives
    `'{}'` and `ExecutionPlan.PolicyDecisionRefs` is still an empty slice.
  - Verified: `go vet ./...` and `go test ./internal/store/ ./internal/api/ ./internal/engine/` in
    `cmd/platform-api`; table-driven `TestSplitPolicyVersion`,
    `TestPolicyRefColumnsAreNullWhenAbsent`, `TestErrPolicyVersionMalformedIsDistinguishable`;
    `go test ./...` in `cmd/projection-controller` with the new `TestRenderOperationPolicyRef`
    (policy omitted when absent, `staleOutcome` omitted when empty) and the schema conformance
    test now rendering an operation that carries `spec.policy`; negative controls reject an
    out-of-enum `decision`, an out-of-enum `staleOutcome` and `version: 0`;
    `go test ./internal/api/ -run TestIntentsRequireExecutePermission` now also asserts the 403
    leaves exactly one `deny` audit row with its policy snapshot; `crdvalidate` 5/5;
    `cd pkg/db && go test ./ -run TestRealMigrationDirectoryHasUniqueVersions` -- that test pins the
    migration count (116 files / last 117 -> 117 files / last 118) and runs `transactionalBody` over
    every file, including the `DO $$ ... $$` block in 118.
  - NOT executed: migration 118 and the new INSERT/UPDATE statements against a real PostgreSQL
    (no superuser, `ppts_app` has no CREATE on `public`), and any apiserver admission (no cluster),
    so the CEL rule on `spec.policy.version` has only been compiled, never enforced in a live API
    server.
- [x] 6.7 (HARD-006) Verify CRD/GitOps paths cannot bypass RuntimeIntent/Operation approval.
  - The evidence is layered by what each layer can actually observe, not by test size. Layer 1 asks
    whether anything in the repository consumes the projections; layer 2 asks which API calls one
    reconcile pass makes; layer 3 asks a real apiserver and the real database. Layer 1 and 2 run on a
    laptop with no cluster, which is why this task is deliverable without one.
  - Layer 1 (`internal/e2e/guard_test.go`): the group `platform.hnb.io` may appear as a **string
    literal** only inside `cmd/projection-controller`; every other subchart template and every parent
    template except `crd-*.yaml` must not name it. The scan parses files with `go/parser` and walks
    `ast.BasicLit`, so a package comment that mentions the group (the offline CRD validator has one)
    is documentation rather than a reference -- a raw text grep would have failed on it.
  - Same layer, RBAC: the writer's Role carried `watch`, `create` and `update` while the code only
    calls `Get`, `List`, `Patch` and `Delete`. All three are removed. `watch` matters most: subscribing
    to projection state is the first half of making the CRD an input channel. `create` is a redundant
    direct POST path (server-side apply creates through `patch`). The test skips comment lines so the
    file stays free to explain why the verbs are absent.
  - Layer 2 (`internal/e2e/bypass_test.go`): a full pass against a fake dynamic client is judged by
    `client.Actions()` -- every action must be in `platform.hnb.io`, the verb must be one of
    get/list/patch/delete, and no plain `create` may appear. A Pod, Job or HelmRelease request would
    fail the test, which is what "the projection reached the execution plane" looks like. Two
    behavioural cases ride along: a same-labelled object owned by another controller is **not** pruned
    (pruning is gated on `spec.provenance.controller`, not on the label), and an object whose spec was
    edited while `provenance.digest` was left in place is reported as drift and rewritten from the fact.
  - The fake is not an apiserver, and the test installs its own apply handler for two measured
    reasons: the fake tracker requires the object to exist before patching, while an apiserver creates
    it on first apply; and the fake's apply runs strategic merge against an unstructured object, which
    fails on the `metadata` key (`unable to find api field in struct Unstructured for the json field
    "metadata"`). The replacement merges top-level keys (payload wins for keys it names, others are
    left alone) and merges `metadata` key by key -- replacing it wholesale would erase the labels a
    spec apply wrote and make the next `ListManaged` miss the object, which is exactly the bug the
    first version of this test hit.
  - Layer 3 (`internal/e2e/cluster_test.go`) is a skeleton that skips, not fails, without inputs: it
    needs `KUBECONFIG` and `HNB_E2E_DSN`, both named explicitly, and prints the reason when either is
    missing. With a cluster it applies an HnbOperation carrying the full approval anchors
    (`operationId`, `approvedBy`) -- the most convincing forgery available -- and then asserts at 1.5s
    and 3.0s that `operations`, `runtime_intents` and `security_audit_events` row counts did not move.
    Row counts beat "nothing restarted" as an indicator because every execution path in the platform
    writes an audit row before it acts.
  - Verified: `go vet ./...` and `go test ./...` in `cmd/projection-controller` (the three guard cases,
    the five call-log cases, and the skipped cluster layer); three negative controls, each run by
    temporarily adding the thing the guard forbids -- a `platform.hnb.io` rule in
    `alert-manager/templates`, a matching string literal in `pkg/db`, and `"watch"` in the Role -- all
    three failed on the intended assertion line and went green again after the probe file was removed;
    `test_candidate_components` 32/32 and `test_crds` 25/25 after the RBAC narrowing;
    `test_profiles` 41 tests with 0 failures and the same 4 `go`-not-found errors as the HEAD baseline.
  - NOT executed: layer 3. There is no kube context on this machine, so
    `TestAppliedProjectionDoesNotQueueWork` reported SKIP, and a skip is recorded as a skip rather
    than folded into the pass count. Real server-side apply field ownership, admission on the projection
    CRDs and the status subresource remain unverified against an apiserver. The GitOps half of the
    requirement still rests on the render preconditions from 6.4 (a unit without `operation_id` or
    `approved_by` cannot produce a bundle); no real Argo CD or Flux controller was involved.
  - Registered gap: the guard deliberately blocks a *legitimate* second consumer. If a future component
    genuinely needs to read projections, that change must update this guard and argue why it is not an
    execution channel. The friction is the point.

## 7. Observability and SLO

- [x] 7.1 (HARD-007) Add OpenTelemetry SDK/Collector wiring for BFF, platform-api, worker and providers.
  - 2026-12-12 slice: `pkg/observability` gained config-driven `Init` (`ConfigFromEnv`, OTLP gRPC
    optional, no-op default with zero network), W3C `traceparent` + canonical `X-Trace-Id`
    extraction/injection, `StartServerSpan` / `NewClientSpan` / `InjectHeaders` / `TraceID`.
    Extracted IDs live in an authoritative context key because the no-op provider does not
    forward remote span context. The propagator self-installs on first use so library/test
    callers that never run `main()` still extract headers.
  - Wired `cmd/apiserver` (BFF), `cmd/platform-api`, `cmd/operation-worker`, and providers
    through `pkg/providerruntime`: `RunHTTPServer`, `RunRoles`, `InitTracing` and
    `TracedHandler` cover all provider entry paths, including providers that own their HTTP
    server (edge, kubernetes, runtime-target-lifecycle).
  - Chart: `global.observability` (default disabled) + `hnb.otelEnv` helper; 14 components
    gain OTLP env vars only when enabled with an endpoint. Doc:
    `docs/deployment/observability-tracing.md`, including the 7.2/7.3 boundary.
  - Verified: `go test ./...` for observability (14 cases), providerruntime, platform-api,
    worker and providers; new tests assert no-op default, kill switch, malformed trace IDs,
    no-Init extraction, span/audit/response ID agreement, and provider header propagation.
    Helm render: default 0 OTel env vars, enabled endpoint 10/10 minimal-profile components;
    full chart suite 99 tests, 95 pass, 4 errors from missing `go` in WSL (capacity CLI).
    All ten `providerruntime` consumers build with `GOWORK=off` after adding local replaces.
  - NOT executed: real Collector/Tempo, cluster install, docker build. Windows-only test
    failures in apiserver/app-market/lifecycle-provider and a missing `pg_dump` dependency
    were reproduced on pristine HEAD and are unrelated to this slice.
- [x] 7.2 (HARD-007) Propagate trace ID through NATS, outbox, audit and provider execution.
  - 2026-12-12 slice: `pkg/observability` gained `ExtractHTTP` (case-insensitive carrier for
    NATS plain maps) and `WithRemoteTraceID` (adopt a payload-only ID as remote parent +
    authoritative ID); derived span IDs are now deterministic and valid, so a recording
    provider can parent correctly.
  - platform-api stamps `payload.traceId` on every outbox event; on approval it recovers the
    submission trace from the `intent_received` audit row instead of using the approval
    request's trace. `IntentSubmitCommand.TraceID` now reads the authoritative span ID.
  - operation-worker relay moves the outbox trace into NATS `traceparent` / `X-Trace-Id`
    (exact keys) and the envelope; the consumer starts a client span, passes the ID through
    `ExecutionContext`, `operation_audit.detail.traceId`, failure payloads and all downstream
    outbox events. The HTTP driver injects both headers into provider calls.
  - Verified: `go test ./...` and `go vet ./...` for observability/platform-api/operation-worker
    (plus provider modules touched by 7.1) pass; `openspec validate --all` 44/44. New pure
    tests cover outbox stamping, NATS header round-trip, payload-only fallback, malformed ID
    rejection and provider header injection.
  - NOT executed: real NATS/JetStream + PostgreSQL end-to-end (no superuser PG, no broker here);
    no real Collector trace was captured. Correlation evidence is fake/in-memory only.
- [x] 7.3 (HARD-007) Deploy Prometheus/Grafana/Loki/Tempo HA values and retention policy.
  - 2026-12-12 slice: added `deploy/monitoring/otel-collector-values.yaml` and `tempo-values.yaml`;
    rewrote `kube-prometheus-stack-values.yaml` and `loki-values.yaml` for HA + retention.
    Target charts are pinned in file headers to versions observed on ArtifactHub 2026-12-12:
    kube-prometheus-stack 95.0.0 (Prometheus 2 replicas, Alertmanager 3 + PDB minAvailable 2,
    Grafana 2), grafana-community/loki 22.0.1 (SimpleScalable read/write/backend/gateway 3 each,
    replication_factor 3, 720h retention), grafana-community/tempo 3.2.2 (3 replicas, 168h
    retention), opentelemetry-collector 0.184.3 (3 replicas, OTLP-only traces to Tempo).
    Credentials stay outside values: Secret-mounted webhook token and env-injected S3 keys.
    Grafana datasources link Tempo→Loki and Tempo→Prometheus.
  - Verified: `python3 -m unittest -v test_observability_values` 6/6 in `deploy/monitoring`,
    7/7 covering HA floors, retention, Secret-only credentials, selector agreement and
    4 negative controls.
    Chart `global.observability` documentation now points at the separate backend releases.
  - NOT executed: upstream chart `helm template`/schema rendering, real install, S3 lifecycle,
    retention deletion, cross-datasource query, real Collector trace or cluster failover.
    `SimpleScalable` is deprecated in Loki 22.x and needs re-evaluation before Loki 4.
- [x] 7.4 (HARD-007) Add SLO definitions for API, Operation, provider latency, alert delivery and restore RTO.
  - 2026-12-12 slice: added `deploy/monitoring/hnb-slos.yaml` (`hnb.slo/v1`, `status: proposed`)
    with five SLOs: API availability 99.9%/30d, Operation terminal success 99%/30d,
    provider step p95 ≤30s (95% within budget), P1 delivery p95 ≤5m, restore RTO ≤30m.
    Every SLO records window, objective, SLI expression, error-budget arithmetic,
    burn-rate windows for 7.5, runbook path and evidence `readiness`.
  - Grounding/honesty: Operation success and P1 delivery are `available` and backed by
    real PG columns (`operations.status`, `notification_jobs`→`delivery_records`).
    API `probe_success` and provider latency histogram are `blocked` with explicit gaps
    (no exporter / no histogram or spanmetrics rule); restore RTO is `drill-only` (33s
    PostgreSQL-only marker drill, not production failover). Missing evidence must stay
    `Unknown`; `status: proposed` cannot be silently promoted to approved — G0.5 is blocked.
  - Verified: `cd deploy/monitoring && python3 -m unittest -v test_slo_definitions` 16/16,
    including 9 negative controls (missing SLO, impossible objective, budget drift,
    unavailable signal marked available, PG column drift, signal absent from query,
    event SLO with burn rate, unapproved status promotion, Unknown rewritten as healthy).
    Static grounding reads committed migrations and Go sources only; no SQL/PromQL is executed.
  - 2026-12-17 producer-contract slice (7.4 boundary, checkbox stays open): `pkg/observability/metric.go`
    defines the `hnb.provider.step.duration` producer contract (unit `s`, explicit 30s bucket pinned
    to the SLO `le="30"` query, `provider_id`/`step_type`/`status` attributes) with a no-op default and
    an injectable `StepDurationRecorder`, mirroring the trace-side global seam. The operation-worker
    HTTP driver records exactly one completed-step observation around `client.Do` (status:
    succeeded / failed / protocol_error / transport_error); offline tests prove the record fires on
    all four paths, carries correct attributes and positive duration, and that the no-op default is
    side-effect free. `test_slo_definitions.py` pins the producer symbols and that provider-latency
    readiness stays `blocked`. **This is a producer/install contract, not a live signal**: no
    MeterProvider, no Collector metrics pipeline (`metrics: null`) and no spanmetrics rule exists,
    so no observations reach Prometheus; readiness stays `blocked`, `onMissing: unknown`, 7.5/7.6/7.7
    stay open and no G0.5 evidence is claimed.
  - NOT executed: real probe/request metrics, a MeterProvider/Collector metrics pipeline or
    spanmetrics rule exporting the provider latency histogram, 30d error-budget/burn-rate
    evaluation, SQL/PromQL execution against real Prometheus/PG, production DR drill, and G0.5
    sign-off. Burn-rate **alerts** and runbook wiring remain 7.5.
- [x] 7.5 (HARD-007) Add burn-rate alerts and runbook links.
    - 2026-12-12 slice: added `deploy/monitoring/hnb-burnrate-alerts.yaml` (proposed) with
      exactly one fast (1h×14.4) and one slow (6h×6) alert per ratio SLO; each carries
      service/window/burnRate/runbook annotations. `restore-rto` is event-type and has no
      burn-rate alert. `burnrate_alerts.py` cross-checks windows, multipliers, services,
      budgets, thresholds, signals and annotation four-elements against `hnb-slos.yaml`,
      renders the four prometheus-backed rules into `hnb-burnrate-prometheusrule.yaml`
      (release selector pinned in KPS values), and leaves the two SQL-backed SLOs out of
      PrometheusRule on purpose. Runbook: `docs/runbooks/slo-burnrate-alerts.md`.
    - Verified: `cd deploy/monitoring && python3 -m unittest -v test_burnrate_alerts` 22/22,
      including 11 negative controls and a byte-exact generator/committed-rule check;
      combined monitoring suite 45/45; `openspec validate --all` 44/44; `git diff --check` clean.
    - NOT executed: real PromQL/SQL evaluation, 30d burn-rate computation, real alert firing,
      Alertmanager delivery, or adding the missing signal producers / SQL SLO evaluator. The
      two prometheus rules stay inactive (blocked signals) and all definitions are proposed;
      7.6 (alert drill) and 7.7 (evidence) remain open.
- [ ] 7.6 (HARD-007) Run 60-second critical alert drill and 72-hour soak.
    - 2026-12-12 slice: added the machine-readable `deploy/monitoring/hnb-drill-profile.yaml`
      (`hnb.drill-profile/v1`, `proposed`). It reuses the existing
      `POST /api/v1/alerts/drill` endpoint (`notification-drill`, critical severity,
      `drill=true`), defines a 60s delivery deadline (stricter than the 300s P1
      delivery SLO), firing/resolution evidence, and a 72h soak of 12 cycles at
      6h intervals with zero missed cycles. Scope explicitly excludes the
      burn-rate evaluator, 30d budget breaches and production failover.
    - Added `deploy/monitoring/drill_evidence.py` + `test_drill_evidence.py`:
      offline validation of trace IDs, log/metric/audit artifacts, delivery
      arithmetic, per-channel receipts, idempotency, distinct recovery events,
      G0.5/environment grading and soak cycle count. `NOT_RUN` can never be
      rendered as a pass; `completed` requires `production` level,
      `productionAuthorized=true`, `functionalTest=false` and an approved SLO.
    - Verified: `python3 -m unittest -v test_drill_evidence` 18/18 in
      `deploy/monitoring` (WSL), including 12 negative controls; profile
      validation resolves all referenced runbooks/template paths.
    - NOT executed: no real 60s alert drill, no 72h soak, no Alertmanager
      delivery, no real trace/log/metric capture and no G0.5 sign-off. Adding
      the profile does **not** close 7.6; the checkbox stays open.
- [ ] 7.7 (HARD-007) Attach trace/log/metric evidence to acceptance report.
    - 2026-12-12 slice: added
      `docs/acceptance/hardening-observability-evidence-template.md` with the
      HARD-007 identity/grading fields, one trace ID per cycle across API →
      outbox → NATS → worker → provider → audit → drill alert, required log and
      metric artifacts (including blocked signals and their `Unknown` policy),
      72h soak attachment rules and the offline validation command.
      `docs/runbooks/alert-drill.md` and `docs/runbooks/slo-burnrate-alerts.md`
      now point at the same profile; the latter states that the drill endpoint
      does not fire a burn-rate alert.
    - Verified: the template and runbook paths are resolved by the profile
      validator; the report renderer keeps `NOT_RUN`/`INVALID` evidence out of
      any pass claim (tested in `test_drill_evidence.py`).
    - NOT executed: no completed evidence bundle or immutable production
      report exists. The template is **not** evidence and does not close 7.7.

## 8. Capacity and Performance

- [x] 8.1 (HARD-008) Build benchmark harness for 1k targets / 10k operations / 100 concurrent submissions.
    - 2026-12-12 slice: added `scripts/capacity_benchmark.py`. `generate` emits a deterministic
      1k-target / 10k-operation dataset with a declared 100-submission concurrency ceiling;
      `run` posts rendered payloads only to an explicitly supplied base URL with an
      environment-held token, tenant scope and a payload template containing
      `{{tenant_id}}` / `{{target_id}}` / `{{operation_id}}`. Anonymous runs, plaintext
      non-loopback HTTP without opt-in and concurrency above 100 are refused.
    - Output records nearest-rank p50/p95/p99, wall-clock throughput, error rate, status
      counts and captured response trace headers; budgets are read from
      `docs/performance-budgets.md` and compared strictly (p95 < limit, throughput > limit).
      Runbook: `docs/runbooks/capacity-benchmark.md`; the budget document now points at it.
    - Verified: `python3 -m unittest -v test_capacity_benchmark` 14/14 in `scripts`
      (WSL), including workload/template negative controls, strict budget boundaries,
      explicit URL/header assertions and report-grading negative controls; CLI `generate`
      smoke produced 1000 targets / 10000 operations / concurrency 100.
    - NOT executed: no real benchmark run, no baseline and no published capacity envelope;
      8.3 remains open.
- [x] 8.2 (HARD-008) Add PG/outbox/NATS/provider latency instrumentation to benchmark output.
    - 2026-12-12 slice: the report attaches optional PostgreSQL (`psql` with a read-only SQL
      file, DSN value never copied into the report), Prometheus query results (operator-named
      `outboxBacklog` / `natsBacklog` / `providerLatencyP95Ms` signals) and a NATS monitoring
      endpoint snapshot. Missing configuration is `not_configured`, query errors are
      `query_error`, empty results are `no_data`; none is rewritten as zero or healthy.
    - Report grading rejects contradictory environment flags: `PRODUCTION_EVIDENCE` needs
      level=production, `productionAuthorized=true`, `functionalTest=false` and `approvedSlo=true`;
      `MEASURED` is not a capacity envelope and `NOT_RUN`/`INVALID` claim nothing.
    - Verified: collector tests cover success, HTTP error, malformed payload, empty result,
      psql failure, DSN non-leakage and missing configuration; 14/14 total above.
    - NOT executed: no real PG/outbox/NATS/provider observation; provider latency remains
      `blocked` in `hnb-slos.yaml` until a histogram/spanmetrics producer is added.
- [ ] 8.3 (HARD-008) Measure baseline and publish supported capacity envelope.
    - 2026-12-12 slice: added `scripts/capacity_envelope.py` and the **NOT PUBLISHED**
      `docs/acceptance/capacity-envelope-template.md`. The validator accepts only a
      `PRODUCTION_EVIDENCE` benchmark report whose canonical digest matches the
      attached evidence, whose scope is exactly 1000 targets / 10000 operations /
      100 concurrent, whose PG/NATS instrumentation is `ok` and whose Prometheus
      signals (`outboxBacklog`, `natsBacklog`, `providerLatencyP95Ms`) are `ok` with
      numeric values. Missing release/approval facts are rejected; budget failures
      produce `not_supported`, never a silent pass; extrapolation is always `none`.
    - Verified: `python3 -m unittest -v test_capacity_envelope` 10/10 (WSL),
      including digest mismatch, lab/NOT_RUN reports, missing instrumentation,
      Unknown latency, budget failure and missing approval; CLI `template` smoke
      rendered `NOT PUBLISHED`; combined capacity scripts 24/24.
    - NOT executed: no real benchmark, no baseline, no production evidence bundle
      and no published envelope. Existing lab/functional capacity reports cannot
      satisfy this gate. Adding the publication gate does **not** close 8.3; the
      checkbox stays open.
- [ ] 8.4 (HARD-008) Optimize outbox batching, PG pooling/indexes and read-model projections based on measurements.
- [ ] 8.5 (HARD-008) Test outbox/NATS backlog recovery and duplicate-suppression bound.
    - 2026-12-12 slice: added
      `cmd/operation-worker/internal/nats/backlog_recovery_integration_test.go`.
      With real PostgreSQL and NATS it stops consumption while an outbox command
      and a separate JetStream command with a different `Nats-Msg-Id`
      accumulate, resumes the consumer, and asserts the step succeeds once with
      one lease, one completion event and version 1; a late duplicate after
      success must produce no extra execution. It skips without
      `HNB_TEST_POSTGRES_DSN`/`HNB_TEST_NATS_URL`, and its 12-second deadline is
      a harness guard rather than a published bound.
    - Added `deploy/monitoring/hnb-backlog-recovery.yaml` (proposed,
      `drainSeconds: null`, zero duplicate side effects, 300–600s stop window
      inside the 600s JetStream duplicate window) and
      `deploy/monitoring/backlog_recovery.py`. The gate checks outbox/NATS
      drain counts, exercised duplicates, zero duplicate side effects, trace
      identity and environment grading; `NOT_RUN`/`INVALID`/`UNPUBLISHED`/
      `BOUND_EXCEEDED` never render as a pass.
    - Verified: `go vet` and `go test ./internal/nats` pass; the new integration
      test skips cleanly without external services;
      `python3 -m unittest test_backlog_recovery` 18/18 in WSL, including 14
      negative controls; CLI smoke produces `NOT_RUN` and a NOT A PASS report.
    - NOT executed: no real 300–600s backlog drill, no approved drain bound and
      no production evidence bundle. The skip and the static gate do **not**
      close 8.5; the checkbox stays open.
- [ ] 8.6 (HARD-008) Evaluate Temporal/Cadence only if thresholds are exceeded; record decision.
    - 2026-12-15 decision record: `docs/operations/temporal-cadence-evaluation.yaml` + `.md`, linked from design Open Question 6. The decision is `decision-recorded-not-triggered` / `do-not-adopt`: no external workflow dependency, prototype, benchmark comparison, migration plan or Operation Engine replacement. Trigger thresholds are bound to the existing submit/list/step/backlog budgets, and only `PRODUCTION_EVIDENCE` can trigger re-evaluation. `scripts/validate_temporal_evaluation.py` (8 checks) + 22 negative-control tests pin the decision and budget parity; CI runs the gate.
    - NOT executed: the supported capacity envelope remains NOT PUBLISHED and no approved backlog recovery drill or production measurement exists. No threshold breach has been observed, so no Temporal/Cadence evaluation was triggered. The checkbox stays open until 8.3/8.5 evidence permits a real evaluation and records its outcome.

## 9. Fleet and Lightweight Profiles

- [ ] 9.1 (HARD-009) Complete ManagementFleet profile install path with external PG/NATS.
    - 2026-12-12 slice: hnbctl now enforces `ManagementFleet` backing kind in
      `DeploymentConfig.validateProfileBackings`: PostgreSQL and NATS must both be
      `external`; bundled or mixed modes are rejected with explicit field-level
      problems. The chart gate adds
      `MANAGEMENT_FLEET_REQUIRES_EXTERNAL_BACKING` so a render cannot silently
      re-enable a bundled data plane.
    - Verified: four new hnbctl tests (external accepted, bundled rejected, mixed
      rejected, evidence still blocked) pass in the cross-compiled Linux toolkit
      binary; `test_profiles.ProfileTests.test_management_fleet_requires_external_backings`
      renders the fleet with no bundled PostgreSQL/NATS and rejects an
      in-cluster-ha override.
    - NOT executed: no real external PostgreSQL/JetStream binding, no installation
      on a management cluster and no fleet failover evidence. `EvidenceGate` still
      reports ManagementFleet as blocked, so the checkbox stays open; 9.2/9.6 own
      the no-target-side-component and acceptance evidence.
- [ ] 9.2 (HARD-009) Verify ManagementFleet runs no target-side agent/CNI components.
    - 2026-12-12 slice: the chart gate now treats the fleet's component set as a
      boundary, not a default. `profile-gate.yaml` fails with
      `MANAGEMENT_FLEET_TARGET_SIDE_COMPONENT` when `cluster-agent` (in-cluster
      agent) or `hnb-core-provider` (network/gateway/storage provider roles) is
      enabled, so a `--set` cannot quietly install target-side workloads into the
      management cluster.
    - Verified: `test_management_fleet_installs_no_target_side_components` renders
      the fleet, asserts `cluster-agent`/`hnb-core-provider` and every DaemonSet
      are absent, keeps `kubernetes-provider` and
      `runtime-target-lifecycle-provider` (business clusters remain imported
      RuntimeTargets), and confirms both overrides fail with the stable error code.
      `TestManagementFleetShapeIsManagementOnly` already keeps agent/CNI
      capabilities out of the hnbctl shape.
    - NOT executed: no scan of a live management cluster or of imported targets,
      no fleet failover, no external PG/NATS binding. The render gate proves the
      manifest set, not the runtime; `EvidenceGate` still blocks ManagementFleet,
      so the checkbox stays open and 9.6 owns acceptance evidence.
- [ ] 9.3 (HARD-009) Add Nano/Edge capability boundary and fail-closed behavior.
    - 2026-12-12 slice: Nano/Edge now exists as a candidate side profile rather
      than an undocumented trim of Minimal. `overlays/nano.yaml` composes eight
      single-replica workloads (apiserver, operation-worker, platform-api,
      tunnel-server, cluster-agent, rbac-syncer, kubernetes-provider,
      runtime-target-lifecycle-provider) on bundled PostgreSQL/JetStream and
      explicitly disables the portal, market, extension, plugin, routing, alert,
      network-registry, CNI, backup and projection components.
    - Fail-closed: `profile-gate.yaml` rejects widening with
      `NANO_UNSUPPORTED_COMPONENT`, `NANO_SINGLE_REPLICA_ONLY`,
      `NANO_REQUIRES_BUNDLED_SINGLE_NODE` and `NANO_SINGLE_NODE_ONLY`. hnbctl
      requires bundled PostgreSQL/NATS for Nano, exposes `LevelNano` below
      Minimal (upgrade is one-way, `SupersetOf` rejects the reverse) and keeps
      `CurrentEvidence` blocked.
    - Verified: `test_nano_profile_hides_and_rejects_unsupported_capabilities`
      renders the overlay, asserts the eight workloads and single replicas, that
      every out-of-scope component is absent, and that each override fails with
      its stable code. Go tests `TestNanoAcceptsBundledBackings`,
      `TestNanoRejectsExternalBackings`, `TestNanoShapeIsASubsetOfMinimal`,
      `TestNanoOverlayMatchesShape` and `TestNanoRemainsEvidenceBlocked` pass in
      the cross-compiled Linux toolkit binary.
    - NOT executed: no edge node install, offline/reconnect drill, Minimal->Nano
      or Nano->Minimal upgrade, resource-budget measurement or BOM. The gate
      proves the manifest boundary, not runtime behaviour; the checkbox stays
      open and 9.6 owns acceptance evidence.
- [ ] 9.4 (HARD-009) Add Fleet UI/read model for targets, policies, drift and health.
    - 2026-12-12 slice: the per-target read model now exists as
      `GET /api/v1/fleet/targets`. It projects `runtime_targets` canonical
      lifecycle/health/connectivity/freshness verbatim (never inferred from node
      counts or the absence of alerts), node Ready counts, degraded
      `provider_bindings` and the latest-revision delivery binding status per
      namespace/release, plus a fixed-order `attention` reason list where
      `Unknown` and unrecognised enum values are reasons of their own.
    - Boundary: `notModeled` is fixed to `["policies", "drift"]`. Per-target
      policy assignment and GitOps drift are not in PostgreSQL (drift lives in
      CRD status), so the endpoint declares them instead of returning empty
      arrays or zeros. Pagination is a hard 200-row bound with `truncated=true`
      rather than silent dropping; query failure returns 500, not an empty fleet.
    - Found and fixed a boot-blocking defect: `NewWithCapabilities` registered
      `GET /api/v1/fleet/summary` twice, and `http.ServeMux` panics on duplicate
      patterns. Three more duplicates existed in the same table
      (`diagnostics/summary`, `alerts/{id}:claim`, `alerts/{id}:silence`). All
      four are removed and two gates now guard the table:
      `TestCoreRouteTableHasNoDuplicatePatterns` (source scan, proven to fail on
      a re-introduced duplicate) and
      `TestEveryCoreRouteHasAuthorizationMetadata` (an unregistered route would
      otherwise fail closed with 403 at runtime).
    - Verified: handler tests cover verbatim health copy, ordered attention,
      unknown/unrecognised reasons, truncation, missing trusted context and query
      error; `go test ./internal/handler ./internal/router ./internal/middleware`
      passes.
    - 2026-12-15 Fleet UI slice: `web/plugins/resource` adds `FleetTargetsPage.vue`
      at route `/resource/fleet` (menu `Fleet 目标`, permission `cluster:list`),
      backed by `api/fleetTargetsApi.ts` reading only `GET /api/v1/fleet/targets`.
      The page renders stored lifecycle/health/connectivity/freshness verbatim
      (including `UNKNOWN`/unrecognised values), ready/total nodes, degraded
      providers, delivery ready/bindings, attention reasons in server order and
      an explicit truncation banner; `notModeled` is shown in a dedicated notice
      listing its items (no policies/drift column, never an empty array/0/healthy
      cell). The API rejects a response missing `notModeled` or required fields,
      so the page falls into its error state instead of claiming all-modeled.
      `FleetTargetsPage.test.ts` + `fleetTargetsApi.test.ts` add 7 vitest tests;
      `pnpm --filter @hnb/plugin-resource typecheck` and the API boundary check
      pass.
    - NOT executed: no `POST /fleet/policies`, no policies/drift read model
      (still declared `notModeled`), no real tenant data, no cursor pagination
      and no live cluster/e2e run of the Fleet page (vitest/jsdom only). The
      checkbox stays open because policies and drift remain unmodeled.
- [ ] 9.5 (HARD-009) Add Karmada/OCM integration compatibility tests.
    - 2026-12-12 slice: the compatibility claim is now machine-checked instead
      of documented. `deploy/compat/fleet-backend-compat.yaml`
      (`hnb.fleet-compat/v1`, `proposed`) declares, per backend, the adapter,
      support state, required `group/version/resource` triples, untested
      versions and enforcement points. Karmada is `supported-with-limits` with
      only `policy.karmada.io/v1alpha1 propagationpolicies` (write) and
      `cluster.karmada.io/v1alpha1 clusters` (read); `policy.karmada.io/v1alpha2`
      is declared untested. OCM is `unsupported` with no adapter, so it cannot be
      described as compatible without the gate failing.
    - Enforcement is a startup preflight, not a doc: `internal/fleetcompat`
      verifies the discovered API surface before the provider consumes a message
      and exits non-zero on `FLEET_BACKEND_UNKNOWN/UNSUPPORTED/DISCOVERY_FAILED/
      DISCOVERY_EMPTY/API_MISSING/VERSION_UNTESTED`. An unsupported backend is
      rejected before discovery is attempted, so it cannot half-work.
    - Parity gate `deploy/compat/test_fleet_compat.py` scans the Go requirement
      tables, the state/reason tables and the actual `Group/Version/Resource`
      literals in `propagator.go`; an API the adapter speaks but the contract
      does not declare fails the gate, as does marking a backend approved or
      listing tested upstream versions without a recorded run.
    - Boundary: fake-discovery tests prove the decision table only. No real
      Karmada control plane has been exercised, so the admission webhook's
      immutable-label behaviour and member `Ready` semantics remain unverified;
      `evidence.realUpstreamRun` stays `none`. There is no OCM adapter at all.
      The checkbox stays open and 9.6 owns acceptance evidence.
- [ ] 9.6 (HARD-009) Record management-fleet and Nano/Edge acceptance evidence or keep blocked.
    - 2026-12-12 slice: acceptance is now a register plus a gate instead of prose.
      `docs/acceptance/management-fleet-nano-evidence.yaml`
      (`hnb.profile-evidence/v1`) declares 7 runtime assertions for
      ManagementFleet (external PostgreSQL/JetStream bound, bundled data plane
      absent, fleet failover, no target-side workloads, live read model, real
      Karmada run) and 5 for Nano (edge install, offline/reconnect, one-way
      upgrade, measured resource budget, no HA claim). All evidence lists are
      empty, which is the honest state.
    - `scripts/fleet_evidence.py` counts a record only when it is
      `level: production`, `functionalTest: false`, `productionAuthorized: true`,
      approved, release-pinned by sha256, target-identified, backed by an
      existing non-template report with an artifact digest, and when each
      assertion names a runtime proof method (`live-drill`, `live-scan`,
      `measured`, `upstream-run`). `render`/`unit` proof, lab or functional
      level, fixtures, template reports, expired records and a single defective
      record all count for nothing. The register may not outrun hnbctl: claiming
      `accepted`/`certified` while `hnbctlEvidenceGateStatus` is `blocked` yields
      `GATE_DRIFT` and stays blocked, so flipping the register alone changes
      nothing.
    - Verified: `python3 -m unittest test_fleet_evidence` 35/35 in `scripts`
      (WSL), of which 20 are negative controls (lab, functional, unauthorized,
      missing approval, unpinned release, missing target, failed/expired/reversed
      timestamps, unknown or string assertions, render proof, profile mismatch,
      missing/blank/template report, empty or non-sha digests, false
      certification claim, register-outruns-CLI and CLI-outruns-register drift,
      invalid schema). CLI run against the committed register prints
      `Status: BLOCKED`, 0/7 and 0/5 coverage and `NOT A PASS`, exit 0;
      `--require-accepted` exits 1. Runbook:
      `docs/runbooks/management-fleet-acceptance.md`.
    - NOT executed: no management-cluster install, no external PG/JetStream
      binding, no fleet failover, no live target-side scan, no real Karmada run,
      no edge-node install, no offline/reconnect drill, no measured Nano
      footprint, no approval. `fleet-upstream-real-run` is blocked by
      `evidence.realUpstreamRun: none` in the compatibility contract. The
      checkbox stays open; a green gate would only prove the register is
      coherent, never that a drill ran.

## 10. Documentation and Operability

- [x] 10.1 (HARD-010) Generate architecture/module/migration/chart counts from repository facts.
    - 2026-12-12 slice: `scripts/repo-facts.mjs` derives every documented count
      from the tree instead of a hand list: `cmd/` modules, `pkg/` + `staging/`
      workspace modules, forward vs rollback migrations (with the highest
      sequence and any forward gap), umbrella/subcharts (a chart is a directory
      that actually holds a `Chart.yaml`), OpenSpec specs, active vs archived
      changes, Dockerfile coverage and the `go` directive of every module. The
      committed snapshot is `docs/repository-facts.json`; it carries no
      timestamp so it is reproducible and diffable.
    - Counts as of this slice: 24 `cmd` modules, 47 workspace modules, 117 forward
      migrations (highest sequence 118, 97 unused, 88 rollback files), 24
      subcharts, 38 domain specs, 6 active and 55 archived changes, 21
      Dockerfiles. Module `go` directives are not uniform (1.24, 1.24.0, 1.26.0)
      and the facts record the set rather than picking one.
    - `--write` refreshes the `<!-- repo-facts:<key> -->value<!-- /repo-facts:<key> -->`
      markers in the documents listed in `DOCUMENTS` and rewrites the snapshot;
      `--json` and `--markdown` emit the same facts for other consumers.
- [x] 10.2 (HARD-010) Fix README drift (Portal, migrations, module count, quick start).
    - 2026-12-12 slice: the README described a seven-service skeleton. Corrected
      against the tree: Portal is no longer "TBD" (it is `web/`, a Vue 3 pnpm
      workspace packaged by the `portal` subchart); `gateway-provider` does not
      exist and is replaced by `hnb-core-provider` (network/gateway/storage
      roles, `:18083`); the service table gained `apiserver`, `tunnel-server`,
      `cluster-agent` and `portal`; counts became generated markers (24 modules,
      117 migrations, 24 subcharts, 38 specs, 6/55 changes); `deploy/helm` became
      `deploy/charts/hnb` (umbrella + subcharts); the project tree now lists only
      paths that exist; Quick Start gained the web console and points at `hnbctl`
      plus the production lifecycle runbook for real installs; Prerequisites and
      the CI section no longer claim "7 modules".
    - Same-commit matrix repair, because `10.3` treats it as the enforcement-
      facing copy: `docs/deployment/supported-capability-matrix.md` now mirrors
      `CurrentEvidence` 2026-11-13 (not 2026-11-08), marks LiteHA `certified`
      with the 20261113 RTO/RPO numbers while keeping the production gate in §10
      `BLOCKED`, restores the Minimal→LiteHA upgrade path as certified, and adds
      the certified Kubernetes 1.36.6 row. No capability was promoted: the
      production LiteHA preflight remains blocked.
- [x] 10.3 (HARD-010) Add docs validation gate for stale architecture/supported matrix.
    - 2026-12-12 slice: `scripts/validate-docs-facts.mjs` runs four independent
      checks and fails closed: (1) marker values equal the derived facts and every
      `REQUIRED_MARKERS` key is present, so deleting a marker is itself an error;
      (2) bare prose numbers (`all N services/modules`, `N sequential migrations`,
      `N domains`, `Active/Archived changes (N items)`) must match the facts even
      when no marker is used — this is what catches a marker swapped back to a
      hard-coded number; (3) every project-tree entry in the README must exist on
      disk (`deploy/helm` did not); (4) the supported-capability matrix must
      mirror `evidence.go`: `CurrentEvidence.Version`, per-profile status for
      every profile hnbctl knows (with `Nano/Edge` → `Nano`), every certified OS
      and every certified Kubernetes version.
    - Verified: `node --test scripts/repo-facts.test.mjs
      scripts/validate-docs-facts.test.mjs` 17/17, of which 10 are negative
      controls across the matrix (stale version, drifted profile status, missing
      certified OS/K8s) and the docs checks (stale marker, deleted marker,
      hand-typed number, missing snapshot, stale snapshot, non-existent tree
      path). Negative control exercised on the real repository too: setting
      `cmd_modules` to 99 exits 1 with `marker "cmd_modules" says 99, repository
      says 24`; restoring exits 0. CI gained a dependency-free `docs-facts` job
      (`node scripts/validate-docs-facts.mjs` + the tests) and `npm run
      docs:check` / `docs:test` exist for local use.
    - Boundary: the gate covers `README.md` and the supported-capability matrix
      only. `openspec/architecture.md`, the capacity model and the deployment
      contracts are still hand-maintained; their counts are not gated.
- [x] 10.4 (HARD-010) Add threat model, failure-mode matrix and capacity model.
    - 2026-12-12 slice: `docs/security/threat-model.yaml`
      (`hnb.threat-model/v1`) records 7 assets, 6 trust boundaries and 14
      threats with STRIDE categories. Each threat carries `codeRefs` into real
      files and a `status` of `enforced` / `partial` / `gap`; `enforced`
      requires at least one named test (`func TestX(` in Go, `def test_x(` in
      Python), so the claim fails when the code or the test disappears. Result:
      5 enforced, 6 partial, 3 gap. The gaps are honest and named: no
      cross-tenant negative test and no RLS (T-005), audit rows are only
      conventionally append-only (T-011), the apiserver serves plain HTTP with
      no install check forcing upstream TLS (T-013), and the portal manifests
      define no CSP (T-014). `review.approver` is `null`: this is not an audit.
    - `docs/operations/failure-mode-matrix.yaml` (`hnb.failure-modes/v1`)
      records 16 failure modes across apiserver, platform-api,
      operation-worker, NATS, PostgreSQL, KMS, tunnel-server, cluster-agent,
      providers, projection-controller, backup-worker, monitoring, portal and
      the gateway. Each row states the detection level (`stored` = a persisted
      field the API already returns, `defined` = a rule/SLO exists in-tree but
      nothing evaluates it, `gap` = nothing observes it), the runbook, and the
      drill evidence. The distribution is the finding: 12 `gap`, 2 `defined`,
      2 `stored`. Only the fleet read model (`freshness_state` /
      `connectivity_state`) is observable today without new instrumentation.
      The two `functional-drill` rows cite `20261114-rto-rpo-drill.md`, whose
      own report says `functionalTest=true`, `productionAuthorized=false`,
      `rtoSeconds 33`, `rpoSeconds 24` — evidence that the procedure works, not
      a production RTO. `hnb-backlog-recovery.yaml` still has
      `drainSeconds: null`, so the 300–600s window is a bound, not an approval.
    - `docs/capacity-model.yaml` + `docs/capacity-model.md` document the model
      implemented in `cmd/hnbctl/internal/toolkit/capacity.go`: per-node reserve
      1000m/2048Mi/20Gi (delivery) or 500m/1024Mi/10Gi (startup), 130%/110%
      multiplier with 30%/10% reported headroom, 20Gi download cache per node,
      backup equal to requested disk, node minimums, supported/unsupported
      kinds, and all nine reason codes. The document states the boundaries that
      matter operationally: DaemonSet/CronJob are rejected rather than counted,
      nodes are operator-declared, and `installAuthorized` additionally requires
      a passed `EvidenceGate` plus verified offline material.
    - `scripts/validate_architecture_docs.py` re-derives every capacity
      constant from the Go source and fails on mismatch in either direction
      (an emitted-but-undocumented reason code and a documented-but-never-emitted
      one are both errors), checks that every `codeRef`, `componentRef`,
      `runbook`, detection ref and evidence ref exists on disk, that the named
      tests still exist, that `enforced` never appears without verification, and
      that both readable companions mention every id. A parser that cannot find
      the model fails loudly instead of skipping the check.
    - Verified: `python3 -m unittest discover -s scripts` 86/86 (27 new, of
      which 25 are negative controls); `deploy/monitoring` 81/81;
      `deploy/compat` 9/9; the validator exits 0 on the real tree with
      `threat model: 14 threats` and `failure modes: 16 modes`. CI gained a
      `python-gates` job because these suites previously ran nowhere: no
      workflow installed Python or PyYAML.
    - Boundary: this is a review draft with no approver. Recording a gap does
      not close it; T-005/T-011/T-013/T-014 remain open, and none of the 16
      failure modes has been drilled outside the functional cluster.
- [x] 10.5 (HARD-010) Add support-bundle redaction/HTTPS/expiry tests.
    - 2026-12-12 slice: three test-first passes over
      `cmd/hnbctl/internal/{toolkit,cli}`. Each started red, and the red run is
      the evidence that the gap was real rather than theoretical.
    - Redaction: `collect_redaction_test.go` adds an adversarial corpus (11
      shapes) instead of the friendly fixtures that already existed. Eight of
      them leaked before the fix: space-separated flags (`--db-password
      hunter2`), bare JWTs with no `Bearer` prefix, quoted values with spaces,
      and userinfo URLs for redis/mysql/https (only postgres and nats were
      covered). `Redact` now also handles quoted JSON keys
      (`"authorization":"Bearer x"`) and cloud key ids.
    - Redaction bypass: `AddJSON` used to redact only a top-level map or a
      one-level list of maps, so `[]any{[]any{"password=..."}}` and a bare
      string shipped in clear. `RedactValue` now walks any decoded JSON shape;
      a second test asserts an archive built from the whole corpus contains no
      fixture value, while digests and reason codes survive.
    - HTTPS: `uploadBundle` and `fetchDiagnosticsFacts` validated the initial
      URL then used a client that follows redirects, so an HTTPS endpoint
      answering `307 http://…` moved the archive — or the console bearer token
      — onto plaintext. `httpsOnlyClient` keeps an injected transport (tests
      need the TLS trust store) but rejects any hop that is not HTTPS. The
      negative control is recorded: with the fix reverted, the upload test fails
      and the facts test reports the token reached the plaintext endpoint.
    - Expiry: retention is now bounded in one place
      (`DefaultBundleRetention` 30d, `MaxBundleRetention` 90d, both used by the
      CLI flags) and `WriteArchive` refuses a window that has already elapsed
      or exceeds 90 days, so an expired archive cannot be produced by either
      write path. Exactly 90 days is accepted; 90 days plus one second is not.
    - Verified: `internal/toolkit` full suite PASS and `internal/cli` full
      suite PASS on a Linux test binary (Windows cannot build these packages:
      `syscall.O_NOFOLLOW`/`Flock` are Unix-only, so `GOOS=linux go test -c`
      then run under WSL); `GOOS=linux go vet ./...` clean. Threat model T-008
      moved `partial` → `enforced` with the new tests as its verification, and
      the docs gate still passes (6 enforced / 5 partial / 3 gap).
    - Boundary: redaction remains pattern-based, so an unrecognised credential
      format still passes. Expiry is enforced when the archive is written, not
      when a recipient later reads it; the `X-HNB-Retain-Until` header is a claim
      the consumer must honour. No archive has been produced from a real install
      and reviewed by a second party.
- [x] 10.6 (HARD-010) Add operator runbooks for HA, backup restore, security rollout and rollback.
    - 2026-12-13 slice: four structured runbooks under `docs/runbooks/`, each
      carrying `hnb.runbook/v1` front matter and the same operator skeleton
      (Preconditions, Abort conditions, Procedure, Verify, Evidence, Current
      limits). All four declare `status: blocked`, because that is the current
      truth, and each names its blockers: `ha-failover.md` (PLC-002 — no three
      AZ, no workers, no Harbor HA; the only drill is a single-zone 3x2C/4GiB
      lab), `backup-restore.md` (no production restore executor; no WAL/PITR, so
      the recovery point is the last dump), `security-rollout.md` (no trusted
      CA; plaintext apiserver with `Secure` derived from a forgeable
      `X-Forwarded-Proto`), `rollback.md` (no production rollback authorization
      route; irreversible migrations are rejected, never reversed).
    - What the runbooks add over `production-lifecycle.md` is the part operators
      need at 03:00: explicit abort conditions, the blast radius of each step,
      and the verification that distinguishes "pods restarted" from "the change
      worked". The HA document records that every component defaults to
      `replicaCount: 1` and `availability.yaml` only renders a PDB at two
      replicas or more, so a single-replica component has no drain protection.
      The rollback document records the `waitRolledOut` finding from the 4.8
      drill: `AvailableReplicas` alone reported a bad image as a success while
      the old pods still served.
    - Two real drift findings were fixed while writing them:
      `docs/restore-runbook.md` claimed an "hourly pg_dump cron job" and an
      RPO under one hour, while `backup-worker` defaults to
      `BACKUP_INTERVAL=24h` with no cron and no archiving; and
      `management-fleet-acceptance.md` documented
      `hnbctl install --set global.backings=bundled`, a flag `install` does not
      define (the real flag is `--backing`).
    - `scripts/validate_runbooks.py` makes the documents checkable: the index
      must list every file and nothing missing, front matter is pinned, the six
      operator sections are required, `blocked` needs named blockers while
      `certified` needs production-level evidence with a sha256 digest and a
      named approver, every cited path must exist, every `hnbctl` command and
      `--flag` must exist in the CLI, and every number on an RTO/RPO line must
      appear in the runbook's own evidence report. Eight pre-existing prose
      runbooks are converted to a frozen `legacy` status allowlist that may only
      shrink; a new runbook cannot join it.
    - Verified: `scripts/test_validate_runbooks.py` 25/25 (24 negative controls,
      each a fixture that must fail); `python3 -m unittest discover -s scripts`
      111/111; `validate_architecture_docs.py` exit 0 with the matrix now
      pointing PostgreSQL/NATS backup and TLS rows at the specific runbooks;
      real-repository negative controls: faking `status: certified` exits 1 with
      "requires production-level evidence" and "requires a named approver", and
      replacing a kubectl step with `hnbctl failover --force` exits 1 with both
      the command and the flag rejected. CI `python-gates` runs the validator.
    - Boundary: a green gate proves the documents are internally consistent and
      cite real material. It does not prove the procedures were executed; no
      production failover, restore, credential rotation or rollback has been
      run, and all four documents stay blocked until that evidence exists.

## 11. Compatibility and Conformance

- [x] 11.1 (HARD-011) Extend provider manifest with signature, expiry, compatibility and rollout fields.
    - 2026-12-13 slice: `core.ProviderManifest` now carries a `signature`
      (`format: ed25519`, `keyId`, `signedDigest`, `signature`, `evidenceRef`),
      an `expires_at` that retires the version independently of
      `conformance_expires_at`, a typed `compatibility` block and a `rollout`
      declaration. `compatibility` replaced an untyped `map[string]any` whose
      `artifactDigest`/`licensed`/`healthy` keys were read by string lookup: a
      missing key and a false value were indistinguishable after a JSONB round
      trip, which is exactly how a storage driver could lose its `licensed`
      gate. `rollout` distinguishes `immediate`, `canary` and `progressive`,
      rejects batching on `immediate` and requires batch + dwell for
      `progressive`; an undeclared strategy is not treated as `immediate`.
    - `core.ManifestIdentity` defines what is signed: provider identity,
      capabilities, actions, permissions, dependencies, compatibility, rollout,
      lifetime and the storage driver package. Qualification metadata
      (conformance level, evidence, conformance expiry, resource requirements)
      is excluded so a report can bind to the same bytes, and the signature is
      excluded because it cannot sign itself. The encoding is canonicalised —
      nil and empty slices/maps produce the same digest, times are truncated to
      UTC seconds — so a manifest that round-trips through JSONB does not
      acquire a different identity.
    - `cmd/platform-api/internal/store.ProviderManifest` became an alias of
      `core.ProviderManifest` instead of a parallel struct. Two copies that had
      to be updated in step made the signature meaningless the first time they
      drifted; `ManifestIdentityDigest` now delegates to core so the platform
      and any signer compute the same bytes.
    - Migration `119_provider_manifest_attestation` adds `signature`, `rollout`
      and `expires_at` with CHECK constraints (signature object, `ed25519` only,
      key/digest/signature all present together, rollout strategy enum) and an
      index on `expires_at`. No backfill: existing rows stay unsigned, which is
      the intended refusal state.
    - Verified: `pkg/core` 100%, including canonicalisation across nil/empty and
      sub-second times, every signature failure mode, expiry, rollout enums and
      version-range matching (`1.32` padded against `1.30.0` ranges).
- [x] 11.2 (HARD-011) Enforce expired/unsigned/incompatible manifest fail-closed in planner.
    - 2026-12-13 slice: the resolver verifies the signature against the same
      trusted keyring as conformance reports (read through a function because
      the trust file is loaded after the engine is built) and hands the planner
      a `ManifestAttestation`. The planner does not trust that handoff: it
      re-checks presence, provider identity, `signatureVerified`, signer id,
      `signedDigest == manifestDigest`, lifetime, rollout and the declared
      Kubernetes ranges, and refuses with distinct codes —
      `PROVIDER_MANIFEST_UNVERIFIED`, `_UNSIGNED`, `_SIGNATURE_MISMATCH`,
      `_EXPIRED`, `_INCOMPATIBLE`, `_ROLLOUT_INVALID`. A resolver that omits the
      attestation cannot open the gate.
    - The attestation is pinned into `ExecutionPlan.manifestAttestation` and
      into the semantic digest, so a plan cannot be replayed under a different
      manifest; the seven lifecycle golden fixtures were regenerated and the
      diff is exactly the new block plus the digest.
    - Judgment calls recorded in code: a removal action (`unmanage`) is not
      blocked by a compatibility claim, because refusing to retreat from an
      unverified manifest is the worse failure; an undeclared rollout is only
      refused for `upgrade`/`node-add`, the actions that change something
      already running.
    - The real defect this closes: `SaveManifest` could rewrite `actions`,
      `capabilities`, `permissions` or the storage driver package after
      conformance was registered, and the resolver only checked
      `conformance_level`, expiry, action membership and the evidence *name* —
      never that the current manifest identity still matched the report's
      digest. The row kept `production_ready` and an evidence reference that
      described a different manifest. `TestSignedManifestCannotBeRewrittenUnderItsConformanceEvidence`
      reproduces it.
    - Verified: `platform-api` full suite PASS; `pkg/core` PASS; downstream
      `apiserver`, `operation-worker`, `provider-conformance`, `app-market`
      build. Negative controls cover nil attestation, foreign provider,
      unsigned, missing signer id, digest mismatch, retired manifest, missing
      rollout on upgrade, `progressive` without dwell, out-of-range Kubernetes
      version, `create` without a target version, unattested resolver, and
      manifest rewrites after signing (action added, capability widened,
      version bumped, lifetime extended).
    - Boundary: nothing forces a publisher to sign. Unsigned manifests are
      refused at plan time, which is the intended state but means every
      existing provider row stops planning until it is re-signed with the
      conformance keyring. No tooling in this repository produces the
      signature; the keyring is a local file rather than a KMS-backed signer.
- [x] 11.3 (HARD-011) Add profile/evidence matrix tests for each promoted dimension.
    - 2026-12-13 slice: `evidence_matrix_test.go` pins one positive and one
      negative control per promoted dimension against the matrix hnbctl actually
      ships — OS+kernel+distribution triple, architecture, Kubernetes version,
      CNI plugin+version, profile × backing cross product, route ↔ OS adaptation,
      offline artifact mode and upgrade path. Each dimension has leaked at least
      once, so a dimension without a failing case is not covered.
    - The real defect this closes: certification was decided by profile *name*
      only. `ProfileCertified` ignores `Backings`, and both `EvidenceGate` and
      `RenderLockedChart` called it, so `LiteHA` passed with `bundled` or
      `external` even though its only report is a 3-control-plane in-cluster HA
      drill. The matrix even advertised `LiteHA | in-cluster-ha / external` as
      certified while `evidence.go` declared `in-cluster-ha`, and the docs gate
      compared profile status but never the backing column. Render now resolves
      the effective backing from `global.backings` (falling back to the profile
      shape) and refuses with `profile X has no certified evidence for backing
      Y`; `EvidenceGate` judges the profile's own default backing because a
      config cannot distinguish `bundled` from `in-cluster-ha` — both enable the
      same subcharts and only the rendered value tells them apart.
    - `CurrentEvidence.CNI[0].Report` was `…ubuntu2404.md (cilium)`. A citation
      with a suffix is not openable, so the new report-resolution test failed on
      it; the path is now bare and the plugin is only in `Plugin`.
    - The docs gate now compares the 数据面 column against `Backings` in both
      directions (a row may neither advertise an uncertified backing nor omit a
      certified one), and `parseEvidenceGo` splits profile entries on `{Name:`
      rather than on indentation so a reformatted entry cannot drop out of the
      comparison silently. Matrix rows corrected: `LiteHA` and `Fused3` no longer
      claim `external`.
    - Verified: `toolkit` and `cli` full suites PASS in WSL; `go vet` (GOOS=linux)
      clean; `node scripts/validate-docs-facts.mjs` consistent; docs-gate tests
      14/14 including two new backing cases; `openspec validate --all` 44/44.
    - Boundary: this is a test/consistency slice — it adds no new evidence. Every
      `blocked` verdict in the matrix stays blocked, `OfflineReady` stays false,
      and the tests assert that so nobody can flip a status without a report. The
      `blocked` profiles (Fused3/ManagementFleet/Nano/StandardHA/Enterprise)
      still have no runtime drill; 11.4 and 11.5 remain open.
- [x] 11.4 (HARD-011) Add RuntimeTarget/Gateway/Edge/CRD compatibility tests.
    - 2026-12-13 slice: the compatibility claim is made in one file and enforced
      in three, so a Go test in any single module cannot check it. The matrix is
      the platform's statement about what a target kind can do; the worker
      decides whether a step can be routed at all; the lifecycle provider decides
      whether the action has an implementation. Each disagreement fails at a
      different time — a protocol drift fails on the first lifecycle step *after*
      planning authorized the Operation, an unroutable provider id leaves the
      Operation pending with no error, and an action the provider implements but
      the matrix marks `UNSUPPORTED` is unreachable code that reads like a
      supported feature.
    - `scripts/validate_provider_compat.py` binds the three parties:
      `providerProtocolVersion` must equal operation-worker `contractVersion` and
      the provider's `ContractVersion`; the matrix provider ids must equal the
      worker's `lifecycleProviderIDs` *and* the provider's
      `ProfileForProviderID` cases; every matrix target kind must be the kind its
      provider serves and must appear in the read-model projection migration;
      every `REQUIRED` action must have a step action, every implemented step
      action must have a matrix cell, and an implemented-but-`UNSUPPORTED` action
      is only allowed through a named exception table (`node-add`, refused since
      6.3 has no acceptance evidence). A source it cannot parse is an error, not
      a skip.
    - Gateway API is its own compatibility surface because the writer and the
      reader are in different binaries: the provider writes
      `gateway.networking.k8s.io/v1` Gateways/HTTPRoutes and the inventory reads
      them back; a version disagreement makes an applied object invisible while
      the plan reports success. The gate collects every GVR literal and every
      `apis/gateway.networking.k8s.io/<version>/<resource>` path in `cmd/`, and
      requires one version per resource across all modules
      (`gateways`/`gatewayclasses`/`httproutes` = `v1`, `referencegrants` =
      `v1beta1`, which is the only version the Gateway API releases in use serve
      it at). A new resource without an expectation fails too.
    - `TestGatewayIntentsShareOneActionAndRespectTargetKind` pins the intent →
      matrix-action mapping: all six Gateway/HTTPRoute intents must resolve to
      `gateway`, must be `REQUIRED` on `KubernetesTarget`, must be refused with
      `TARGET_ACTION_UNSUPPORTED` on `EdgeRuntimeTarget`, and an unknown intent or
      target kind must not inherit a default cell.
    - CRD compatibility was already covered and is left alone: the projection
      conformance test fails if a shipped CRD does not serve `projection.Version`
      with a schema the API server would accept, and `crdvalidate` refuses a
      `crds/` directory because the render path would never apply it.
    - Verified: `python3 scripts/validate_provider_compat.py` passes on the
      repository (protocol 2.0.0, 2 providers, 2 target kinds, 4 Gateway API
      resources); the fixture suite is 19/19 with 17 negative controls covering
      every check plus two loud-failure cases; `unittest discover -s scripts`
      130/130 in WSL (was 111); platform-api `engine` suite and `go vet` clean;
      docs-facts consistent; the gate is wired into the CI `python-gates` job.
    - Boundary: this is a contract-consistency slice, not a runtime drill. It does
      not add an edge install, a Gateway API upgrade test against a real cluster,
      or a CRD version migration. The referencegrant `v1beta1` choice is asserted,
      not observed on a future cluster; when Gateway API promotes it to `v1` the
      gate will fail and force the decision instead of silently 404ing in
      production.
- [x] 11.5 (HARD-011) Add conformance renewal automation and drift alert.
    - 2026-12-13 slice: conformance was checked only at plan time, so an expired
      row stayed `production_ready` in the database, a manifest rewrite kept its
      old report attached, and nobody was told to rerun the trusted runner. None
      of that failed open during planning, but all of it was silent operationally.
      `CheckProviderConformance` was worse: every branch returned nil, so it
      could not be used as a gate at all.
    - `internal/conformance/renewal.go` adds a sweeper that lists every qualified
      provider, calls the store's atomic `ExpireConformance` to downgrade lapsed
      rows, and classifies each as current / renewal_due / expired / drift. Drift
      outranks expiry: a report bound to a different manifest identity is a
      stronger claim than a merely stale one. An unreadable retained report, an
      empty computed digest, or a provider that cannot be read all fail closed
      as drift rather than being dropped.
    - The store gate was rewritten to fail closed: missing, unqualified, expired
      or drifted providers return `ErrConformanceNotQualified`. The drift
      predicate is one exported function (`ConformanceReportMatches`) shared by
      the gate and the analyzer so the two cannot disagree.
    - platform-api now serves `/metrics` as a public route (added to the auth
      table and the token-middleware skip list) exporting
      `hnb_conformance_state{provider_id,state}`,
      `hnb_conformance_expiry_timestamp_seconds`, and
      `hnb_conformance_last_sweep_timestamp_seconds`. A ServiceMonitor for
      platform-api was added; without a scrape target the alerts would be dead
      rules. Three alerts in `hnb-alerts.yaml` bind renewal_due(info) /
      expired(warning) / drift(critical) to the state gauge with runbook links.
    - `scripts/validate_conformance_alerting.py` binds the Go state/reason
      constants to the alert rules, scrape target, sweeper startup and the
      fail-closed gate; 15 negative fixture cases prove each binding can fail.
    - Verified: platform-api `go test ./...` and `go vet` clean; WSL Python gates
      scripts 146/146 (was 130), monitoring 82/82; docs-facts and OpenSpec clean.
    - Boundary: this automates detection, downgrade and alerting only. Rerunning
      the runner and re-signing/re-registering the report remains manual; expiry
      detection depends on the sweeper process being alive (no independent active
      probe). No real alert firing was exercised against a live Prometheus.

## 12. Migration, Rollback, and Final Gate

- [x] 12.1 (HARD-012) Add feature flags for CRD projection, SDK runtime, security enforcement and backup execution.
    - 2026-12-13 slice: the four incrementally-introducible capabilities each had
      a switch in a different place (Helm value, controller env, apiserver CSV,
      platform-api policy, worker env) but no machine-readable contract binding
      the staged path to its rollback. A flag that exists only in prose is worse
      than none: an operator believes they can turn a capability off when they
      cannot. This is the executable form of the design's Migration Plan steps 1-5.
    - `docs/deployment/feature-flags.yaml` declares each capability's ordered
      stages from safe to active, the default, every real executionPoint, and a
      rollback `{from,to,switch,guarantee,test}`. `crdProjection`, `sdkRuntime`
      are enforced; `securityEnforcement`, `backupExecution` are partial and say
      why (plaintext control plane T-013; no backup dry-run stage yet).
    - `scripts/validate_feature_flags.py` binds every codeRef/symbol/value to the
      real source, requires a named rollback switch and test that resolve, and
      refuses an `enforced` capability that lists an unimplemented stage. It
      caught two real traps while being written: YAML 1.1 parses bare `off` as
      boolean False (stage names must be quoted), and the STALE_* env vars live
      in config.go while their parse happens in main.go. 16 fixture cases, 15
      negative, cover each binding.
    - Verified: WSL all five Python gates pass; `unittest discover -s scripts`
      162/162 (was 146), monitoring 82/82; new gate wired into CI `python-gates`.
    - Boundary: this is a static consistency contract, not a live staged rollout.
      No flag was flipped on a running cluster, and the backup dry-run stage is
      declared as a gap rather than implemented. The CRD-projection and
      security-audit verification references (12.2/12.3) resolve to existing
      tests but those tasks are not marked complete by this slice.
- [x] 12.2 (HARD-012) Verify DB-only path works with CRD projection disabled.
    - 2026-12-13 slice: the claim "disabling CRDs leaves the DB-only path intact"
      was only enforced by a chart render test. Nothing stopped someone from
      adding an `INSERT INTO` or `CreateOperation` to the projection controller:
      every rendering test would stay green while the rollback guarantee became
      a lie. Added `scripts/validate_runtime_fallback.py`, a fail-closed static
      gate that scans all non-test projection sources for PG write verbs/SQL
      exec, checks the "derived, never an instruction" contract, asserts no
      execution binary names the `platform.hnb.io` group as a command source,
      and keeps the chart test's schema-only + workload-preserved assertions
      pinned by name.
    - Verified: WSL `test_crds.py` 25/25 (includes
      `test_disabling_projection_removes_only_the_schema`: disabling emits zero
      CRDs but keeps Deployments); gate coherent with 15 invariants; 16 tests
      (15 negative control: SQL write, Exec call, command verb, contract removal,
      test removal/weakening, CRD-as-command; 1 positive). CI `python-gates`
      and `chart-tests` both invoke the checks on every push.
    - Boundary: static proof only. No live cluster was installed with
      `crdProjection.enabled=false`, no real query load was run through the
      DB-only path, and the scanner cannot prove semantic absence across dynamic
      SQL string construction (it fails on write verbs it can see). RTO/RPO and
      HA failover drills remain open.
- [x] 12.3 (HARD-012) Verify security audit-only mode before enforcement.
    - 2026-12-13 slice: `feature-flags.yaml` claimed all four stale outcomes were
      "exercised over HTTP" but only bound the unit test; the HTTP table and the
      audit-before-403 call order were unguarded. The new gate pins: four Outcome
      declarations in `stale/policy.go`, `TestStalePolicyHTTPOutcomes` with the
      deny→409/0-operations case, the `permission_denied` audit-row assertions,
      both ordered `auditPermissionDenied`→403 call sites in `server.go`, and the
      audit record shape.
    - Verified: Windows `go test ./internal/stale/...` ok; `go test ./internal/api/
      -run 'TestStalePolicyHTTPOutcomes|TestStaleTargetChallenge...'` passes all
      four subcases (allow→queued 1 op, require_approval/queued_offline→pending
      1 op, deny→409 0 ops) plus audit-before-commit; gate guard tested by
      reordering the audit call (drops ordered-site count → fails shut).
    - Boundary: unit + static verification only, no live platform-api under real
      IAM/permission resolver, no forged stale signatures against a running
      service. Audit append-only is still by convention (T-011), control-plane
      is plain HTTP (T-013); both remain open.
- [x] 12.4 (HARD-012) Add migration/rollback tests for every new schema/CRD.
    - Covered: the two migrations added by this change (118 operation policy
      decisions, 119 provider manifest attestation) and the five projection CRDs.
    - `scripts/validate_migration_rollback.py` statically pairs every forward
      ADD COLUMN/CONSTRAINT/INDEX with a rollback DROP (bidirectional), requires
      a fail-closed SQL rehearsal script pinned AND invoked by test-migrations.sh,
      and checks all five CRDs serve the controller Version with resource-policy:
      keep plus conformance/disable render coverage. 15 fixture cases (14 negative).
    - `operation_policy_rollback_test.sql` / `manifest_attestation_rollback_test.sql`
      assert forward structure, legal legacy rows, and each CHECK's negative
      control; test-migrations.sh [1b/6] applies both rollbacks and asserts schema
      objects are gone while historical rows survive.
    - Verified: WSL all six Python gates pass; scripts 177/177 (was 162),
      monitoring 82/82, compat 9/9; local PG 16 TEMP-table replay confirmed the
      CHECK semantics of both migrations (5 illegal rows rejected each); docs-facts
      consistent; openspec 44/44; git diff --check clean.
    - Boundary: the SQL rehearsal runs for real in the CI docker job; locally only
      the CHECK semantics were replayed (ppts_app has no CREATE privilege). No
      live cluster rollout was exercised. 12.2/12.3/12.5/12.6 remain unchecked.
- [x] 12.5 (HARD-012) Run full Go/UI/chart tests, `go vet`, `openspec validate --all --strict`.
    - Found and closed a CI coverage gap: openspec validation, chart Python tests
      and the UI suite had never run in any workflow (like the earlier Python-gate
      finding). Added CI jobs `openspec-gate`, `chart-tests`, `ui-tests` with pinned
      versions (openspec 2.3.0, pnpm 9, node 22, Python 3.12, Go 1.26).
    - Verified locally: UI vitest 390/390 (73 files) and `pnpm typecheck` across
      all 14 workspaces pass; chart unittest 98/102 with the remaining 4 blocked
      only by WSL having no `go` (they shell out to `go run ./ capacity` and will
      run in CI); platform-api `go vet` + `go build` clean; all Python gates green.
    - OpenSpec: this change passes `validate production-platform-hardening --type
      change --strict`. The whole-repo `validate --all --strict` reports 27 passed /
      17 failed -- all 17 are pre-existing long-text (>500 char) requirement
      warnings in unrelated specs/changes, not introduced by this change. CI runs
      the active change in strict mode and the whole repo in non-strict mode;
      the 17 legacy strict failures are an honest outstanding debt.
    - Boundary: local Go is 1.27.0 while CI pins 1.26.0; `-race` and docker builds
      were not run locally (no cgo / no docker). The repo's governance guide still
      says "no GitHub Actions" while CI exists -- a pre-existing doc drift, not
      changed here. 12.6 remains unchecked.
- [x] 12.6 (HARD-001) Recompute production readiness and archive only with scoped evidence.
    - 2026-12-13 slice: the change had 12 P0 hardening gates, each with its own
      register/runbook/status field (threat model, feature flags, SLO, capacity
      template, fleet evidence, failure-mode matrix, four runbooks), but nothing
      computed one machine-readable `productionAuthorized` from them and nothing
      refused an archive that outran the evidence. This closes the aggregation
      layer, not the gates themselves.
    - `docs/acceptance/production-readiness-register.yaml`
      (`hnb.production-readiness/v1`) declares all 12 HARD-00x gates, the declared
      verdict (`productionAuthorized: false`, `archive: blocked`), and two
      promotion claims. `scripts/validate_production_readiness.py` recomputes the
      verdict from real sources: each gate's `checks` are re-observed, a gate may
      be `certified` only when `observed == certifiedWhen` (so a claim flip alone
      is `FALSE_CERTIFICATION` and a source edit alone is `SOURCE_DRIFT`), and
      certification needs production-level, `functionalTest: false`, digest-
      matched, scoped evidence. The certified matrix is the intersection of all
      gate scopes; uncovered os/arch/Kubernetes/CNI/backing cells stay blocked.
      Archive is `certified` only when authorization and every promotion claim
      hold — otherwise `FALSE_ARCHIVE_CLAIM`/`ARCHIVE_DRIFT`.
    - Verified: WSL gate on the real tree is coherent with `productionAuthorized=
      false`, `archive=blocked`, 12 gates (6 blocked/6 partial), empty certified
      matrix and both claims blocked; `--require-authorized` exits 1. 18 fixture
      tests pass (16 negative controls: gate-set/status/blocker, source drift and
      removal, claim-only flip, lab/functional evidence, missing report, wrong
      digest, functionalTest flag, missing scope, unscoped promotion, early archive,
      tampered productionAuthorized; plus 2 positive tests proving genuine scoped
      production evidence authorizes and an uncovered backing stays blocked).
    - CI: `python-gates` runs the coherence check (default stays green on an honest
      blocked tree); a release job uses `--require-authorized` to fail closed.
      Docs: `docs/acceptance/production-readiness.md` + index entry in
      `docs/acceptance/README.md`. Script/test in `scripts/`.
    - Boundary: this is a static aggregation of registers already in the tree. It
      does not install, fail over, restore, rotate or certify anything, and it does
      not verify report authorship. No real cluster drill was run and no production
      evidence exists, so **the platform stays production-unauthorized and this
      change is not archived**. Gate bodies 1.1–1.5 and the remaining live-drill
      tasks (12.2/12.3, HA3N, restore, security, capacity, fleet, SLO) stay open;
      recording the gate does not close them.
