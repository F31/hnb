"""Contract-code parity gate for the fleet backend compatibility declaration.

`deploy/compat/fleet-backend-compat.yaml` is only worth something if it matches
the code that enforces it. This gate fails when:

- the YAML and the Go requirement tables disagree on the API surface,
- the karmada-provider speaks an API the contract does not declare,
- OCM is ever described as usable while no adapter exists,
- a backend is marked approved/supported without a recorded upstream run.

Nothing here proves upstream compatibility. It proves the declaration and the
adapter cannot drift apart silently.
"""

from __future__ import annotations

import re
import unittest
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parents[2]
CONTRACT = Path(__file__).resolve().parent / "fleet-backend-compat.yaml"
COMPAT_GO = REPO_ROOT / "cmd/karmada-provider/internal/fleetcompat/compat.go"
PROPAGATOR_GO = REPO_ROOT / "cmd/karmada-provider/internal/provider/propagator.go"

SUPPORTED_STATES = {"supported-with-limits", "unsupported"}
SCHEMA = "hnb.fleet-compat/v1"

REQUIREMENT_RE = re.compile(
    r'\{Group:\s*"([^"]+)",\s*Version:\s*"([^"]+)",\s*Resource:\s*"([^"]+)",\s*Access:\s*"([^"]+)"\}'
)
STATE_RE = re.compile(r"\bBackend(\w+):\s*(State\w+),")
REASON_RE = re.compile(r'\bReason\w+\s*=\s*"(FLEET_BACKEND_[A-Z_]+)"')
GO_GVR_RE = re.compile(
    r'Group:\s*"([^"]+)",\s*Version:\s*"([^"]+)",\s*Resource:\s*"([^"]+)"'
)

GO_STATE_TO_YAML = {
    "StateSupportedWithLimits": "supported-with-limits",
    "StateUnsupported": "unsupported",
}


def _block(source: str, start: str) -> str:
    """Return the brace-balanced block that begins at `start`."""
    index = source.index(start) + len(start)
    depth = 1
    out = []
    for char in source[index:]:
        if char == "{":
            depth += 1
        elif char == "}":
            depth -= 1
            if depth == 0:
                return "".join(out)
        out.append(char)
    raise ValueError(f"unbalanced braces after {start!r}")


def parse_go_requirements(source: str) -> dict[str, list[dict[str, str]]]:
    block = _block(source, "var requirements = map[Backend][]Requirement{")
    parsed: dict[str, list[dict[str, str]]] = {}
    for name, body in re.findall(
        r"(Backend\w+):\s*\{(.*?)\n\t\}", block, flags=re.S
    ):
        key = name.removeprefix("Backend").lower()
        parsed[key] = [
            {"group": g, "version": v, "resource": r, "access": a}
            for g, v, r, a in REQUIREMENT_RE.findall(body)
        ]
    if "ocm" not in parsed:
        parsed["ocm"] = []
    return parsed


def parse_go_untested(source: str) -> dict[str, list[str]]:
    block = _block(source, "var untestedApiVersions = map[Backend][]string{")
    return {
        name.removeprefix("Backend").lower(): re.findall(r'"([^"]+)"', body)
        for name, body in re.findall(r"(Backend\w+):\s*\{([^}]*)\}", block)
    }


def parse_go_states(source: str) -> dict[str, str]:
    block = _block(source, "var states = map[Backend]State{")
    return {
        name.removeprefix("Backend").lower(): state
        for name, state in STATE_RE.findall(block)
    }


def parse_go_reasons(source: str) -> set[str]:
    return set(REASON_RE.findall(source))


def parse_propagator_gvrs(source: str) -> set[tuple[str, str, str]]:
    return set(GO_GVR_RE.findall(source))


def _triples(entries: Any) -> set[tuple[str, str, str]]:
    return {
        (e["group"], e["version"], e["resource"])
        for e in entries or []
    }


