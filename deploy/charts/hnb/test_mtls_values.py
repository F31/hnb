"""Render-only checks for the opt-in mTLS chart values (HARD-004 / 4.4).

Run: python3 deploy/charts/hnb/test_mtls_values.py
Requires Helm and PyYAML. No cluster access or resource writes.

These tests prove the chart surface stays fail-closed: disabled by default with
no HNB_MTLS_* variable, exact SPIFFE peers only, no wildcard or duplicate peer,
and no missing Secret. The optional audit spool volume is also default-off:
enforce mode refuses to render without mtls.audit.enabled and a pre-existing
PVC claim, while audit-only may opt into an ephemeral emptyDir. They do not
issue certificates or enable any cluster.
"""
from pathlib import Path
import subprocess
import tempfile
import unittest

import yaml

import test_candidate_components as _fixture

CHART = Path(__file__).resolve().parent

SPIFFE_PREFIX = "spiffe://hnb.local/ns/hnb-system/sa/"
PLATFORM_PEER = SPIFFE_PREFIX + "apiserver"
APISERVER_PEER = SPIFFE_PREFIX + "platform-api"
PROVIDER_PEER = SPIFFE_PREFIX + "hnb-core-provider"

SERVER_ROLES = {"platform-api": "allowedPeers"}
CLIENT_ROLES = {"apiserver": "clientPeers", "operation-worker": "clientPeers"}


def render(mutate=None):
    doc = _fixture.WholeChartDigestTests().render_values()
    if mutate:
        mutate(doc)
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / "values.yaml"
        path.write_text(yaml.safe_dump(doc, sort_keys=True))
        return subprocess.run(
            ["helm", "template", "fixture", str(CHART), "-f", str(path)],
            capture_output=True, text=True, timeout=120,
        )


def deployment(stdout, name):
    return next(d for d in yaml.safe_load_all(stdout)
                if d and d["kind"] == "Deployment" and d["metadata"]["name"] == name)


def enable(component, peers, **extra):
    def mutate(doc):
        block = dict(doc[component]["mtls"])
        block.update({"enabled": True, "existingSecret": "fixture-mtls"})
        peer_field = SERVER_ROLES.get(component) or CLIENT_ROLES[component]
        block[peer_field] = peers
        block.update(extra)
        doc[component]["mtls"] = block
    return mutate


def mutate_mtls(component, **fields):
    def mutate(doc):
        block = dict(doc[component]["mtls"])
        block.update(fields)
        doc[component]["mtls"] = block
    return mutate


