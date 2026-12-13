#!/usr/bin/env python3
"""Validate the operator runbooks added by HARD-010 / 10.6.

Runbooks are prose, which is exactly why they drift: a renamed flag, a deleted
script, an invented command or a quoted drill number can all survive review and
fail on the night someone needs the document. Every claim that can be checked
against the tree is checked here.

Checks (all fail closed):

  1. docs/runbooks/README.md lists every runbook file and nothing that is
     missing — a runbook nobody can find is not a runbook.
  2. Every runbook carries `hnb.runbook/v1` front matter with an id, a status
     from {draft, blocked, certified}, an owner and a scope.
  3. Every runbook has the operator sections: Preconditions, Abort conditions,
     Procedure, Verify, Evidence, Current limits.
  4. `blocked` requires named blockers; `certified` requires production-level
     evidence with a sha256 digest and a named approver. A status written by
     hand cannot promote itself.
  5. Every path the runbook cites (docs/, scripts/, deploy/, cmd/, pkg/) exists.
  6. Every `hnbctl <command>` is a registered top-level command, and every
     `--flag` used on an hnbctl line is defined by the CLI.
  7. Every runbook referenced by the failure-mode matrix exists and is indexed.
  8. Numbers on an RTO/RPO line must appear in one of the runbook's own
     evidence reports. Quoting a plausible number is how a lab drill becomes a
     fake production commitment.

If the validator cannot parse something it fails loudly instead of skipping.
"""

from __future__ import annotations

import re
import sys
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

RUNBOOK_DIR = "docs/runbooks"
INDEX = "docs/runbooks/README.md"
MATRIX = "docs/operations/failure-mode-matrix.yaml"
COMMANDS = "cmd/hnbctl/internal/cli/commands.go"
CLI_DIR = "cmd/hnbctl/internal/cli"

SCHEMA = "hnb.runbook/v1"
STATUSES = {"draft", "blocked", "certified", "legacy"}
# Ratchet: prose runbooks that predate the schema. The list may only shrink —
# a file here must exist and must still declare status legacy, and a new
# runbook cannot join it, so new documents must be structured.
LEGACY = {
    "alert-drill.md",
    "capacity-benchmark.md",
    "management-fleet-acceptance.md",
    "notification-delivery.md",
    "ops-alert-rules.md",
    "production-lifecycle.md",
    "slo-burnrate-alerts.md",
    "slo-capacity-certificate.md",
}
REQUIRED_SECTIONS = (
    "Preconditions",
    "Abort conditions",
    "Procedure",
    "Verify",
    "Evidence",
    "Current limits",
)
BUILTIN_FLAGS = {"help", "h"}
# Only first-party trees. A runbook may also mention URLs or shell globs, and
# those are not repository paths.
PATH_RE = re.compile(r"(?:docs|scripts|deploy|cmd|pkg|internal)/[\w./{}<>-]+\.(?:md|yaml|yml|sh|go|py|json)")
CMD_RE = re.compile(r"\bhnbctl\s+([a-z][a-z0-9-]*)")
FLAG_RE = re.compile(r"(?<![\w-])--([a-z][a-z0-9-]+)")
DIGEST_RE = re.compile(r"^sha256:[0-9a-f]{64}$")
# A measurement needs a time unit. Without one, identifiers such as PLC-002
# would be read as a duration and the gate would report noise.
MEASURED_RE = re.compile(r"\b\d{2,}(?:[.,]\d+)?\s*(?:ms|s|sec|secs|seconds|m|min|mins|minutes|h|hours)\b")


def _read(root: Path, rel: str) -> str:
    return (root / rel).read_text(encoding="utf-8")


def _front_matter(text: str) -> tuple[dict[str, Any] | None, str, str | None]:
    if not text.startswith("---\n"):
        return None, text, "missing YAML front matter (the file must start with ---)"
    end = text.find("\n---\n", 4)
    if end < 0:
        return None, text, "unterminated YAML front matter"
    raw, body = text[4:end], text[end + 5 :]
    try:
        meta = yaml.safe_load(raw)
    except yaml.YAMLError as exc:
        return None, body, f"invalid YAML front matter: {exc}"
    if not isinstance(meta, dict):
        return None, body, "front matter must be a mapping"
    return meta, body, None


def _sections(body: str) -> dict[str, str]:
    """Map `## Heading` to its content, stopping at the next heading."""
    found: dict[str, list[str]] = {}
    current: str | None = None
    for line in body.splitlines():
        if line.startswith("## "):
            current = line[3:].strip()
            found.setdefault(current, [])
        elif current is not None:
            found[current].append(line)
    return {key: "\n".join(value).strip() for key, value in found.items()}


def _index_entries(root: Path, errors: list[str]) -> set[str]:
    path = root / INDEX
    if not path.is_file():
        errors.append(f"{INDEX}: missing runbook index")
        return set()
    listed: set[str] = set()
    for line in path.read_text(encoding="utf-8").splitlines():
        match = re.match(r"^\|\s*`([a-z0-9-]+\.md)`\s*\|", line)
        if match:
            listed.add(match.group(1))
    return listed


