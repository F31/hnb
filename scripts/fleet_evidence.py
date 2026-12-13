"""Static gate for HARD-009 / 9.6 management-fleet and Nano/Edge acceptance evidence.

This module never contacts a cluster, PostgreSQL, NATS or Karmada. It grades an
operator-supplied evidence register for internal consistency and honesty. A
record is counted only when it is production evidence for the profile it claims,
approved, release-pinned, backed by an existing report and an artifact digest,
and when every assertion it covers names a runtime proof method.

A passing gate means the register is coherent, NOT that a management cluster was
installed, a fleet failed over, an edge node ran offline or a real Karmada was
exercised. `status: blocked` with empty evidence lists is the current, correct
state; the chart gates and hnbctl shape tests prove the manifest boundary only
and are rejected here as proof.
"""
from __future__ import annotations

import argparse
import hashlib
import re
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

import yaml

DOCUMENT_SCHEMA = "hnb.profile-evidence/v1"
REQUIREMENT_ID = "HARD-009"
LEVELS = {"lab", "functional", "production"}
# Runtime proof only. `render` and `unit` are deliberately absent: chart gates,
# overlay renders and hnbctl shape tests prove the manifest set, not behaviour.
PROOF_METHODS = {"live-drill", "live-scan", "measured", "upstream-run"}
GATE_STATUSES = {"blocked", "certified"}
DOCUMENT_STATUSES = {"blocked", "accepted"}
CLAIMS = {"none", "certified"}
DIGEST_RE = re.compile(r"^[0-9a-f]{64}$")
REVIEWED_KEYS = {
    "requirementId",
    "profile",
    "level",
    "functionalTest",
    "productionAuthorized",
    "approvedBy",
    "approvedAt",
    "releaseLockDigest",
    "targetUid",
    "startedAt",
    "finishedAt",
    "result",
    "reportPath",
    "artifactDigests",
    "assertions",
}


class DocumentInvalid(ValueError):
    """The register itself is malformed; nothing in it can be graded."""


def repo_root(here: Path | None = None) -> Path:
    base = (here or Path(__file__).resolve().parent).resolve()
    for candidate in (base, *base.parents):
        if (candidate / "openspec").is_dir() and (candidate / "deploy").is_dir():
            return candidate
    raise RuntimeError(f"repository root not found from {base}")


def load_document(path: Path) -> dict[str, Any]:
    doc = yaml.safe_load(path.read_text(encoding="utf-8"))
    if not isinstance(doc, dict):
        raise DocumentInvalid(f"expected a mapping in {path}")
    return doc


def parse_time(value: Any, field: str) -> datetime:
    if not isinstance(value, str) or not value.strip():
        raise ValueError(f"{field} is missing")
    parsed = datetime.fromisoformat(value.strip().replace("Z", "+00:00"))
    if parsed.tzinfo is None:
        raise ValueError(f"{field} must carry a timezone: {value}")
    return parsed.astimezone(timezone.utc)