class MtlsChartValuesTests(unittest.TestCase):
    def test_disabled_by_default_renders_no_mtls_surface(self):
        result = render()
        self.assertEqual(result.returncode, 0, result.stderr)
        for component in list(SERVER_ROLES) + list(CLIENT_ROLES):
            with self.subTest(component=component):
                spec = deployment(result.stdout, component)["spec"]["template"]["spec"]
                container = spec["containers"][0]
                names = {e["name"] for e in container["env"]}
                self.assertFalse([n for n in names if n.startswith("HNB_MTLS_")])
                self.assertFalse([m for m in container.get("volumeMounts", [])
                                  if m["name"] == "mtls-identities"])
                self.assertFalse([v for v in spec.get("volumes", [])
                                  if v["name"] == "mtls-identities"])
                self.assertFalse(doc_mtls_enabled(component))

    def test_platform_api_server_renders_exact_peer_allow_list(self):
        result = render(enable("platform-api", [APISERVER_PEER]))
        self.assertEqual(result.returncode, 0, result.stderr)
        spec = deployment(result.stdout, "platform-api")["spec"]["template"]["spec"]
        container = spec["containers"][0]
        env = {e["name"]: e.get("value") for e in container["env"]}
        self.assertEqual(env["HNB_MTLS_MODE"], "audit-only")
        self.assertEqual(env["HNB_MTLS_TRUST_DOMAIN"], "hnb.local")
        self.assertEqual(env["HNB_MTLS_CERT_FILE"], "/var/run/hnb-mtls/tls.crt")
        self.assertEqual(env["HNB_MTLS_KEY_FILE"], "/var/run/hnb-mtls/tls.key")
        self.assertEqual(env["HNB_MTLS_CA_FILE"], "/var/run/hnb-mtls/ca.crt")
        self.assertEqual(env["HNB_MTLS_ALLOWED_PEERS"], APISERVER_PEER)
        self.assertNotIn("HNB_MTLS_CLIENT_PEERS", env)
        mount = next(m for m in container["volumeMounts"] if m["name"] == "mtls-identities")
        self.assertEqual(mount, {"name": "mtls-identities",
                                 "mountPath": "/var/run/hnb-mtls", "readOnly": True})
        volume = next(v["secret"] for v in spec["volumes"] if v["name"] == "mtls-identities")
        self.assertEqual(volume["secretName"], "fixture-mtls")
        self.assertEqual(volume["defaultMode"], 0o440)
        self.assertEqual([i["key"] for i in volume["items"]], ["tls.crt", "tls.key", "ca.crt"])

    def test_apiserver_client_renders_expected_server_peers(self):
        result = render(enable("apiserver", [APISERVER_PEER]))
        self.assertEqual(result.returncode, 0, result.stderr)
        spec = deployment(result.stdout, "apiserver")["spec"]["template"]["spec"]
        container = spec["containers"][0]
        env = {e["name"]: e.get("value") for e in container["env"]}
        self.assertEqual(env["HNB_MTLS_CLIENT_PEERS"], APISERVER_PEER)
        self.assertNotIn("HNB_MTLS_ALLOWED_PEERS", env)
        self.assertEqual(env["HNB_MTLS_MODE"], "audit-only")
        mount = next(m for m in container["volumeMounts"] if m["name"] == "mtls-identities")
        self.assertTrue(mount["readOnly"])
        volume = next(v["secret"] for v in spec["volumes"] if v["name"] == "mtls-identities")
        self.assertEqual(volume["defaultMode"], 0o440)

    def test_operation_worker_client_renders_expected_provider_peers(self):
        result = render(enable("operation-worker", [PROVIDER_PEER]))
        self.assertEqual(result.returncode, 0, result.stderr)
        spec = deployment(result.stdout, "operation-worker")["spec"]["template"]["spec"]
        container = spec["containers"][0]
        env = {e["name"]: e.get("value") for e in container["env"]}
        self.assertEqual(env["HNB_MTLS_CLIENT_PEERS"], PROVIDER_PEER)
        self.assertNotIn("HNB_MTLS_ALLOWED_PEERS", env)
        mount = next(m for m in container["volumeMounts"] if m["name"] == "mtls-identities")
        self.assertEqual(mount["mountPath"], "/var/run/hnb-mtls")
        volume = next(v["secret"] for v in spec["volumes"] if v["name"] == "mtls-identities")
        self.assertEqual(volume["secretName"], "fixture-mtls")

    def test_enforce_mode_is_accepted_and_pinned(self):
        result = render(enable("platform-api", [APISERVER_PEER], mode="enforce",
                               audit={"enabled": True,
                                      "existingClaim": "mtls-audit"}))
        self.assertEqual(result.returncode, 0, result.stderr)
        env = {e["name"]: e.get("value")
               for e in deployment(result.stdout, "platform-api")
               ["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertEqual(env["HNB_MTLS_MODE"], "enforce")
        self.assertEqual(env["HNB_MTLS_AUDIT_FILE"],
                         "/var/run/hnb-mtls-audit/audit.jsonl")

    def test_invalid_configuration_fails_closed(self):
        cases = [
            ("mode", {"mode": "permissive"}, "mtls.mode must be"),
            ("wildcard trust domain", {"trustDomain": "*.local"},
             "mtls.trustDomain is required"),
            ("empty trust domain", {"trustDomain": ""}, "mtls.trustDomain is required"),
            ("missing secret", {"existingSecret": ""},
             "mtls.existingSecret is required"),
            ("wildcard peer", {"peers": ["spiffe://hnb.local/ns/*/sa/apiserver"]},
             "must be an exact"),
            ("foreign trust domain",
             {"peers": [SPIFFE_PREFIX.replace("hnb.local", "evil.local") + "apiserver"]},
             "must be an exact"),
            ("malformed peer", {"peers": ["apiserver"]}, "must be an exact"),
            ("duplicate peer", {"peers": [APISERVER_PEER, APISERVER_PEER]}, "duplicated"),
        ]
        for label, case, expect in cases:
            for component in ("platform-api", "apiserver"):
                with self.subTest(case=label, component=component):
                    peers = case.get("peers", [PLATFORM_PEER])
                    extra = {k: v for k, v in case.items() if k != "peers"}
                    result = render(enable(component, peers, **extra))
                    self.assertNotEqual(result.returncode, 0,
                                        f"{label} unexpectedly rendered for {component}")
                    self.assertIn(expect, result.stderr)


    def test_audit_spool_is_disabled_by_default_and_enforce_requires_it(self):
        result = render()
        self.assertEqual(result.returncode, 0, result.stderr)
        for component in list(SERVER_ROLES) + list(CLIENT_ROLES):
            with self.subTest(component=component):
                spec = deployment(result.stdout, component)["spec"]["template"]["spec"]
                container = spec["containers"][0]
                env = {e["name"]: e.get("value") for e in container["env"]}
                self.assertNotIn("HNB_MTLS_AUDIT_FILE", env)
                self.assertFalse([m for m in container.get("volumeMounts", [])
                                  if m["name"] == "mtls-audit"])
                self.assertFalse([v for v in spec.get("volumes", [])
                                  if v["name"] == "mtls-audit"])
        missing = render(enable("platform-api", [APISERVER_PEER], mode="enforce"))
        self.assertNotEqual(missing.returncode, 0)
        self.assertIn("mtls.audit.enabled is required when mtls.mode is enforce",
                      missing.stderr)
        no_claim = render(enable("platform-api", [APISERVER_PEER], mode="enforce",
                                 audit={"enabled": True}))
        self.assertNotEqual(no_claim.returncode, 0)
        self.assertIn("mtls.audit.existingClaim is required when mtls.mode is enforce",
                      no_claim.stderr)

    def test_audit_only_renders_ephemeral_spool_volume(self):
        result = render(enable("apiserver", [APISERVER_PEER],
                               audit={"enabled": True}))
        self.assertEqual(result.returncode, 0, result.stderr)
        spec = deployment(result.stdout, "apiserver")["spec"]["template"]["spec"]
        container = spec["containers"][0]
        env = {e["name"]: e.get("value") for e in container["env"]}
        self.assertEqual(env["HNB_MTLS_AUDIT_FILE"],
                         "/var/run/hnb-mtls-audit/audit.jsonl")
        mount = next(m for m in container["volumeMounts"] if m["name"] == "mtls-audit")
        self.assertEqual(mount, {"name": "mtls-audit",
                                 "mountPath": "/var/run/hnb-mtls-audit",
                                 "readOnly": False})
        volume = next(v for v in spec["volumes"] if v["name"] == "mtls-audit")
        self.assertEqual(volume, {"name": "mtls-audit", "emptyDir": {}})

    def test_enforce_with_claim_renders_persistent_audit_spool(self):
        result = render(enable("operation-worker", [PROVIDER_PEER],
                               mode="enforce",
                               audit={"enabled": True,
                                      "existingClaim": "hnb-mtls-audit",
                                      "mountPath": "/var/lib/hnb/mtls-audit",
                                      "fileName": "events.jsonl"}))
        self.assertEqual(result.returncode, 0, result.stderr)
        spec = deployment(result.stdout, "operation-worker")["spec"]["template"]["spec"]
        container = spec["containers"][0]
        env = {e["name"]: e.get("value") for e in container["env"]}
        self.assertEqual(env["HNB_MTLS_AUDIT_FILE"],
                         "/var/lib/hnb/mtls-audit/events.jsonl")
        mount = next(m for m in container["volumeMounts"] if m["name"] == "mtls-audit")
        self.assertEqual(mount["mountPath"], "/var/lib/hnb/mtls-audit")
        self.assertFalse(mount["readOnly"])
        volume = next(v for v in spec["volumes"] if v["name"] == "mtls-audit")
        self.assertEqual(volume["persistentVolumeClaim"],
                         {"claimName": "hnb-mtls-audit"})

    def test_invalid_audit_spool_configuration_fails_closed(self):
        disabled = render(mutate_mtls("platform-api", audit={"enabled": True}))
        self.assertNotEqual(disabled.returncode, 0)
        self.assertIn("mtls.audit.enabled requires mtls.enabled", disabled.stderr)
        cases = [
            ("relative mount path", {"mountPath": "audit"},
             "mtls.audit.mountPath must be an absolute path"),
            ("overlap secret mount", {"mountPath": "/var/run/hnb-mtls/audit"},
             "mtls.audit.mountPath must not overlap /var/run/hnb-mtls"),
            ("path traversal filename", {"fileName": "../audit.jsonl"},
             "mtls.audit.fileName must be a plain file name"),
            ("invalid claim name", {"existingClaim": "Bad_Claim"},
             "mtls.audit.existingClaim must be a DNS-1123 name"),
        ]
        for label, audit, expect in cases:
            with self.subTest(case=label):
                result = render(enable("platform-api", [APISERVER_PEER],
                                       audit={"enabled": True, **audit}))
                self.assertNotEqual(result.returncode, 0,
                                    f"{label} unexpectedly rendered")
                self.assertIn(expect, result.stderr)

    def test_audit_rotation_overrides_render_only_when_set(self):
        result = render(enable("platform-api", [APISERVER_PEER],
                               audit={"enabled": True}))
        self.assertEqual(result.returncode, 0, result.stderr)
        env = {e["name"]: e.get("value")
               for e in deployment(result.stdout, "platform-api")
               ["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertNotIn("HNB_MTLS_AUDIT_MAX_BYTES", env)
        self.assertNotIn("HNB_MTLS_AUDIT_RETENTION", env)
        tuned = render(enable("platform-api", [APISERVER_PEER],
                              audit={"enabled": True, "maxBytes": "1048576",
                                     "retention": "3"}))
        self.assertEqual(tuned.returncode, 0, tuned.stderr)
        env = {e["name"]: e.get("value")
               for e in deployment(tuned.stdout, "platform-api")
               ["spec"]["template"]["spec"]["containers"][0]["env"]}
        self.assertEqual(env["HNB_MTLS_AUDIT_MAX_BYTES"], "1048576")
        self.assertEqual(env["HNB_MTLS_AUDIT_RETENTION"], "3")

    def test_invalid_audit_rotation_configuration_fails_closed(self):
        orphan = render(enable("platform-api", [APISERVER_PEER],
                               audit={"enabled": False, "maxBytes": "1024"}))
        self.assertNotEqual(orphan.returncode, 0)
        self.assertIn("mtls.audit.maxBytes/retention require mtls.audit.enabled",
                      orphan.stderr)
        cases = [
            ("zero maxBytes", {"maxBytes": "0"}, "mtls.audit.maxBytes must be a positive integer"),
            ("negative retention", {"retention": "-1"}, "mtls.audit.retention must be a positive integer"),
            ("non-numeric maxBytes", {"maxBytes": "1Mi"}, "mtls.audit.maxBytes must be a positive integer"),
            ("fractional retention", {"retention": "1.5"}, "mtls.audit.retention must be a positive integer"),
        ]
        for label, audit, expect in cases:
            with self.subTest(case=label):
                result = render(enable("platform-api", [APISERVER_PEER],
                                       audit={"enabled": True, **audit}))
                self.assertNotEqual(result.returncode, 0,
                                    f"{label} unexpectedly rendered")
                self.assertIn(expect, result.stderr)

    def test_empty_peer_list_fails_closed_for_both_roles(self):
        for component in ("platform-api", "apiserver"):
            with self.subTest(component=component):
                result = render(enable(component, []))
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("must list exact peer", result.stderr)


def doc_mtls_enabled(component):
    values = yaml.safe_load((CHART / "charts" / component / "values.yaml").read_text())
    return bool((values.get("mtls") or {}).get("enabled"))


if __name__ == "__main__":
    unittest.main()