def validate(
    doc: dict[str, Any],
    go_requirements: dict[str, list[dict[str, str]]],
    go_untested: dict[str, list[str]],
    go_states: dict[str, str],
    go_reasons: set[str],
    propagator_gvrs: set[tuple[str, str, str]],
    repo_root: Path = REPO_ROOT,
) -> list[str]:
    errors: list[str] = []

    if doc.get("schemaVersion") != SCHEMA:
        errors.append(f"schemaVersion must be {SCHEMA}, got {doc.get('schemaVersion')!r}")

    ownership = doc.get("ownership") or {}
    if ownership.get("selfBuiltScheduler") is not False:
        errors.append("ownership.selfBuiltScheduler must be false: design D8 forbids a self-built scheduler")
    for field in ("hnb", "upstream"):
        if not ownership.get(field):
            errors.append(f"ownership.{field} must list what that side owns")

    backends = doc.get("backends") or {}
    for required in ("karmada", "ocm"):
        if required not in backends:
            errors.append(f"backends.{required} must be declared")

    evidence = doc.get("evidence") or {}
    run_state = evidence.get("realUpstreamRun")
    if run_state is None:
        errors.append("evidence.realUpstreamRun must be stated explicitly (use 'none')")
    if run_state == "none":
        for backend, entry in backends.items():
            if entry.get("testedUpstreamVersions"):
                errors.append(
                    f"backends.{backend}.testedUpstreamVersions must be empty while "
                    "evidence.realUpstreamRun is none"
                )
    if doc.get("status") == "approved" and run_state in (None, "none"):
        errors.append("status approved requires evidence.realUpstreamRun, not 'none'")
    if run_state not in (None, "none"):
        for field in ("executedAt", "upstreamVersionObserved", "scenarioSuite"):
            if not evidence.get(field):
                errors.append(f"a recorded upstream run requires evidence.{field}")

    for name, entry in backends.items():
        state = entry.get("state")
        if state not in SUPPORTED_STATES:
            errors.append(f"backends.{name}.state must be one of {sorted(SUPPORTED_STATES)}, got {state!r}")
            continue
        go_state = go_states.get(name)
        if go_state is None:
            errors.append(f"backend {name} is missing from the Go state table")
        elif GO_STATE_TO_YAML.get(go_state) != state:
            errors.append(
                f"backends.{name}.state={state} disagrees with Go {go_state}"
            )
        if state == "unsupported":
            if entry.get("adapter") is not None:
                errors.append(f"backends.{name} is unsupported but declares an adapter")
            if entry.get("requiredApis"):
                errors.append(f"backends.{name} is unsupported but declares requiredApis")
        else:
            if not entry.get("adapter"):
                errors.append(f"backends.{name} is supported but declares no adapter")
            if not entry.get("requiredApis"):
                errors.append(f"backends.{name} is supported but declares no requiredApis")
        if not entry.get("reason"):
            errors.append(f"backends.{name} must state why it has that support level")

        declared = _triples(entry.get("requiredApis"))
        from_go = _triples(go_requirements.get(name))
        if declared != from_go:
            errors.append(
                f"backends.{name}.requiredApis drift from Go: only in YAML={sorted(declared - from_go)}, "
                f"only in Go={sorted(from_go - declared)}"
            )
        declared_untested = set(entry.get("untestedApiVersions") or [])
        from_go_untested = set(go_untested.get(name) or [])
        if declared_untested != from_go_untested:
            errors.append(
                f"backends.{name}.untestedApiVersions drift from Go: "
                f"YAML={sorted(declared_untested)}, Go={sorted(from_go_untested)}"
            )

    karmada = backends.get("karmada") or {}
    declared_karmada = _triples(karmada.get("requiredApis"))
    untested_versions = set(karmada.get("untestedApiVersions") or [])
    for group, version, resource in sorted(propagator_gvrs):
        if (group, version, resource) not in declared_karmada:
            errors.append(
                f"propagator.go speaks {group}/{version} {resource} which the contract does not declare"
            )
        if f"{group}/{version}" in untested_versions:
            errors.append(
                f"propagator.go speaks untested version {group}/{version}"
            )

    enforcement = doc.get("enforcement") or {}
    declared_reasons = set(enforcement.get("reasonCodes") or [])
    if declared_reasons != go_reasons:
        errors.append(
            f"enforcement.reasonCodes drift from Go: only in YAML={sorted(declared_reasons - go_reasons)}, "
            f"only in Go={sorted(go_reasons - declared_reasons)}"
        )
    if enforcement.get("onMismatch") != "exit-non-zero":
        errors.append("enforcement.onMismatch must be exit-non-zero: a half-working adapter is worse than a stopped one")
    for field in ("preflight", "preflightCallSite", "contractGoTest", "contractParityTest"):
        value = enforcement.get(field)
        if not value:
            errors.append(f"enforcement.{field} must be declared")
        elif not (repo_root / value).exists():
            errors.append(f"enforcement.{field} points at a missing path: {value}")

    return errors


class FleetCompatContractTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        cls.compat_src = COMPAT_GO.read_text(encoding="utf-8")
        cls.propagator_src = PROPAGATOR_GO.read_text(encoding="utf-8")
        cls.go_requirements = parse_go_requirements(cls.compat_src)
        cls.go_untested = parse_go_untested(cls.compat_src)
        cls.go_states = parse_go_states(cls.compat_src)
        cls.go_reasons = parse_go_reasons(cls.compat_src)
        cls.propagator_gvrs = parse_propagator_gvrs(cls.propagator_src)

    def check(self, doc=None, gvrs=None) -> list[str]:
        return validate(
            doc if doc is not None else self.doc,
            self.go_requirements,
            self.go_untested,
            self.go_states,
            self.go_reasons,
            self.propagator_gvrs if gvrs is None else gvrs,
        )

    def test_contract_matches_code(self):
        self.assertEqual(self.check(), [])

    def test_parsers_found_the_declared_surface(self):
        self.assertEqual(
            {(r["group"], r["version"], r["resource"]) for r in self.go_requirements["karmada"]},
            {
                ("policy.karmada.io", "v1alpha1", "propagationpolicies"),
                ("cluster.karmada.io", "v1alpha1", "clusters"),
            },
        )
        self.assertEqual(self.go_requirements["ocm"], [])
        self.assertEqual(self.go_untested["karmada"], ["policy.karmada.io/v1alpha2"])
        self.assertEqual(self.go_states["ocm"], "StateUnsupported")
        self.assertIn("policy.karmada.io", {g for g, _, _ in self.propagator_gvrs})

    def test_missing_yaml_api_is_detected(self):
        doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        doc["backends"]["karmada"]["requiredApis"] = doc["backends"]["karmada"]["requiredApis"][:1]
        self.assertTrue(
            any("requiredApis drift from Go" in e for e in self.check(doc)),
            self.check(doc),
        )

    def test_ocm_cannot_be_declared_supported(self):
        doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        doc["backends"]["ocm"]["state"] = "supported-with-limits"
        doc["backends"]["ocm"]["adapter"] = "cmd/karmada-provider"
        doc["backends"]["ocm"]["requiredApis"] = [
            {"group": "cluster.open-cluster-management.io", "version": "v1", "resource": "managedclusters", "access": "read"}
        ]
        errors = self.check(doc)
        self.assertTrue(any("disagrees with Go StateUnsupported" in e for e in errors), errors)

    def test_undecorated_propagator_api_is_detected(self):
        gvrs = set(self.propagator_gvrs) | {("policy.karmada.io", "v1alpha2", "propagationpolicies")}
        errors = self.check(gvrs=gvrs)
        self.assertTrue(any("does not declare" in e for e in errors), errors)
        self.assertTrue(any("untested version" in e for e in errors), errors)

    def test_reason_code_drift_is_detected(self):
        doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        doc["enforcement"]["reasonCodes"] = doc["enforcement"]["reasonCodes"][:-1]
        self.assertTrue(any("reasonCodes drift from Go" in e for e in self.check(doc)), self.check(doc))

    def test_approved_without_evidence_is_rejected(self):
        doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        doc["status"] = "approved"
        self.assertTrue(
            any("requires evidence.realUpstreamRun" in e for e in self.check(doc)),
            self.check(doc),
        )

    def test_claimed_tested_version_without_run_is_rejected(self):
        doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        doc["backends"]["karmada"]["testedUpstreamVersions"] = ["v1.99.0"]
        self.assertTrue(
            any("testedUpstreamVersions must be empty" in e for e in self.check(doc)),
            self.check(doc),
        )

    def test_missing_enforcement_path_is_rejected(self):
        doc = yaml.safe_load(CONTRACT.read_text(encoding="utf-8"))
        doc["enforcement"]["preflight"] = "cmd/karmada-provider/internal/does-not-exist"
        self.assertTrue(
            any("missing path" in e for e in self.check(doc)),
            self.check(doc),
        )


if __name__ == "__main__":
    unittest.main()