def _cli_vocabulary(root: Path, errors: list[str]) -> tuple[set[str], set[str]]:
    commands_path = root / COMMANDS
    if not commands_path.is_file():
        errors.append(f"{COMMANDS}: missing, cannot validate hnbctl references")
        return set(), set()
    commands = set(re.findall(r'Name:\s+"([a-z][a-z0-9-]*)"', commands_path.read_text(encoding="utf-8")))
    flags: set[str] = set()
    cli_dir = root / CLI_DIR
    for path in sorted(cli_dir.glob("*.go")):
        if path.name.endswith("_test.go"):
            continue
        source = path.read_text(encoding="utf-8")
        flags.update(re.findall(r'Var\(&?\w+,\s*"([a-z0-9][a-z0-9-]*)"', source))
    if not commands or not flags:
        errors.append(f"{CLI_DIR}: could not extract commands or flags")
    return commands, flags | BUILTIN_FLAGS


def _evidence_reports(root: Path, meta: dict[str, Any]) -> list[str]:
    reports: list[str] = []
    for entry in meta.get("evidence") or []:
        if isinstance(entry, dict) and isinstance(entry.get("report"), str):
            reports.append(entry["report"])
    return reports


def _check_front_matter(root: Path, rel: str, meta: dict[str, Any], errors: list[str]) -> None:
    if meta.get("schemaVersion") != SCHEMA:
        errors.append(f"{rel}: schemaVersion must be {SCHEMA}, got {meta.get('schemaVersion')!r}")
    if not re.match(r"^RB-[A-Z0-9-]+$", str(meta.get("id") or "")):
        errors.append(f"{rel}: id must look like RB-<AREA>-<NNN>")
    if not meta.get("title"):
        errors.append(f"{rel}: title is required")
    status = meta.get("status")
    if status not in STATUSES:
        errors.append(f"{rel}: status must be one of {sorted(STATUSES)}, got {status!r}")
    if not meta.get("owner"):
        errors.append(f"{rel}: owner is required")
    if not meta.get("scope"):
        errors.append(f"{rel}: scope is required")
    if status == "legacy":
        return

    evidence = meta.get("evidence") or []
    if not isinstance(evidence, list) or not evidence:
        errors.append(f"{rel}: evidence must list at least one report")
        evidence = []
    production = 0
    for entry in evidence:
        if not isinstance(entry, dict):
            errors.append(f"{rel}: evidence entries must be mappings")
            continue
        report = entry.get("report")
        if not isinstance(report, str) or not report:
            errors.append(f"{rel}: evidence entry without a report path")
            continue
        if not (root / report).is_file():
            errors.append(f"{rel}: evidence report does not exist: {report}")
        if entry.get("level") not in {"lab", "functional", "production"}:
            errors.append(f"{rel}: evidence {report}: level must be lab|functional|production")
        if entry.get("level") == "production":
            production += 1
            digest = entry.get("digest")
            if not isinstance(digest, str) or not DIGEST_RE.match(digest):
                errors.append(f"{rel}: production evidence {report} needs a sha256 digest")

    if status == "blocked" and not meta.get("blockers"):
        errors.append(f"{rel}: status blocked requires named blockers")
    if status == "certified":
        if not production:
            errors.append(f"{rel}: status certified requires production-level evidence")
        if not meta.get("approvedBy"):
            errors.append(f"{rel}: status certified requires a named approver")


def _check_sections(rel: str, body: str, errors: list[str]) -> None:
    sections = _sections(body)
    for heading in REQUIRED_SECTIONS:
        if heading not in sections:
            errors.append(f"{rel}: missing '## {heading}' section")
        elif heading == "Current limits" and not sections[heading]:
            errors.append(f"{rel}: '## {heading}' is empty; say what is not supported")


def _check_paths(root: Path, rel: str, body: str, errors: list[str]) -> None:
    for candidate in sorted(set(PATH_RE.findall(body))):
        # Placeholders such as cmd/<mod>/... are documentation shapes, not paths.
        if "<" in candidate or ">" in candidate or "{" in candidate:
            continue
        if not (root / candidate).exists():
            errors.append(f"{rel}: cited path does not exist: {candidate}")


def _check_cli(rel: str, body: str, commands: set[str], flags: set[str], errors: list[str]) -> None:
    for line in body.splitlines():
        if "hnbctl" not in line:
            continue
        stripped = line.strip().lstrip("$").strip()
        # Commands are checked where the runbook presents them as invocations:
        # a line that starts with hnbctl, or a backticked `hnbctl ...` span.
        # Plain prose that merely says "hnbctl" is not an invocation.
        invocations = CMD_RE.findall(stripped) if stripped.startswith("hnbctl ") else []
        invocations += re.findall(r"`hnbctl\s+([a-z][a-z0-9-]*)", line)
        for command in invocations:
            if command not in commands:
                errors.append(f"{rel}: hnbctl command is not registered: {command!r}")
        if not stripped.startswith("hnbctl "):
            continue
        for flag in FLAG_RE.findall(stripped):
            if flag not in flags:
                errors.append(f"{rel}: hnbctl flag is not defined by the CLI: --{flag}")