def digest_of(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def validate_document(doc: dict[str, Any]) -> dict[str, dict[str, Any]]:
    """Schema check. Returns the profiles map or raises DocumentInvalid."""
    if doc.get("schemaVersion") != DOCUMENT_SCHEMA:
        raise DocumentInvalid(
            f"schemaVersion must be {DOCUMENT_SCHEMA}, got {doc.get('schemaVersion')!r}"
        )
    if doc.get("requirementId") != REQUIREMENT_ID:
        raise DocumentInvalid(
            f"requirementId must be {REQUIREMENT_ID}, got {doc.get('requirementId')!r}"
        )
    if doc.get("status") not in DOCUMENT_STATUSES:
        raise DocumentInvalid(f"status must be one of {sorted(DOCUMENT_STATUSES)}")
    if doc.get("certificationClaim") not in CLAIMS:
        raise DocumentInvalid(f"certificationClaim must be one of {sorted(CLAIMS)}")
    if doc.get("hnbctlEvidenceGateStatus") not in GATE_STATUSES:
        raise DocumentInvalid(
            f"hnbctlEvidenceGateStatus must be one of {sorted(GATE_STATUSES)}"
        )

    profiles = doc.get("profiles")
    if not isinstance(profiles, dict) or not profiles:
        raise DocumentInvalid("profiles must be a non-empty mapping")
    for name, spec in profiles.items():
        if not isinstance(spec, dict):
            raise DocumentInvalid(f"profile {name} must be a mapping")
        required = spec.get("requiredAssertions")
        if not isinstance(required, list) or not required:
            raise DocumentInvalid(f"profile {name} needs a non-empty requiredAssertions list")
        if any(not isinstance(item, str) or not item for item in required):
            raise DocumentInvalid(f"profile {name} has a non-string assertion id")
        if len(set(required)) != len(required):
            raise DocumentInvalid(f"profile {name} repeats an assertion id")
        if not isinstance(spec.get("evidence"), list):
            raise DocumentInvalid(f"profile {name} evidence must be a list")
    return profiles


def _evidence_assertions(
    item: Any, required: list[str], profile: str, root: Path
) -> tuple[set[str], list[str]]:
    """Collect proven assertions from one record, or explain why it counts for none."""
    problems: list[str] = []
    if not isinstance(item, dict):
        return set(), ["EVIDENCE_MALFORMED: record is not a mapping"]

    missing_fields = sorted(REVIEWED_KEYS - set(item))
    if missing_fields:
        problems.append(f"EVIDENCE_MALFORMED: missing fields {missing_fields}")
        return set(), problems

    if item.get("profile") != profile:
        problems.append(
            f"EVIDENCE_PROFILE_MISMATCH: record claims {item.get('profile')!r} "
            f"but is filed under {profile!r}"
        )
    if item.get("requirementId") != REQUIREMENT_ID:
        problems.append(
            f"EVIDENCE_WRONG_REQUIREMENT: {item.get('requirementId')!r} != {REQUIREMENT_ID}"
        )
    if item.get("level") not in LEVELS:
        problems.append(f"EVIDENCE_MALFORMED: unknown level {item.get('level')!r}")
    elif item["level"] != "production":
        problems.append(
            f"EVIDENCE_NOT_PRODUCTION: level={item['level']!r}; only production evidence counts"
        )
    if item.get("functionalTest") is not False:
        problems.append(
            f"EVIDENCE_FUNCTIONAL_TEST: functionalTest={item.get('functionalTest')!r} must be false"
        )
    if item.get("productionAuthorized") is not True:
        problems.append(
            "EVIDENCE_NOT_AUTHORIZED: productionAuthorized must be true"
        )
    if not str(item.get("approvedBy") or "").strip():
        problems.append("EVIDENCE_APPROVAL_MISSING: approvedBy is empty")
    if item.get("result") != "passed":
        problems.append(f"EVIDENCE_NOT_PASSED: result={item.get('result')!r}")

    digest = str(item.get("releaseLockDigest") or "")
    if not DIGEST_RE.match(digest):
        problems.append("EVIDENCE_RELEASE_UNPINNED: releaseLockDigest is not a sha256")
    if not str(item.get("targetUid") or "").strip():
        problems.append("EVIDENCE_TARGET_MISSING: targetUid is empty")

    started = finished = None
    for field in ("startedAt", "finishedAt", "approvedAt"):
        try:
            parsed = parse_time(item.get(field), field)
        except (ValueError, TypeError) as exc:
            problems.append(f"EVIDENCE_TIME_INVALID: {exc}")
            continue
        if field == "startedAt":
            started = parsed
        elif field == "finishedAt":
            finished = parsed
    if started and finished and finished < started:
        problems.append("EVIDENCE_TIME_INVALID: finishedAt precedes startedAt")
    if item.get("expiresAt") is not None:
        try:
            if parse_time(item["expiresAt"], "expiresAt") < datetime.now(timezone.utc):
                problems.append("EVIDENCE_EXPIRED: expiresAt is in the past")
        except (ValueError, TypeError) as exc:
            problems.append(f"EVIDENCE_TIME_INVALID: {exc}")

    digests = item.get("artifactDigests")
    if isinstance(digests, dict):
        values = list(digests.values())
    elif isinstance(digests, list):
        values = digests
    else:
        values = []
    if not values or any(not isinstance(v, str) or not DIGEST_RE.match(v) for v in values):
        problems.append(
            "EVIDENCE_NO_ARTIFACT_DIGEST: artifactDigests must hold sha256 hex strings"
        )

    report_path = str(item.get("reportPath") or "").strip()
    if not report_path:
        problems.append("EVIDENCE_REPORT_MISSING: reportPath is empty")
    elif "template" in Path(report_path).name.lower():
        problems.append(
            f"EVIDENCE_REPORT_MISSING: {report_path!r} is a template, not a run report"
        )
    elif not (root / report_path).is_file():
        problems.append(f"EVIDENCE_REPORT_MISSING: {report_path!r} does not exist")

    proven: set[str] = set()
    assertions = item.get("assertions")
    if not isinstance(assertions, list) or not assertions:
        problems.append("ASSERTIONS_INCOMPLETE: record covers no assertion")
        assertions = []
    for entry in assertions:
        if not isinstance(entry, dict):
            problems.append(
                "EVIDENCE_ASSERTION_UNPROVEN: assertion entries need {id, method}"
            )
            continue
        assertion_id = entry.get("id")
        method = entry.get("method")
        if assertion_id not in required:
            problems.append(
                f"EVIDENCE_UNKNOWN_ASSERTION: {assertion_id!r} is not required by {profile}"
            )
            continue
        if method not in PROOF_METHODS:
            problems.append(
                f"EVIDENCE_STATIC_PROOF_ONLY: {assertion_id!r} proven by {method!r}; "
                f"allowed methods are {sorted(PROOF_METHODS)}"
            )
            continue
        proven.add(assertion_id)

    if problems:
        # A record with any defect counts for nothing. Partial credit would let a
        # lab run with one honest assertion cover the profile it failed.
        return set(), problems
    return proven, problems


def evaluate(
    doc: dict[str, Any], root: Path, now: datetime | None = None
) -> dict[str, Any]:
    """Grade the register. A blocked result is a first-class, honest outcome."""
    profiles = validate_document(doc)
    result: dict[str, Any] = {"profiles": {}, "reasons": [], "status": "blocked"}

    for name, spec in profiles.items():
        required = list(spec["requiredAssertions"])
        covered: set[str] = set()
        reasons: list[str] = []
        records = spec.get("evidence") or []
        if not records:
            reasons.append(f"EVIDENCE_MISSING: {name} has no evidence records")
        for index, item in enumerate(records):
            proven, problems = _evidence_assertions(item, required, name, root)
            if problems:
                reasons.extend(f"record[{index}]: {problem}" for problem in problems)
            covered |= proven
        missing = [a for a in required if a not in covered]
        if missing:
            reasons.append(f"ASSERTIONS_INCOMPLETE: {name} is missing {missing}")
        status = "accepted" if not missing and not reasons else "blocked"
        result["profiles"][name] = {
            "status": status,
            "required": required,
            "covered": sorted(covered),
            "missing": missing,
            "reasons": reasons,
        }
        result["reasons"].extend(f"{name}: {reason}" for reason in reasons)

    computed = (
        "accepted"
        if all(p["status"] == "accepted" for p in result["profiles"].values())
        else "blocked"
    )

    # The register must not outrun the CLI or itself. hnbctl still blocks both
    # profiles, so an `accepted` here would be a claim no installer honours.
    gate = doc.get("hnbctlEvidenceGateStatus")
    if computed == "accepted":
        drift = False
        if gate != "certified":
            result["reasons"].append(
                "GATE_DRIFT: register is accepted but hnbctlEvidenceGateStatus is "
                f"{gate!r}; hnbctl would still refuse the install"
            )
            drift = True
        if doc.get("status") != "accepted":
            result["reasons"].append(
                f"GATE_DRIFT: status is {doc.get('status')!r} while the evidence is accepted"
            )
            drift = True
        if doc.get("certificationClaim") != "certified":
            result["reasons"].append(
                f"GATE_DRIFT: certificationClaim is {doc.get('certificationClaim')!r} "
                "while the evidence is accepted"
            )
            drift = True
        if drift:
            # Fail closed: an inconsistent register is not a pass, even when the
            # evidence records themselves look complete.
            computed = "blocked"
    else:
        if doc.get("status") == "accepted":
            result["reasons"].append(
                "FALSE_CERTIFICATION_CLAIM: status says accepted but assertions are missing"
            )
        if doc.get("certificationClaim") == "certified":
            result["reasons"].append(
                "FALSE_CERTIFICATION_CLAIM: certificationClaim says certified without evidence"
            )
        if gate == "certified":
            result["reasons"].append(
                "GATE_DRIFT: hnbctlEvidenceGateStatus says certified while evidence is missing"
            )
    result["status"] = computed
    result["document"] = str(
        root / "docs" / "acceptance" / "management-fleet-nano-evidence.yaml"
    )
    return result


def render(result: dict[str, Any], doc: dict[str, Any]) -> str:
    lines = [
        "# HARD-009 profile acceptance gate",
        "",
        f"Register: `{result['document']}`",
        f"Requirement: `{doc.get('requirementId')}`",
        f"**Status: {result['status'].upper()}**",
        "",
        "A `BLOCKED` result is not a failure of the code. It records that no",
        "production run exists for the assertions below; the chart gates and",
        "hnbctl shape tests prove the manifest boundary only.",
        "",
        "| Profile | Status | Covered / required | Missing assertions |",
        "| --- | --- | --- | --- |",
    ]
    for name, profile in result["profiles"].items():
        missing = ", ".join(f"`{a}`" for a in profile["missing"]) or "—"
        lines.append(
            f"| {name} | {profile['status']} | "
            f"{len(profile['covered'])} / {len(profile['required'])} | {missing} |"
        )
    if result["reasons"]:
        lines += ["", "## Reasons", ""]
        lines += [f"- {reason}" for reason in result["reasons"]]
    lines += [""]
    if result["status"] == "accepted":
        lines.append(
            "PASS: every assertion is covered by approved production evidence and the "
            "register agrees with hnbctl."
        )
    else:
        lines.append(
            "NOT A PASS: this is a static register check. Acceptance requires a real "
            "management-cluster install, fleet failover, live target scan, real Karmada "
            "run and a real edge-node exercise, each attached as production evidence."
        )
    return "\n".join(lines) + "\n"


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Validate HARD-009 profile acceptance evidence"
    )
    parser.add_argument(
        "--document",
        type=Path,
        default=repo_root() / "docs" / "acceptance" / "management-fleet-nano-evidence.yaml",
    )
    parser.add_argument("--report", type=Path, help="write a markdown gate report")
    parser.add_argument(
        "--require-accepted",
        action="store_true",
        help="exit non-zero unless every profile is accepted",
    )
    args = parser.parse_args(argv)

    root = repo_root()
    try:
        doc = load_document(args.document)
        result = evaluate(doc, root)
    except (DocumentInvalid, OSError) as exc:
        print(f"INVALID: {exc}")
        return 2

    result["document"] = str(args.document)
    report = render(result, doc)
    if args.report:
        args.report.write_text(report, encoding="utf-8")
    print(report, end="")
    if result["status"] == "accepted":
        return 0
    return 1 if args.require_accepted else 0


if __name__ == "__main__":
    raise SystemExit(main())
