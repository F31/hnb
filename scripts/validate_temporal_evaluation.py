#!/usr/bin/env python3
"""Fail-closed binding of HARD-008 Temporal/Cadence evaluation (task 8.6).

The decision record is a DECISION, not a benchmark: thresholds must equal the
existing performance budgets, the outcome must stay do-not-adopt /
not-triggered while no production capacity envelope exists, and any claim of
an adopted engine, a triggered evaluation or a measured breach is rejected.
The gate reads docs and the benchmark budget source; it never runs Temporal,
Cadence or a load test.

Run: python3 scripts/validate_temporal_evaluation.py [--root DIR] [--json]
"""
from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

import yaml

REPO_ROOT = Path(__file__).resolve().parent.parent

CONTRACT = "docs/operations/temporal-cadence-evaluation.yaml"
DOC = "docs/operations/temporal-cadence-evaluation.md"
DOC_INDEX = "docs/README.md"
DESIGN = "openspec/changes/production-platform-hardening/design.md"
TASKS = "openspec/changes/production-platform-hardening/tasks.md"
REGISTER = "docs/acceptance/production-readiness-register.yaml"
ENVELOPE = "docs/acceptance/capacity-envelope-template.md"
SLOS = "deploy/monitoring/hnb-slos.yaml"
BUDGET_SOURCE = "scripts/capacity_benchmark.py"

TASK_LINE = "- [ ] 8.6 (HARD-008) Evaluate Temporal/Cadence only if thresholds are exceeded; record decision."


class GateFailure(Exception):
    pass


def read(root: Path, rel: str) -> str:
    p = root / rel
    if not p.is_file():
        raise FileNotFoundError(rel)
    return p.read_text(encoding="utf-8")


def load_yaml(root: Path, rel: str) -> dict[str, Any]:
    doc = yaml.safe_load(read(root, rel))
    if not isinstance(doc, dict):
        raise GateFailure(f"{rel}: expected a YAML mapping")
    return doc


