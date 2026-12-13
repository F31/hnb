#!/usr/bin/env python3
"""Validate the architecture documents added by HARD-010 / 10.4.

Three documents make factual claims about code, so each claim is checked against
the tree instead of being trusted:

  docs/security/threat-model.yaml      -> codeRefs, verification tests, ids used
                                          by the readable companion
  docs/operations/failure-mode-matrix.yaml -> componentRef, runbook, detection
                                          refs, evidence refs
  docs/capacity-model.yaml             -> every constant is re-extracted from
                                          cmd/hnbctl/internal/toolkit/capacity.go

The failure mode of a documentation gate is silence: if it cannot parse the
thing it is checking, it must fail loudly rather than skip the check.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path
from typing import Any, Iterable

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

THREAT_MODEL = "docs/security/threat-model.yaml"
THREAT_MODEL_DOC = "docs/security/threat-model.md"
FAILURE_MODES = "docs/operations/failure-mode-matrix.yaml"
FAILURE_MODES_DOC = "docs/operations/failure-mode-matrix.md"
CAPACITY_MODEL = "docs/capacity-model.yaml"
CAPACITY_MODEL_DOC = "docs/capacity-model.md"
CAPACITY_GO = "cmd/hnbctl/internal/toolkit/capacity.go"

THREAT_CATEGORIES = {
    "spoofing",
    "tampering",
    "repudiation",
    "information-disclosure",
    "denial-of-service",
    "elevation",
}
THREAT_STATUSES = {"enforced", "partial", "gap"}
DETECTION_LEVELS = {"stored", "defined", "gap"}
EVIDENCE_STATES = {"functional-drill", "not-drilled"}


def _load(root: Path, rel: str, errors: list[str]) -> Any:
    path = root / rel
    if not path.is_file():
        errors.append(f"{rel}: missing")
        return None
    try:
        return yaml.safe_load(path.read_text(encoding="utf-8"))
    except yaml.YAMLError as exc:  # pragma: no cover - exercised via bad fixture
        errors.append(f"{rel}: invalid YAML: {exc}")
        return None


def _text(root: Path, rel: str, errors: list[str]) -> str:
    path = root / rel
    if not path.is_file():
        errors.append(f"{rel}: missing")
        return ""
    return path.read_text(encoding="utf-8")


def _test_exists(path: Path, name: str) -> bool:
    """A named test must exist as a Go func or a Python def in that file."""
    source = path.read_text(encoding="utf-8", errors="replace")
    if path.suffix == ".go":
        return re.search(rf"^func {re.escape(name)}\(", source, re.M) is not None
    # Python tests usually live inside a TestCase class, so allow indentation.
    return re.search(rf"^\s*def {re.escape(name)}\(", source, re.M) is not None


def check_threat_model(root: Path) -> list[str]:
    errors: list[str] = []
    doc = _load(root, THREAT_MODEL, errors)
    if doc is None:
        return errors
    if doc.get("schemaVersion") != "hnb.threat-model/v1":
        errors.append(f"{THREAT_MODEL}: schemaVersion must be hnb.threat-model/v1")

    assets = {a["id"] for a in doc.get("assets") or [] if "id" in a}
    boundaries = {b["id"] for b in doc.get("trustBoundaries") or [] if "id" in b}
    if not assets:
        errors.append(f"{THREAT_MODEL}: no assets declared")
    if not boundaries:
        errors.append(f"{THREAT_MODEL}: no trust boundaries declared")

    for boundary in doc.get("trustBoundaries") or []:
        for ref in boundary.get("enforcedBy") or []:
            if not (root / ref).exists():
                errors.append(f"{THREAT_MODEL}: {boundary.get('id')}.enforcedBy path missing: {ref}")

    seen: set[str] = set()
    threats = doc.get("threats") or []
    if not threats:
        errors.append(f"{THREAT_MODEL}: no threats declared")
    for threat in threats:
        tid = threat.get("id", "<missing id>")
        if tid in seen:
            errors.append(f"{THREAT_MODEL}: duplicate threat id {tid}")
        seen.add(tid)
        if threat.get("category") not in THREAT_CATEGORIES:
            errors.append(f"{THREAT_MODEL}: {tid} has unknown category {threat.get('category')!r}")
        if threat.get("asset") not in assets:
            errors.append(f"{THREAT_MODEL}: {tid} references unknown asset {threat.get('asset')!r}")
        if threat.get("boundary") not in boundaries:
            errors.append(
                f"{THREAT_MODEL}: {tid} references unknown boundary {threat.get('boundary')!r}"
            )
        status = threat.get("status")
        if status not in THREAT_STATUSES:
            errors.append(f"{THREAT_MODEL}: {tid} has unknown status {status!r}")

        verification = threat.get("verification") or []
        if status == "enforced" and not verification:
            # Claiming enforcement without a failing test is the exact dishonesty
            # this gate exists to prevent.
            errors.append(f"{THREAT_MODEL}: {tid} claims enforced with no verification")
        for entry in verification:
            rel = entry.get("file", "")
            path = root / rel
            if not rel or not path.is_file():
                errors.append(f"{THREAT_MODEL}: {tid} verification file missing: {rel!r}")
                continue
            tests = entry.get("tests") or []
            if not tests:
                errors.append(f"{THREAT_MODEL}: {tid} verification {rel} lists no tests")
            for name in tests:
                if not _test_exists(path, name):
                    errors.append(f"{THREAT_MODEL}: {tid} test {name!r} not found in {rel}")

        if status in {"partial", "gap"} and not str(threat.get("residualRisk") or "").strip():
            errors.append(f"{THREAT_MODEL}: {tid} is {status} without a residualRisk")

        refs = threat.get("codeRefs") or []
        if not refs:
            errors.append(f"{THREAT_MODEL}: {tid} has no codeRefs")
        for ref in refs:
            if not (root / ref).exists():
                errors.append(f"{THREAT_MODEL}: {tid} codeRef missing: {ref}")

    companion = _text(root, THREAT_MODEL_DOC, errors)
    for tid in seen:
        if tid not in companion:
            errors.append(f"{THREAT_MODEL_DOC}: does not mention {tid}")
    return errors


def check_failure_modes(root: Path) -> list[str]:
    errors: list[str] = []
    doc = _load(root, FAILURE_MODES, errors)
    if doc is None:
        return errors
    if doc.get("schemaVersion") != "hnb.failure-modes/v1":
        errors.append(f"{FAILURE_MODES}: schemaVersion must be hnb.failure-modes/v1")

    seen: set[str] = set()
    modes = doc.get("modes") or []
    if not modes:
        errors.append(f"{FAILURE_MODES}: no failure modes declared")
    for mode in modes:
        mid = mode.get("id", "<missing id>")
        if mid in seen:
            errors.append(f"{FAILURE_MODES}: duplicate mode id {mid}")
        seen.add(mid)

        component_ref = mode.get("componentRef", "")
        if not component_ref or not (root / component_ref).exists():
            errors.append(f"{FAILURE_MODES}: {mid} componentRef missing: {component_ref!r}")

        detection = mode.get("detection") or {}
        level = detection.get("level")
        refs = detection.get("refs") or []
        if level not in DETECTION_LEVELS:
            errors.append(f"{FAILURE_MODES}: {mid} has unknown detection level {level!r}")
        if level == "gap" and refs:
            # A gap with references is a contradiction: either the signal exists
            # or it does not.
            errors.append(f"{FAILURE_MODES}: {mid} is gap but lists detection refs")
        if level in {"stored", "defined"} and not refs:
            errors.append(f"{FAILURE_MODES}: {mid} is {level} without detection refs")
        if level == "gap" and not str(detection.get("note") or "").strip():
            errors.append(f"{FAILURE_MODES}: {mid} is gap without a note explaining what is absent")
        for ref in refs:
            if not (root / ref).exists():
                errors.append(f"{FAILURE_MODES}: {mid} detection ref missing: {ref}")

        runbook = (mode.get("recovery") or {}).get("runbook", "")
        if not runbook or not (root / runbook).is_file():
            errors.append(f"{FAILURE_MODES}: {mid} recovery runbook missing: {runbook!r}")

        evidence = mode.get("evidence") or {}
        state = evidence.get("state")
        if state not in EVIDENCE_STATES:
            errors.append(f"{FAILURE_MODES}: {mid} has unknown evidence state {state!r}")
        if state == "functional-drill" and not (evidence.get("refs") or []):
            errors.append(f"{FAILURE_MODES}: {mid} claims a drill with no report reference")
        for ref in evidence.get("refs") or []:
            if not (root / ref).exists():
                errors.append(f"{FAILURE_MODES}: {mid} evidence ref missing: {ref}")

    companion = _text(root, FAILURE_MODES_DOC, errors)
    for mid in seen:
        if mid not in companion:
            errors.append(f"{FAILURE_MODES_DOC}: does not mention {mid}")
    return errors


def _extract(pattern: str, source: str, what: str, errors: list[str]) -> re.Match[str] | None:
    match = re.search(pattern, source)
    if match is None:
        errors.append(f"{CAPACITY_GO}: cannot extract {what}; the model changed and the doc must follow")
    return match


def check_capacity(root: Path) -> list[str]:
    errors: list[str] = []
    doc = _load(root, CAPACITY_MODEL, errors)
    if doc is None:
        return errors
    if doc.get("schemaVersion") != "hnb.capacity-model/v1":
        errors.append(f"{CAPACITY_MODEL}: schemaVersion must be hnb.capacity-model/v1")

    go_path = root / CAPACITY_GO
    if not go_path.is_file():
        errors.append(f"{CAPACITY_GO}: missing")
        return errors
    source = go_path.read_text(encoding="utf-8")

    defaults = doc.get("defaults") or {}
    reserve = defaults.get("reservePerNode") or {}
    headroom = defaults.get("headroomPercent") or {}
    multiplier = defaults.get("multiplierPercent") or {}

    delivery = _extract(
        r"cpu, memory, disk := int64\((\d+)\), int64\((\d+)\), int64\((\d+)\)",
        source,
        "delivery reserve",
        errors,
    )
    if delivery:
        got = {
            "cpuMilli": int(delivery.group(1)),
            "memoryMi": int(delivery.group(2)),
            "diskGi": int(delivery.group(3)),
        }
        if (reserve.get("delivery") or {}) != got:
            errors.append(
                f"{CAPACITY_MODEL}: defaults.reservePerNode.delivery {reserve.get('delivery')} "
                f"!= capacity.go {got}"
            )

    startup = _extract(
        r"cpu, memory, disk = (\d+), (\d+), (\d+)", source, "startup reserve", errors
    )
    if startup:
        got = {
            "cpuMilli": int(startup.group(1)),
            "memoryMi": int(startup.group(2)),
            "diskGi": int(startup.group(3)),
        }
        if (reserve.get("startup") or {}) != got:
            errors.append(
                f"{CAPACITY_MODEL}: defaults.reservePerNode.startup {reserve.get('startup')} "
                f"!= capacity.go {got}"
            )

    reported = _extract(r"HeadroomPercent: (\d+)", source, "delivery headroomPercent", errors)
    if reported and int(reported.group(1)) != headroom.get("delivery"):
        errors.append(
            f"{CAPACITY_MODEL}: defaults.headroomPercent.delivery {headroom.get('delivery')} "
            f"!= capacity.go {reported.group(1)}"
        )
    reported_startup = _extract(
        r"r\.HeadroomPercent = (\d+)", source, "startup headroomPercent", errors
    )
    if reported_startup and int(reported_startup.group(1)) != headroom.get("startup"):
        errors.append(
            f"{CAPACITY_MODEL}: defaults.headroomPercent.startup {headroom.get('startup')} "
            f"!= capacity.go {reported_startup.group(1)}"
        )

    factor = _extract(r"headroom := int64\((\d+)\)", source, "delivery multiplier", errors)
    if factor and int(factor.group(1)) != multiplier.get("delivery"):
        errors.append(
            f"{CAPACITY_MODEL}: defaults.multiplierPercent.delivery {multiplier.get('delivery')} "
            f"!= capacity.go {factor.group(1)}"
        )
    factor_startup = _extract(r"headroom = (\d+)", source, "startup multiplier", errors)
    if factor_startup and int(factor_startup.group(1)) != multiplier.get("startup"):
        errors.append(
            f"{CAPACITY_MODEL}: defaults.multiplierPercent.startup {multiplier.get('startup')} "
            f"!= capacity.go {factor_startup.group(1)}"
        )

    cache = _extract(
        r"DownloadCacheGi = int64\(len\(nodes\)\) \* (\d+)", source, "download cache per node", errors
    )
    if cache and int(cache.group(1)) != defaults.get("downloadCacheGiPerNode"):
        errors.append(
            f"{CAPACITY_MODEL}: defaults.downloadCacheGiPerNode "
            f"{defaults.get('downloadCacheGiPerNode')} != capacity.go {cache.group(1)}"
        )

    minimums = doc.get("nodeMinimums") or {}
    for pattern, key, what in (
        (r"n\.CPUMilli <= (\d+)", "cpuMilliExclusive", "node cpu minimum"),
        (r"n\.MemoryMi <= (\d+)", "memoryMiExclusive", "node memory minimum"),
        (r"n\.DiskGi < (\d+)", "diskGiMinimum", "node disk minimum"),
    ):
        match = _extract(pattern, source, what, errors)
        if match and int(match.group(1)) != minimums.get(key):
            errors.append(
                f"{CAPACITY_MODEL}: nodeMinimums.{key} {minimums.get(key)} "
                f"!= capacity.go {match.group(1)}"
            )

    # Reason codes: every code the Go code can emit must be documented, and the
    # document must not invent one that the code never emits.
    emitted = set(re.findall(r'r\.Reasons = append\(r\.Reasons, "([A-Z_]+)"\)', source))
    emitted |= set(re.findall(r'"([A-Z_]+):"\+', source))
    documented = {entry.get("code") for entry in doc.get("reasonCodes") or []}
    if not emitted:
        errors.append(f"{CAPACITY_GO}: cannot extract reason codes")
    for code in sorted(emitted - documented):
        errors.append(f"{CAPACITY_MODEL}: reason code {code} is emitted by capacity.go but undocumented")
    for code in sorted(documented - emitted):
        errors.append(f"{CAPACITY_MODEL}: reason code {code} is documented but never emitted")

    prose = _text(root, CAPACITY_MODEL_DOC, errors)
    for code in sorted(emitted):
        if code not in prose:
            errors.append(f"{CAPACITY_MODEL_DOC}: does not mention reason code {code}")
    for code in sorted(documented):
        meaning = next(
            (e.get("meaning") for e in doc["reasonCodes"] if e.get("code") == code), None
        )
        if not str(meaning or "").strip():
            errors.append(f"{CAPACITY_MODEL}: reason code {code} has no meaning")

    return errors


def validate(root: Path = REPO_ROOT) -> dict[str, Any]:
    errors = [
        *check_threat_model(root),
        *check_failure_modes(root),
        *check_capacity(root),
    ]
    return {"root": str(root), "errors": errors}


def _summary(root: Path) -> Iterable[str]:
    threat = yaml.safe_load((root / THREAT_MODEL).read_text(encoding="utf-8")) or {}
    modes = yaml.safe_load((root / FAILURE_MODES).read_text(encoding="utf-8")) or {}
    statuses: dict[str, int] = {}
    for threat_doc in threat.get("threats") or []:
        statuses[threat_doc.get("status", "?")] = statuses.get(threat_doc.get("status", "?"), 0) + 1
    levels: dict[str, int] = {}
    for mode in modes.get("modes") or []:
        key = (mode.get("detection") or {}).get("level", "?")
        levels[key] = levels.get(key, 0) + 1
    yield f"threat model: {len(threat.get('threats') or [])} threats {statuses}"
    yield f"failure modes: {len(modes.get('modes') or [])} modes {levels}"


def main(argv: list[str]) -> int:
    root = REPO_ROOT
    if "--root" in argv:
        root = Path(argv[argv.index("--root") + 1]).resolve()
    try:
        result = validate(root)
    except (FileNotFoundError, yaml.YAMLError) as exc:
        print(f"FAILED: {exc}", file=sys.stderr)
        return 1
    for line in _summary(root):
        print(line)
    if result["errors"]:
        for error in result["errors"]:
            print(f"ERROR {error}")
        return 1
    print("architecture documents are consistent with the repository")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
