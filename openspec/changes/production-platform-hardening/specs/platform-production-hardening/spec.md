## Purpose

定义平台从「控制面 MVP」走向「可生产、可规模化、可生态化」的横切加固门槛：生产就绪门禁（`HARD-001`）及其依赖的 HA 与单点消除、备份恢复执行、安全与供应链基线、Provider 运行时收敛、声明式控制与 GitOps 交接、可观测性与 SLO、容量与性能证据、Fleet 与轻量 profile、文档与运维可交付、兼容与一致性、迁移与回滚安全。

本 capability 只定义「是否可授权生产」的判据与证据要求，不定义各业务平面的功能行为——HA 拓扑、备份对象、Provider 契约、CRD 投影的具体语义仍由对应领域 capability 承载（`runtime-target`、`composition-operation`、`provider-conformance`、`extension-runtime`、`workload-storage-control-plane` 等）。它也不定义发布流水线本身，只要求证据必须可追溯到真实执行，不得以 fixture/lab/synthetic 替代。

核心判据有三条：任一 P0 门禁 blocked、stale 或仅有 fixture 证据时 `productionAuthorized=false`；证据提升只覆盖其明确声明的 OS/arch/Kubernetes/CNI/backing 矩阵，未覆盖组合一律保持 blocked；加固变更默认可加、可回滚，破坏性或不可逆迁移须显式开闸并留回滚路径。

## ADDED Requirements

### Requirement: HARD-001 Production readiness gate
The platform SHALL expose a machine-readable production readiness state and SHALL NOT claim `productionAuthorized=true` when any P0 hardening gate is blocked, stale, or backed only by fixture/lab/synthetic evidence.

#### Scenario: Blocked gate keeps production unauthorized
- **GIVEN** HA3N, backup restore, Harbor HA, or security gate evidence is blocked or expired
- **WHEN** the platform computes release readiness
- **THEN** it MUST report `productionAuthorized=false` with stable blocker reason codes
- **AND** it MUST NOT expose the affected profile as production-ready

#### Scenario: Evidence promotion requires scoped acceptance
- **GIVEN** a blocked profile has new evidence
- **WHEN** the evidence is evaluated
- **THEN** only the explicitly covered OS/arch/Kubernetes/CNI/backing matrix MAY be promoted
- **AND** all uncovered combinations MUST remain blocked

### Requirement: HARD-002 Control-plane HA and single-point elimination
The platform SHALL provide HA-safe defaults for production profiles, including PodDisruptionBudgets, anti-affinity/topology spread, priority classes, and documented failure behavior for PostgreSQL, NATS, Alertmanager, Harbor, and Provider availability.

#### Scenario: Single node loss keeps control plane available
- **GIVEN** a 3 AZ, 3 control-plane HA3N topology
- **WHEN** one control-plane node becomes unavailable
- **THEN** API, Operation submission, and provider execution remain available within the frozen RTO
- **AND** no Operation is silently lost or duplicated

#### Scenario: Alert delivery remains idempotent with HA Alertmanager
- **GIVEN** three Alertmanager replicas
- **WHEN** a notification is delivered more than once
- **THEN** the recipient MUST observe at most one effective notification per event and destination

### Requirement: HARD-003 Backup and restore execution
The platform SHALL execute, verify, retain, expire, and restore etcd, PostgreSQL planes, NATS JetStream, Harbor metadata/object storage, platform secrets, and supported PVC data through versioned Operation/Provider contracts.

#### Scenario: Restore drill validates data and identity
- **GIVEN** a completed backup set for a supported component
- **WHEN** an operator runs a restore drill into a clean target
- **THEN** the restore MUST verify data integrity, tenant identity, secrets, audit continuity, and declared RTO/RPO
- **AND** an unsuccessful verification MUST keep the restore task failed and retain the previous backup set

#### Scenario: Expired backup is not silently deleted before policy allows
- **GIVEN** a backup with `retainUntil` in the past
- **WHEN** retention evaluation runs
- **THEN** the platform MUST report the candidate for expiry and MUST NOT delete the last verified restore point without explicit policy

### Requirement: HARD-004 Security and supply-chain baseline
Production profiles SHALL support external identity, service-to-service authentication, policy admission, image signature verification, vulnerability gating, secret rotation, and auditable authorization decisions.

#### Scenario: Unsigned image is denied at admission
- **GIVEN** an image without an allowed signature
- **WHEN** a production workload is admitted
- **THEN** admission MUST reject it
- **AND** the audit record MUST include the policy decision and trace ID

#### Scenario: Service identity rotation does not require pod restart
- **GIVEN** a rotated provider or service credential
- **WHEN** the next execution occurs
- **THEN** the platform MUST use the rotated credential without restarting the workload
- **AND** the old credential MUST be rejected after its revocation window

### Requirement: HARD-005 Provider runtime consolidation
The platform SHALL provide a shared Provider runtime contract and SDK so providers reuse authentication, execution envelopes, idempotency, fencing, health, metrics, and conformance behavior; small profiles MAY host multiple provider roles in one binary without changing the external contract.

#### Scenario: Multi-role provider preserves isolation
- **GIVEN** a small profile with multiple provider roles in one binary
- **WHEN** one role fails or is disabled
- **THEN** other roles remain available or fail closed independently
- **AND** provider identity, conformance, and audit records remain distinct

