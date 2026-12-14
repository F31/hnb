# Operator Documentation

- [Threat model](security/threat-model.md): assets, trust boundaries and 14 code-grounded threats with the tests that enforce them, plus the four gaps worth fixing first.
- [Failure-mode matrix](operations/failure-mode-matrix.md): what fails, what can be seen today (most of it cannot) and which runbook to follow.
- [Capacity model](capacity-model.md): the planning formula behind `hnbctl capacity`, its defaults, reason codes and why a fitting report is not an install authorization.
- [Workload storage operator guide](workload-storage-operator-guide.md): architecture and ownership, IAM, discovery/freshness, metrics, retained volumes, driver lifecycle, alerts, route migration, rollback, and deprecation.
- [Storage Provider metric adapters](storage-provider-metrics.md)
- [Storage Provider conformance matrix](storage-provider-conformance-matrix.md)
- [Artifact storage operations](artifact-storage-operations.md)
- [Provider SDK migration and rollback](deployment/provider-sdk-migration.md): v1→v2 wire mapping, independent-process→SDK consolidation steps, rollback and the in-process-vs-live-conformance boundary.
- [External identity contract](deployment/external-identity.md): OIDC/LDAP/SSO configuration and group→role mapping contract (task 4.1); fail-closed rules and the platform-as-IdP vs platform-consumes-IdP distinction.
- [Restore runbook](restore-runbook.md)
- [Governance](governance.md)
- [产品闭环决策基线（1.4/1.5 批准输入）](deployment/decision-baseline.md)