def _check_measured_numbers(root: Path, rel: str, body: str, meta: dict[str, Any], errors: list[str]) -> None:
    reports = _evidence_reports(root, meta)
    if not reports:
        return
    corpus = "\n".join(
        (root / report).read_text(encoding="utf-8") for report in reports if (root / report).is_file()
    )
    for line in body.splitlines():
        if not re.search(r"\bRTO\b|\bRPO\b", line):
            continue
        for token in MEASURED_RE.findall(line):
            number = re.match(r"\d{2,}(?:[.,]\d+)?", token).group(0)
            if number not in corpus:
                errors.append(
                    f"{rel}: RTO/RPO measurement {token!r} does not appear in any cited evidence report"
                )


def _check_matrix(root: Path, index: set[str], errors: list[str]) -> int:
    path = root / MATRIX
    if not path.is_file():
        errors.append(f"{MATRIX}: missing")
        return 0
    try:
        doc = yaml.safe_load(path.read_text(encoding="utf-8"))
    except yaml.YAMLError as exc:
        errors.append(f"{MATRIX}: invalid YAML: {exc}")
        return 0
    modes = (doc or {}).get("modes")
    if not isinstance(modes, list) or not modes:
        errors.append(f"{MATRIX}: no modes parsed")
        return 0
    checked = 0
    for mode in modes:
        runbook = ((mode or {}).get("recovery") or {}).get("runbook")
        if not isinstance(runbook, str) or not runbook:
            errors.append(f"{MATRIX}: {mode.get('id')} has no recovery.runbook")
            continue
        checked += 1
        if not (root / runbook).is_file():
            errors.append(f"{MATRIX}: {mode.get('id')} points at a missing runbook: {runbook}")
            continue
        name = Path(runbook).name
        if name not in index:
            errors.append(f"{MATRIX}: {mode.get('id')} runbook {name} is not listed in {INDEX}")
    return checked


def validate(root: Path = REPO_ROOT) -> dict[str, Any]:
    errors: list[str] = []
    index = _index_entries(root, errors)
    commands, flags = _cli_vocabulary(root, errors)

    runbook_dir = root / RUNBOOK_DIR
    if not runbook_dir.is_dir():
        errors.append(f"{RUNBOOK_DIR}: missing directory")
        files: list[Path] = []
    else:
        files = sorted(path for path in runbook_dir.glob("*.md") if path.name != "README.md")

    for name in sorted(index):
        if not (runbook_dir / name).is_file():
            errors.append(f"{INDEX}: lists {name} but the file does not exist")
    for path in files:
        if path.name not in index:
            errors.append(f"{INDEX}: does not list {path.name}")

    statuses: dict[str, int] = {}
    seen_legacy: set[str] = set()
    for path in files:
        rel = f"{RUNBOOK_DIR}/{path.name}"
        text = path.read_text(encoding="utf-8")
        meta, body, problem = _front_matter(text)
        if problem is not None:
            errors.append(f"{rel}: {problem}")
            continue
        assert meta is not None
        status = str(meta.get("status"))
        statuses[status] = statuses.get(status, 0) + 1
        _check_front_matter(root, rel, meta, errors)
        if status == "legacy":
            seen_legacy.add(path.name)
            if path.name not in LEGACY:
                errors.append(
                    f"{rel}: status legacy is frozen; new runbooks must use draft/blocked/certified"
                )
        else:
            _check_sections(rel, body, errors)
        _check_paths(root, rel, body, errors)
        _check_cli(rel, body, commands, flags, errors)
        _check_measured_numbers(root, rel, body, meta, errors)

    for name in sorted(LEGACY - seen_legacy):
        if (runbook_dir / name).is_file():
            errors.append(
                f"{RUNBOOK_DIR}/{name}: listed as legacy prose but no longer declares status legacy "
                "(convert it and remove the ratchet entry)"
            )

    modes = _check_matrix(root, index, errors)
    return {
        "errors": errors,
        "runbooks": len(files),
        "statuses": statuses,
        "matrix_modes": modes,
    }


def main(argv: list[str]) -> int:
    root = REPO_ROOT
    if "--root" in argv:
        root = Path(argv[argv.index("--root") + 1]).resolve()
    try:
        result = validate(root)
    except (FileNotFoundError, yaml.YAMLError) as exc:
        print(f"FAILED: {exc}", file=sys.stderr)
        return 1
    counts = ", ".join(f"{key}:{value}" for key, value in sorted(result["statuses"].items()))
    print(f"runbooks: {result['runbooks']} ({counts or 'none'})")
    print(f"failure-mode runbook refs checked: {result['matrix_modes']}")
    if result["errors"]:
        for error in result["errors"]:
            print(f"ERROR {error}")
        return 1
    print("runbooks are consistent with the repository")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