def evaluate(root: Path) -> dict[str, Any]:
    checks: list[dict[str, Any]] = []

    def check(code: str, ok: bool, detail: str) -> None:
        checks.append({"code": code, "status": "pass" if ok else "fail", "detail": detail})

    try:
        contract = load_yaml(root, CONTRACT)
    except (FileNotFoundError, GateFailure, yaml.YAMLError) as exc:
        check("TEMPORAL_CONTRACT_SCHEMA", False, str(exc))
        return {"coherent": False, "checks": checks, "checkCount": len(checks),
                "failures": ["TEMPORAL_CONTRACT_SCHEMA"]}

    decision = contract.get("decision") or {}
    baseline = contract.get("currentBaseline") or {}
    thresholds = contract.get("thresholds") or {}
    concurrency = thresholds.get("concurrency") or {}
    duration = thresholds.get("duration") or {}
    evaluation = contract.get("evaluation") or {}
    production = contract.get("production") or {}

    schema_ok = (
        contract.get("schemaVersion") == "hnb.workflow-engine-evaluation/v1"
        and contract.get("task") == "HARD-008/8.6"
        and contract.get("status") == "decision-recorded-not-triggered"
    )
    check("TEMPORAL_CONTRACT_SCHEMA", schema_ok,
          "contract pins schema id, HARD-008/8.6 task and decision-recorded-not-triggered status")

    decision_ok = (
        decision.get("outcome") == "do-not-adopt"
        and decision.get("operationEngineReplaced") is False
        and decision.get("temporalCadenceDependencyAdded") is False
        and decision.get("prototypeBuilt") is False
        and decision.get("triggered") is False
        and decision.get("triggerReason") == "no-published-capacity-envelope"
        and evaluation.get("status") == "not-triggered"
        and evaluation.get("evaluatedEngines") == []
        and evaluation.get("adopted") is False
        and evaluation.get("benchmarkCompared") is False
        and evaluation.get("migrationPlanExists") is False
    )
    check("TEMPORAL_DECISION_NOT_TRIGGERED", decision_ok,
          "decision is do-not-adopt/not-triggered with no engine, prototype, benchmark or migration plan")

    baseline_ok = (
        baseline.get("operationEnginePreserved") is True
        and baseline.get("envelopePublished") is False
        and baseline.get("backlogDrillApproved") is False
        and baseline.get("compensationMechanismExists") is True
        and baseline.get("compensationReviewed") is False
        and baseline.get("envelopeDoc") == ENVELOPE
        and production.get("authorized") is False
        and production.get("evidenceClass") == "decision-record-only"
        and production.get("liveTemporalTested") is False
        and production.get("liveCadenceTested") is False
        and production.get("capacityEnvelopePublished") is False
    )
    check("TEMPORAL_BASELINE_AND_PRODUCTION_BOUNDARY", baseline_ok,
          "baseline keeps the Operation Engine, unpublished envelope and non-production evidence class")

    # Threshold parity with the real budget sources, not invented numbers.
    budget_src = read(root, BUDGET_SOURCE)
    slos = read(root, SLOS)
    parity_ok = (
        thresholds.get("measurementRequirement") == "production-evidence"
        and thresholds.get("evidenceGradesAccepted") == ["PRODUCTION_EVIDENCE"]
        and concurrency.get("scopeTargets") == 1000
        and concurrency.get("scopeOperations") == 10000
        and concurrency.get("submissionConcurrency") == 100
        and concurrency.get("submitP95MsBudget") == 500
        and concurrency.get("listOperationsP95MsBudget") == 200
        and concurrency.get("throughputSubmitRpsBudget") == 100
        and concurrency.get("source") == "docs/performance-budgets.md"
        and duration.get("operationStepP95SecondsBudget") == 30
        and duration.get("backlogRecoveryWindowSeconds") == [300, 600]
        and (thresholds.get("compensationComplexity") or {}).get("measuredSteps") is None
        and (thresholds.get("compensationComplexity") or {}).get("reviewStatus") == "not-reviewed"
        and '"p95MsLessThan": 500,' in budget_src
        and '"p95MsLessThan": 200,' in budget_src
        and '"throughputRpsGreaterThan": 100,' in budget_src
        and '"operationStepSecondsLessThan": 30,' in budget_src
        and "thresholdSeconds: 30\n" in slos
    )
    check("TEMPORAL_THRESHOLD_BUDGET_PARITY", parity_ok,
          "thresholds equal capacity_benchmark BUDGETS and provider-latency SLO; compensation stays unmeasured")

    evidence_ok = all(
        item in (thresholds.get("rejectedEvidence") or [])
        for item in ["lab", "functional", "MEASURED-only", "NOT_RUN", "INVALID", "unknown-signal"]
    )
    reevaluation = evaluation.get("reevaluationRequiredWhen") or []
    evidence_ok = evidence_ok and len(reevaluation) == 3
    check("TEMPORAL_EVIDENCE_GRADING_CLOSED", evidence_ok,
          "only PRODUCTION_EVIDENCE can trigger; lab/NOT_RUN/Unknown rejected; three re-evaluation conditions")

    try:
        doc = read(root, DOC)
        doc_index = read(root, DOC_INDEX)
        design = read(root, DESIGN)
    except FileNotFoundError as exc:
        check("TEMPORAL_DOC_AND_DESIGN_BOUND", False, str(exc))
        failed = [c["code"] for c in checks if c["status"] == "fail"]
        return {"coherent": False, "checks": checks, "checkCount": len(checks), "failures": failed}

    doc_markers = [
        "decision-recorded-not-triggered",
        "do-not-adopt",
        "no-published-capacity-envelope",
        "PRODUCTION_EVIDENCE",
        "500ms",
        "300–600s",
        "不采用 Temporal/Cadence",
    ]
    missing_doc = [m for m in doc_markers if m not in doc]
    docs_ok = (
        not missing_doc
        and "operations/temporal-cadence-evaluation.md" in doc_index
        and "docs/operations/temporal-cadence-evaluation.yaml" in design
        and "decision-recorded-not-triggered" in design
        and (contract.get("bindings") or {}).get("design") == DESIGN
        and (contract.get("bindings") or {}).get("doc") == DOC
        and (contract.get("bindings") or {}).get("docIndex") == DOC_INDEX
    )
    check("TEMPORAL_DOC_AND_DESIGN_BOUND", docs_ok,
          "doc, index and design Open Question 6 link to the decision record"
          if docs_ok else f"missing_doc={missing_doc}")

    envelope_text = read(root, ENVELOPE)
    envelope_ok = "Status: NOT PUBLISHED" in envelope_text
    check("TEMPORAL_ENVELOPE_STILL_UNPUBLISHED", envelope_ok,
          "capacity envelope remains NOT PUBLISHED, so the not-triggered decision is honest")

    tasks_text = read(root, TASKS)
    register = load_yaml(root, REGISTER)
    hard008 = next((g for g in register.get("gates") or []
                    if isinstance(g, dict) and g.get("id") == "HARD-008"), None)
    blocker_text = " ".join(hard008.get("blockers") or []) if hard008 else ""
    boundary_ok = (
        register.get("productionAuthorized") is False
        and hard008 is not None and hard008.get("status") == "blocked"
        and TASK_LINE in tasks_text
        and "decision-recorded-not-triggered" in tasks_text
        and "8.6 Temporal/Cadence evaluation is a decision record only" in blocker_text
        and "do-not-adopt" in blocker_text
    )
    check("TEMPORAL_TASK_AND_REGISTER_BOUNDARY", boundary_ok,
          "task 8.6 stays open; HARD-008 blocked with the decision-record-only blocker")

    failed = [c for c in checks if c["status"] == "fail"]
    return {
        "coherent": not failed,
        "checks": checks,
        "checkCount": len(checks),
        "failures": [c["code"] for c in failed],
    }


def main(argv: list[str] | None = None) -> int:
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", type=Path, default=REPO_ROOT)
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args(argv)

    try:
        result = evaluate(args.root.resolve())
    except Exception as exc:  # fail closed
        result = {"coherent": False, "checks": [], "checkCount": 0,
                  "failures": [f"ERROR:{type(exc).__name__}:{exc}"]}

    if args.json:
        print(json.dumps(result, ensure_ascii=False, indent=2))
    else:
        for c in result["checks"]:
            mark = "PASS" if c["status"] == "pass" else "FAIL"
            print(f"[{mark}] {c['code']}: {c['detail']}")
        if result["failures"]:
            print("FAILED: " + ", ".join(result["failures"]))
        print(f"coherent={result['coherent']} checks={result['checkCount']}")
    return 0 if result["coherent"] else 1


if __name__ == "__main__":
    sys.exit(main())
