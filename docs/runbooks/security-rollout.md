---
schemaVersion: hnb.runbook/v1
id: RB-SECURITY-001
title: Security rollout (TLS, credentials, RBAC, policy)
status: blocked
scope: "TLS Secrets, shared credentials, agent enrollment, RBAC bindings and policy versions"
owner: security
requires:
  - maintenance-window
  - change-record
  - consumer-inventory
blockers:
  - "no trusted CA: the only TLS drill used a local CA on one lab endpoint"
  - "the apiserver serves plain HTTP; cookie Secure depends on a forgeable X-Forwarded-Proto header (T-013)"
  - "no automated rotation and no external secret store or KMS"
evidence:
  - level: functional
    report: docs/acceptance/reports/20261114-harbor-trusted-tls.md
    observedAt: "2026-11-14"
    limitations: "single lab Harbor endpoint, local CA"
  - level: lab
    report: docs/acceptance/reports/20261115-g1-harbor-robot-rotation.md
    observedAt: "2026-11-15"
    limitations: "manual robot rotation and revocation; no external Secret/KMS"
---

# Security Rollout Runbook

> Status: **blocked for production**. The mechanisms below exist, but the
> rotation path is manual, the CA is not trusted, and the control plane speaks
> plain HTTP behind the proxy. A successful rollout here proves the steps are
> executable, not that the installation is secure.

## Preconditions

1. A change record names exactly one rollout class per window: TLS, shared
   credential, agent credential, RBAC, or policy. Do not mix them.
2. You have the consumer inventory for the credential being replaced: every
   workload that reads the Secret, and every out-of-cluster client that holds
   the old value. A credential with an unknown consumer is a credential you
   cannot rotate safely.
3. The current state is recorded: Secret names and keys, TLS issuer and expiry,
   `user_roles` rows affected, current policy key/version, and the release lock
   digest.
4. For TLS: the Gateway listener and the referenced `kubernetes.io/tls` Secret
   are known, and the hostname matches the certificate SAN.
5. For agent credentials: you know which targets hold live sessions. Revoking a
   session closes its tunnel, so the target goes offline until it re-enrolls.
6. For RBAC: the syncer is healthy and you know that it reconciles `user_roles`
   into namespaced RoleBindings. Editing RoleBindings by hand will be reverted
   or duplicated.

## Abort conditions

- Any step would enable a plaintext fallback for a registry, the Gateway, or the
  console token. There is no accepted HTTP fallback; stop instead.
- The new TLS Secret is missing a key, has a mismatched SAN, or is not yet
  valid. Replacing a working certificate with a broken one is an outage.
- The apiserver is reached directly over HTTP and the change would drop or
  rewrite `X-Forwarded-Proto`. That header is what sets `Secure` on the session
  cookie; losing it silently downgrades the cookie.
- A shared-credential rotation would leave any consumer on the old value with
  no restart plan. There is no dual-credential overlap window: rotation is
  break-then-fix per consumer.
- An agent enrollment secret is rotated without a `ForceReenroll` path for
  agents that still hold the old secret; they will not come back on their own.
- An RBAC change removes the syncer's own permissions. It then cannot reconcile
  anything, including the fix.

## Procedure

Phase 1 — TLS certificate.

1. Prepare the replacement `kubernetes.io/tls` Secret under the **same name**
   the listener references, so the rollout is a value change, not a reference
   change.
2. Apply it, then confirm the listener serves the new certificate and the chain
   verifies against the intended CA. Do not treat "the pod restarted" as proof.

   ```bash
   openssl s_client -connect <host>:443 -servername <host> </dev/null 2>/dev/null \
     | openssl x509 -noout -subject -issuer -dates
   ```

3. Record expiry, days remaining, listener and Secret name. If Prometheus is
   configured, cross-check `hnb_tls_certificate_expiry_timestamp_seconds`;
   otherwise say the metric was not observed rather than implying it was.

Phase 2 — shared credentials (database, broker, internal clients).

4. Rotate in dependency order: the datastore credential first, then consumers.
   Prepare the new Secret, apply it, restart the workloads that hold pooled
   connections, and watch for authentication errors before moving on.

   ```bash
   kubectl -n hnb-system rollout restart deploy/<consumer>
   kubectl -n hnb-system rollout status deploy/<consumer>
   ```

5. Never write the new credential into a support bundle, a run log, or a
   ticket. `hnbctl collect` redacts known shapes, but an unrecognised format
   still passes; do not rely on it as a control.

Phase 3 — agent credentials.

6. Rotate an enrollment secret only together with the agent's re-enrollment
   step. Existing sessions rotate by generation; a revoked session can never
   rotate again, by design. Record which targets were re-enrolled and which
   were deliberately retired.

Phase 4 — RBAC and policy.

7. Change `user_roles` and let the syncer reconcile RoleBindings. Verify the
   binding appears or disappears, and that the sync wrote its audit row.
8. Roll out a policy version as a normal Operation: the Operation records
   `policy_key`, version and decision, and a denied request writes
   `permission_denied` before the 403 is returned. Verify the audit row exists;
   a denial with no audit row is a defect, not a policy success.

## Verify

- The served certificate matches the intended issuer and SAN, and the old
  certificate is gone from the listener.
- Login works end to end; the session cookie is `Secure` when the request
  arrived over HTTPS.
- No consumer logs authentication failures after the rotation, and no workload
  is still mounting the previous Secret name.
- Agents that were re-enrolled show a fresh session; retired targets fail to
  enroll.
- RoleBindings match `user_roles` in both directions (added and removed), with
  matching audit rows.
- Policy-denied Operations carry `permission_denied` audit rows and a recorded
  policy version.

## Evidence

- `docs/acceptance/reports/20261114-harbor-trusted-tls.md` — trusted TLS against
  a local CA on one lab endpoint.
- `docs/acceptance/reports/20261115-g1-harbor-robot-rotation.md` — manual robot
  rotation and revocation, no external Secret or KMS.
- `docs/security/threat-model.yaml` — T-008 (bundle leakage, enforced), T-011
  (audit is append-only by convention, gap), T-013 (plaintext control plane,
  gap).
- `docs/runbooks/slo-capacity-certificate.md` — certificate-expiry evidence and
  its `Unknown` behaviour when the exporter is absent.

## Current limits

- No automated rotation, no external secret store, no KMS-backed envelope; every
  step is manual and depends on the operator's inventory being correct.
- The CA is local in the only drill; a production trusted CA has not been
  installed or verified.
- The apiserver serves plain HTTP and derives cookie `Secure` from
  `X-Forwarded-Proto` (T-013). A proxy misconfiguration downgrades sessions
  silently.
- Audit rows are append-only by convention only; nothing prevents UPDATE or
  DELETE (T-011).
- Without Prometheus the certificate-expiry metric is never observed, so
  "certificate is fine" is an assumption, not a measurement.