#### Scenario: New provider reaches conformance with the SDK
- **GIVEN** a new provider built with the runtime SDK
- **WHEN** its conformance suite runs
- **THEN** it MUST satisfy the same auth, idempotency, fencing, error, and manifest requirements as existing providers

### Requirement: HARD-006 Declarative control and delivery handoff
The platform SHALL project approved runtime targets, operations, releases, backup policies, and maintenance policies into Kubernetes CRDs and SHALL support GitOps/Policy handoff without making CRDs or NATS the source of execution truth.

#### Scenario: CRD projection is rebuilt from database facts
- **GIVEN** CRD projections are deleted or stale
- **WHEN** the projection controller reconciles
- **THEN** projections MUST be rebuilt from PostgreSQL facts
- **AND** the write path MUST still require RuntimeIntent/Operation

#### Scenario: GitOps drift is detected without bypassing approval
- **GIVEN** a GitOps-managed application drifts from the approved release
- **WHEN** reconciliation runs
- **THEN** the platform MUST surface drift and policy status
- **AND** it MUST NOT bypass tenant approval or audit

### Requirement: HARD-007 Observability and SLO closure
Production profiles SHALL emit correlated metrics, logs, and traces across Portal/BFF, platform-api, operation-worker, providers, and runtime targets, and SHALL expose SLOs for API availability, Operation success, provider latency, alert delivery, and restore RTO.

#### Scenario: Operation trace spans the full execution path
- **GIVEN** an Operation is submitted
- **WHEN** it is executed
- **THEN** the trace MUST correlate the API request, outbox publish, worker step, provider call, and result write
- **AND** the same trace ID MUST appear in audit and error evidence

#### Scenario: SLO breach produces an actionable alert
- **GIVEN** an SLO error budget is exhausted
- **WHEN** the SLO evaluator runs
- **THEN** the alert MUST include the affected service, window, burn rate, and runbook reference

### Requirement: HARD-008 Capacity and performance evidence
The platform SHALL publish reproducible capacity benchmarks and SHALL NOT claim target scale without measured evidence for targets, operations, concurrent executions, provider latency, database load, and event backlog recovery.

#### Scenario: Load test produces a capacity envelope
- **GIVEN** a benchmark dataset of targets, operations, and concurrent submissions
- **WHEN** the benchmark runs
- **THEN** results MUST record throughput, p95/p99 latency, error rate, PG load, NATS backlog, and recovery time
- **AND** the supported envelope MUST be derived from the measured result

#### Scenario: Backlog recovery is bounded
- **GIVEN** the outbox or NATS consumer is stopped for a defined period
- **WHEN** processing resumes
- **THEN** the platform MUST drain the backlog within the documented recovery bound without duplicate side effects

### Requirement: HARD-009 Fleet, management, and lightweight profiles
The platform SHALL support a management-fleet profile and a lightweight edge/nano profile without pretending that one workload set fits every deployment.

#### Scenario: Management fleet runs no target-side workloads
- **GIVEN** the ManagementFleet profile
- **WHEN** the platform is installed
- **THEN** it MUST use external PostgreSQL/NATS, MUST NOT run target-side agent/CNI components, and MUST manage imported RuntimeTargets

#### Scenario: Lightweight profile preserves safety
- **GIVEN** a Nano/Edge profile
- **WHEN** the profile is used
- **THEN** it MUST retain authentication, audit, and policy enforcement for its supported scope
- **AND** unsupported capabilities MUST fail closed or be hidden

### Requirement: HARD-010 Operational evidence and documentation
The platform SHALL keep runtime documentation, supported matrices, architecture diagrams, and acceptance evidence generated or verified from the same release facts as the code.

#### Scenario: Documentation drift is detected
- **GIVEN** component, migration, chart, or profile facts change
- **WHEN** documentation validation runs
- **THEN** stale architecture, module count, migration count, or supported matrix MUST fail the documentation gate

#### Scenario: Support bundle is safe and bounded
- **GIVEN** an operator collects a support bundle
- **WHEN** it is transferred or retained
- **THEN** it MUST be redacted, checksummed, HTTPS-transferred, and carry an expiry
- **AND** it MUST NOT expose secrets or private keys

### Requirement: HARD-011 Compatibility and conformance gates
Every Provider, RuntimeTarget, Gateway, Edge, CRD, and profile change SHALL include a compatibility matrix and conformance plan; incompatible or expired claims MUST fail closed.

#### Scenario: Expired provider is rejected
- **GIVEN** a provider manifest is expired or not signed
- **WHEN** a new Operation is planned
- **THEN** the platform MUST reject the plan with a stable conformance error

#### Scenario: Profile promotion is scoped
- **GIVEN** a profile contains a topology/backing combination not covered by evidence
- **WHEN** installation or upgrade is attempted
- **THEN** the platform MUST block the promotion and report the uncovered dimension

### Requirement: HARD-012 Migration and rollback safety
The hardening changes SHALL be additive or reversible by default; destructive, irreversible, or cross-plane migrations MUST be explicitly gated and documented.

#### Scenario: CRD projection can be disabled
- **GIVEN** the CRD projection controller is failing
- **WHEN** the operator disables the projection feature
- **THEN** the DB-backed read/write path MUST continue operating
- **AND** no Operation history is lost

#### Scenario: Security enforcement has an audit-only phase
- **GIVEN** a new admission or token policy
- **WHEN** it is introduced
- **THEN** it MUST support audit-only evaluation before enforcement
- **AND** enforcement MUST have a documented rollback switch
