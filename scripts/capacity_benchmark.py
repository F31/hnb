"""HARD-008 capacity benchmark harness (8.1) and instrumentation (8.2).

The generator and the offline statistics are pure Python. The HTTP runner only
talks to a base URL the operator passes explicitly; there are no default
endpoints, credentials or target systems. Missing instrumentation is recorded as
`not_configured`, and query failures as `query_error` — never as zero/healthy.

A report produced here is *measured data*, not a published capacity envelope.
Promoting it to production evidence still requires the same release facts,
environment grading and G0.5 sign-off described in docs/acceptance.
"""
from __future__ import annotations

import argparse
import concurrent.futures
import hashlib
import json
import math
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path
from typing import Any, Callable

WORKLOAD_SCHEMA = "hnb.benchmark-workload/v1"
METRICS_SCHEMA = "hnb.benchmark-metrics/v1"
REPORT_SCHEMA = "hnb.benchmark-report/v1"
MAX_CONCURRENCY = 100

# From docs/performance-budgets.md. These are budgets to compare against,
# not claims that the current platform meets them.
BUDGETS = {
    "submit": {
        "p95MsLessThan": 500,
        "throughputRpsGreaterThan": 100,
        "source": "docs/performance-budgets.md#control-plane-api-latency-p95",
    },
    "listOperations": {
        "p95MsLessThan": 200,
        "throughputRpsGreaterThan": 500,
        "source": "docs/performance-budgets.md#control-plane-api-latency-p95",
    },
    "operationStepSecondsLessThan": 30,
}

PLACEHOLDER_RE = re.compile(r"\{\{(tenant_id|target_id|operation_id)\}\}")


def canonical_digest(value: Any) -> str:
    payload = json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False)
    return hashlib.sha256(payload.encode("utf-8")).hexdigest()


def generate_workload(seed: int = 20261212, targets: int = 1000, operations: int = 10000,
                      concurrency: int = MAX_CONCURRENCY, tenant_id: str = "") -> dict[str, Any]:
    if min(targets, operations, concurrency) <= 0:
        raise ValueError("targets, operations and concurrency must be positive")
    if operations % targets:
        raise ValueError("operations must divide evenly across targets for a reproducible dataset")
    target_rows = [
        {"id": f"bench-target-{index:04d}", "tenantId": tenant_id or "benchmark-tenant"}
        for index in range(1, targets + 1)
    ]
    operation_rows = []
    for index in range(1, operations + 1):
        target = target_rows[(index - 1) % targets]
        operation_rows.append({
            "id": f"bench-op-{index:08d}",
            "targetId": target["id"],
            "tenantId": target["tenantId"],
            "submitOrder": index,
        })
    return {
        "schemaVersion": WORKLOAD_SCHEMA,
        "seed": seed,
        "declared": {"targets": targets, "operations": operations, "concurrency": concurrency},
        "targets": target_rows,
        "operations": operation_rows,
    }


def validate_workload(doc: Any) -> list[str]:
    errors: list[str] = []
    if not isinstance(doc, dict) or doc.get("schemaVersion") != WORKLOAD_SCHEMA:
        return ["unsupported workload schemaVersion"]
    declared = doc.get("declared") or {}
    targets, operations, concurrency = (
        declared.get("targets"), declared.get("operations"), declared.get("concurrency")
    )
    if not all(isinstance(v, int) and v > 0 for v in (targets, operations, concurrency)):
        errors.append("declared targets/operations/concurrency must be positive integers")
        return errors
    if concurrency > MAX_CONCURRENCY:
        errors.append(f"concurrency exceeds the benchmark ceiling of {MAX_CONCURRENCY}")
    actual_targets, actual_ops = doc.get("targets"), doc.get("operations")
    if not isinstance(actual_targets, list) or not isinstance(actual_ops, list):
        errors.append("targets and operations must be lists")
        return errors
    if len(actual_targets) != targets or len(actual_ops) != operations:
        errors.append("declared counts do not match the generated rows")
    target_ids = [row.get("id") for row in actual_targets if isinstance(row, dict)]
    operation_ids = [row.get("id") for row in actual_ops if isinstance(row, dict)]
    if len(set(target_ids)) != len(target_ids):
        errors.append("target ids are not unique")
    if len(set(operation_ids)) != len(operation_ids):
        errors.append("operation ids are not unique")
    known_targets = set(target_ids)
    for row in actual_ops:
        if isinstance(row, dict) and row.get("targetId") not in known_targets:
            errors.append(f"operation {row.get('id')} references an unknown target")
            break
    if not (isinstance(doc.get("seed"), int)):
        errors.append("seed must be an integer")
    return errors


def validate_template(template: str) -> list[str]:
    errors: list[str] = []
    found = set(PLACEHOLDER_RE.findall(template))
    expected = {"tenant_id", "target_id", "operation_id"}
    if not expected.issubset(found):
        errors.append(f"payload template is missing placeholders: {sorted(expected - found)}")
    sample = PLACEHOLDER_RE.sub("sample", template)
    try:
        parsed = json.loads(sample)
    except json.JSONDecodeError as exc:
        errors.append(f"payload template is not valid JSON after substitution: {exc.msg}")
        return errors
    if not isinstance(parsed, dict):
        errors.append("payload template must render to a JSON object")
    return errors


def render_payload(template: str, tenant_id: str, target_id: str, operation_id: str) -> str:
    values = {"tenant_id": tenant_id, "target_id": target_id, "operation_id": operation_id}
    return PLACEHOLDER_RE.sub(lambda match: values[match.group(1)], template)


def percentile(values: list[float], fraction: float) -> float | None:
    """Nearest-rank percentile: rank = ceil(fraction * n), clamped to the sample."""
    if not values:
        return None
    ordered = sorted(values)
    rank = math.ceil(fraction * len(ordered))
    return ordered[max(0, min(len(ordered) - 1, rank - 1))]


def http_json(url: str, method: str, body: str | None = None, headers: dict[str, str] | None = None,
              timeout: float = 15.0) -> dict[str, Any]:
    """Small stdlib HTTP adapter. Returns status=None on transport failure."""
    request = urllib.request.Request(url, data=body.encode("utf-8") if body is not None else None,
                                     method=method, headers=headers or {})
    started = time.monotonic()
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            payload = response.read()
            status = response.status
            response_headers = {key.lower(): value for key, value in response.headers.items()}
    except urllib.error.HTTPError as exc:
        payload = exc.read()
        status = exc.code
        response_headers = {key.lower(): value for key, value in exc.headers.items()}
    except (urllib.error.URLError, TimeoutError, OSError) as exc:
        return {"status": None, "error": str(exc), "latencyMs": (time.monotonic() - started) * 1000,
                "headers": {}, "body": ""}
    return {
        "status": status,
        "error": "",
        "latencyMs": (time.monotonic() - started) * 1000,
        "headers": response_headers,
        "body": payload.decode("utf-8", errors="replace")[:8192],
    }


def summarize(results: list[dict[str, Any]], wall_seconds: float, phase: str) -> dict[str, Any]:
    count = len(results)
    latencies = [float(r["latencyMs"]) for r in results if r.get("latencyMs") is not None]
    successes = sum(1 for r in results if isinstance(r.get("status"), int) and 200 <= r["status"] < 300)
    errors = count - successes
    status_counts: dict[str, int] = {}
    for result in results:
        key = str(result.get("status", "transport_error"))
        status_counts[key] = status_counts.get(key, 0) + 1
    traces = [r.get("headers", {}).get("x-trace-id") or r.get("headers", {}).get("traceparent")
              for r in results]
    return {
        "phase": phase,
        "status": "measured" if count else "not_run",
        "requests": count,
        "successes": successes,
        "errors": errors,
        "errorRate": round(errors / count, 6) if count else None,
        "throughputRps": round(count / wall_seconds, 3) if wall_seconds > 0 and count else None,
        "wallSeconds": round(wall_seconds, 3),
        "latencyMs": {
            "p50": round(percentile(latencies, 0.50), 3) if latencies else None,
            "p95": round(percentile(latencies, 0.95), 3) if latencies else None,
            "p99": round(percentile(latencies, 0.99), 3) if latencies else None,
            "max": round(max(latencies), 3) if latencies else None,
            "method": "nearest-rank",
        },
        "statusCounts": status_counts,
        "traceIdsCaptured": sum(1 for trace in traces if trace),
    }


def run_submissions(workload: dict[str, Any], template: str, base_url: str, tenant_id: str,
                    token: str, concurrency: int, limit: int | None = None,
                    request_fn: Callable[..., dict[str, Any]] = http_json,
                    clock: Callable[[], float] = time.monotonic) -> dict[str, Any]:
    operations = workload["operations"] if limit is None else workload["operations"][:limit]
    if not operations:
        return summarize([], 0.0, "submit")
    url = base_url.rstrip("/") + "/api/v1/runtime-intents"
    headers = {
        "Content-Type": "application/json",
        "Authorization": "Bearer " + token,
        "X-Tenant-Id": tenant_id,
    }

    def submit(operation: dict[str, Any]) -> dict[str, Any]:
        body = render_payload(template, tenant_id, operation["targetId"], operation["id"])
        result = request_fn(url, "POST", body, headers)
        result["operationId"] = operation["id"]
        return result

    started = clock()
    with concurrent.futures.ThreadPoolExecutor(max_workers=concurrency) as pool:
        results = list(pool.map(submit, operations))
    wall = clock() - started
    return summarize(results, wall, "submit")


def run_list_probe(base_url: str, tenant_id: str, token: str, count: int,
                   concurrency: int, request_fn: Callable[..., dict[str, Any]] = http_json,
                   clock: Callable[[], float] = time.monotonic) -> dict[str, Any]:
    if count <= 0:
        return {"phase": "listOperations", "status": "not_configured"}
    url = base_url.rstrip("/") + "/api/v1/operations?limit=50"
    headers = {"Authorization": "Bearer " + token, "X-Tenant-Id": tenant_id}

    def fetch(_: int) -> dict[str, Any]:
        return request_fn(url, "GET", None, headers)

    started = clock()
    with concurrent.futures.ThreadPoolExecutor(max_workers=min(concurrency, count)) as pool:
        results = list(pool.map(fetch, range(count)))
    return summarize(results, clock() - started, "listOperations")


def collect_prometheus(queries: dict[str, str], prometheus_url: str | None,
                       http_get: Callable[[str, float], tuple[int, str]] | None = None,
                       timeout: float = 10.0) -> dict[str, Any]:
    """Query Prometheus through /api/v1/query; absent or bad data stays Unknown."""
    if not prometheus_url or not queries:
        return {"status": "not_configured", "signals": {}}
    fetch = http_get or _http_get
    signals: dict[str, Any] = {}
    for name, query in queries.items():
        url = prometheus_url.rstrip("/") + "/api/v1/query?" + urllib.parse.urlencode({"query": query})
        try:
            status, body = fetch(url, timeout)
            payload = json.loads(body)
        except (ValueError, OSError) as exc:
            signals[name] = {"status": "query_error", "error": str(exc), "value": None}
            continue
        if status != 200 or payload.get("status") != "success":
            signals[name] = {"status": "query_error", "value": None, "httpStatus": status}
            continue
        result = payload.get("data", {}).get("result") or []
        if not result:
            signals[name] = {"status": "no_data", "value": None}
            continue
        sample = result[0].get("value") or result[0].get("values", [None])[-1]
        value = sample[1] if isinstance(sample, list) and len(sample) >= 2 else None
        signals[name] = {"status": "ok" if value is not None else "no_data", "value": value}
    return {"status": "ok", "signals": signals}


def collect_pg(sql_file: str | None, dsn_env: str | None,
               run_sql: Callable[[str, str], tuple[int, str, str]] | None = None) -> dict[str, Any]:
    """Run an operator-supplied read-only SQL file through psql.

    The DSN value is never copied into the report; only its environment variable
    name is recorded. Use PGPASSWORD/.pgpass rather than embedding a password.
    """
    dsn = os.environ.get(dsn_env or "", "")
    if not sql_file or not dsn_env or not dsn:
        return {"status": "not_configured", "reason": "set --pg-dsn-env and --pg-sql-file"}
    query = Path(sql_file).read_text(encoding="utf-8")
    if not query.strip():
        return {"status": "not_configured", "reason": "SQL file is empty"}
    try:
        runner = run_sql or _run_psql
        code, stdout, stderr = runner(dsn, query)
    except OSError as exc:
        return {"status": "query_error", "error": str(exc)}
    if code != 0:
        return {"status": "query_error", "exitCode": code, "error": stderr.strip()[:2048]}
    rows = [line.split("|") for line in stdout.strip().splitlines() if line.strip()]
    return {"status": "ok", "dsnEnv": dsn_env, "sqlFile": sql_file, "rows": rows}


def collect_nats(monitor_url_env: str | None,
                 http_get: Callable[[str, float], tuple[int, str]] | None = None) -> dict[str, Any]:
    url = os.environ.get(monitor_url_env or "", "")
    if not monitor_url_env or not url:
        return {"status": "not_configured", "reason": "set --nats-url-env"}
    try:
        status, body = (http_get or _http_get)(url, 10.0)
    except OSError as exc:
        return {"status": "query_error", "error": str(exc)}
    if status != 200:
        return {"status": "query_error", "httpStatus": status}
    try:
        payload = json.loads(body)
    except ValueError:
        return {"status": "query_error", "error": "NATS endpoint did not return JSON"}
    return {"status": "ok", "urlEnv": monitor_url_env, "body": payload}


def _http_get(url: str, timeout: float) -> tuple[int, str]:
    with urllib.request.urlopen(url, timeout=timeout) as response:
        return response.status, response.read().decode("utf-8", errors="replace")


def _run_psql(dsn: str, query: str) -> tuple[int, str, str]:
    completed = subprocess.run(
        ["psql", "-X", "-q", "-t", "-A", "-F", "|", "-d", dsn, "-c", query],
        capture_output=True, text=True, check=False, timeout=60,
    )
    return completed.returncode, completed.stdout, completed.stderr






def build_report(workload: dict[str, Any], submission: dict[str, Any], listing: dict[str, Any],
                 instrumentation: dict[str, Any], environment: dict[str, Any],
                 status: str) -> dict[str, Any]:
    report = {
        "schemaVersion": REPORT_SCHEMA,
        "status": status,
        "workloadDigest": canonical_digest(workload),
        "declared": workload["declared"],
        "environment": environment,
        "budgets": {
            "submit": evaluate_budget(submission, BUDGETS["submit"]) if status == "measured" else {"status": "not_run"},
            "listOperations": evaluate_budget(listing, BUDGETS["listOperations"])
            if listing.get("status") == "measured" else {"status": listing.get("status", "not_configured")},
            "operationStepSecondsLessThan": BUDGETS["operationStepSecondsLessThan"],
        },
        "submission": submission,
        "listOperations": listing,
        "instrumentation": instrumentation,
        "unknownPolicy": "Missing samples, query errors and zero denominators stay Unknown; never report as healthy.",
    }
    report["grade"] = grade_report(report)
    return report


def evaluate_budget(summary: dict[str, Any], budget: dict[str, Any]) -> dict[str, Any]:
    p95 = summary.get("latencyMs", {}).get("p95")
    rps = summary.get("throughputRps")
    return {
        "p95Ms": {
            "budget": budget["p95MsLessThan"],
            "observed": p95,
            "status": "unknown" if p95 is None else ("pass" if p95 < budget["p95MsLessThan"] else "fail"),
        },
        "throughputRps": {
            "budget": budget["throughputRpsGreaterThan"],
            "observed": rps,
            "status": "unknown" if rps is None else ("pass" if rps > budget["throughputRpsGreaterThan"] else "fail"),
        },
        "errorRate": {"observed": summary.get("errorRate"), "status": "recorded"},
        "source": budget["source"],
    }


def render_markdown(report: dict[str, Any]) -> str:
    env = report.get("environment", {})
    lines = [
        "# HARD-008 capacity benchmark",
        "",
        f"- Grade: `{report.get('grade', 'UNKNOWN')}`",
        f"- Evidence status: `{report.get('status', 'not_run')}`",
        f"- Workload digest: `{report.get('workloadDigest', 'missing')}`",
        f"- Environment: `{env.get('level', 'unknown')}` "
        f"(productionAuthorized={env.get('productionAuthorized', 'missing')}, "
        f"functionalTest={env.get('functionalTest', 'missing')}, "
        f"approvedSlo={env.get('approvedSlo', 'missing')})",
        "",
        "| Phase | Requests | Success | Error rate | Throughput (req/s) | p95 (ms) | p99 (ms) |",
        "| --- | --- | --- | --- | --- | --- | --- |",
    ]
    for key, label in (("submit", "submit"), ("list", "list operations")):
        summary = report.get(key) or {}
        if summary.get("status") in {"not_configured", "not_run", None}:
            lines.append(f"| {label} | — | — | — | — | — | — |")
            continue
        latency = summary.get("latencyMs", {})
        lines.append(
            f"| {label} | {summary.get('requests')} | {summary.get('successes')} "
            f"| {summary.get('errorRate')} | {summary.get('throughputRps')} "
            f"| {latency.get('p95')} | {latency.get('p99')} |"
        )
    lines += ["", "## Instrumentation", ""]
    instrumentation = report.get("instrumentation") or {}
    for name in ("pg", "prometheus", "nats"):
        item = instrumentation.get(name) or {}
        lines.append(f"- {name}: `{item.get('status', 'not_configured')}`")
    lines += [
        "",
        "This is measured data only. `NOT_RUN`/`INVALID` reports cannot support a capacity claim; "
        "a `MEASURED` report is not a published envelope until HARD-008 evidence is graded "
        "against the same release facts. Missing signals stay Unknown, never zero.",
        "",
    ]
    return "\n".join(lines)


def grade_report(report: dict[str, Any]) -> str:
    env = report.get("environment") or {}
    if report.get("status") != "measured":
        return "NOT_RUN"
    if env.get("level") not in {"lab", "functional", "production"}:
        return "INVALID"
    if env.get("level") == "production":
        if (env.get("productionAuthorized") is True and env.get("functionalTest") is False
                and env.get("approvedSlo") is True):
            return "PRODUCTION_EVIDENCE"
        return "INVALID"
    if env.get("productionAuthorized") is True or env.get("approvedSlo") is True:
        return "INVALID"
    return "MEASURED"


def _load_json(path: str) -> Any:
    return json.loads(Path(path).read_text(encoding="utf-8"))


def _check_url(base_url: str, allow_insecure: bool) -> None:
    parsed = urllib.parse.urlparse(base_url)
    if parsed.scheme not in {"http", "https"} or not parsed.netloc:
        raise ValueError("--base-url must be an absolute http(s) URL")
    if parsed.scheme == "http" and not (allow_insecure or parsed.hostname in {"localhost", "127.0.0.1", "::1"}):
        raise ValueError("plaintext benchmark traffic requires --allow-insecure-http")


def cmd_generate(args: argparse.Namespace) -> int:
    workload = generate_workload(args.seed, args.targets, args.operations, args.concurrency, args.tenant_id or "")
    Path(args.out).write_text(json.dumps(workload, indent=2) + "\n", encoding="utf-8")
    print(f"workload: {args.out} targets={args.targets} operations={args.operations} concurrency={args.concurrency}")
    return 0


def cmd_run(args: argparse.Namespace) -> int:
    _check_url(args.base_url, args.allow_insecure_http)
    workload = _load_json(args.workload)
    errors = validate_workload(workload)
    if errors:
        raise ValueError("invalid workload: " + "; ".join(errors))
    template = Path(args.payload_template).read_text(encoding="utf-8")
    errors = validate_template(template)
    if errors:
        raise ValueError("invalid payload template: " + "; ".join(errors))
    token = os.environ.get(args.token_env, "")
    if not token:
        raise ValueError(f"environment variable {args.token_env} is empty; benchmark refuses anonymous runs")
    if not args.tenant_id:
        raise ValueError("--tenant-id is required for tenant-scoped submissions")
    if not (1 <= args.concurrency <= MAX_CONCURRENCY):
        raise ValueError(f"--concurrency must be 1..{MAX_CONCURRENCY}")

    level = args.environment_level
    if level == "production" and not (args.production_authorized and args.approved_slo and not args.functional_test):
        raise ValueError("production benchmark needs --production-authorized --approved-slo and no --functional-test")
    env = {
        "level": level,
        "functionalTest": level != "production" or args.functional_test,
        "productionAuthorized": level == "production" and args.production_authorized,
        "approvedSlo": level == "production" and args.approved_slo,
    }

    submit = run_submissions(workload, template, args.base_url, args.tenant_id, token,
                             args.concurrency, args.limit)
    listing = run_list_probe(args.base_url, args.tenant_id, token, args.list_count, args.concurrency)
    queries: dict[str, str] = {}
    prometheus_url: str | None = None
    if args.metrics_queries:
        metrics = _load_json(args.metrics_queries)
        if metrics.get("schemaVersion") != METRICS_SCHEMA:
            raise ValueError(f"expected {METRICS_SCHEMA} in {args.metrics_queries}")
        queries = metrics.get("queries") or {}
        prometheus_url = metrics.get("prometheusUrl")
    instrumentation = {
        "pg": collect_pg(args.pg_sql_file, args.pg_dsn_env),
        "prometheus": collect_prometheus(queries, prometheus_url),
        "nats": collect_nats(args.nats_url_env),
        "note": "not_configured means the signal was not measured; it is not a healthy zero.",
    }
    report = {
        "schemaVersion": REPORT_SCHEMA,
        "status": "measured",
        "environment": env,
        "workloadDigest": canonical_digest(workload),
        "declared": workload["declared"],
        "budgets": BUDGETS,
        "submit": submit,
        "list": listing,
        "instrumentation": instrumentation,
    }
    report["grade"] = grade_report(report)
    Path(args.out).write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    if args.report_markdown:
        Path(args.report_markdown).write_text(render_report(report), encoding="utf-8")
    print(f"grade: {report['grade']} -> {args.out}")
    return 0


def cmd_report(args: argparse.Namespace) -> int:
    report = _load_json(args.report)
    Path(args.out).write_text(render_report(report), encoding="utf-8")
    print(f"rendered: {args.out}")
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="command", required=True)

    gen = sub.add_parser("generate", help="create a deterministic workload")
    gen.add_argument("--out", required=True)
    gen.add_argument("--seed", type=int, default=20261212)
    gen.add_argument("--targets", type=int, default=1000)
    gen.add_argument("--operations", type=int, default=10000)
    gen.add_argument("--concurrency", type=int, default=MAX_CONCURRENCY)
    gen.add_argument("--tenant-id", default="")
    gen.set_defaults(func=cmd_generate)

    run = sub.add_parser("run", help="execute the benchmark and write a JSON report")
    run.add_argument("--workload", required=True)
    run.add_argument("--payload-template", required=True)
    run.add_argument("--base-url", required=True)
    run.add_argument("--tenant-id", required=True)
    run.add_argument("--token-env", required=True, help="name of the env var holding the bearer token")
    run.add_argument("--out", required=True)
    run.add_argument("--report-markdown")
    run.add_argument("--concurrency", type=int, default=MAX_CONCURRENCY)
    run.add_argument("--limit", type=int)
    run.add_argument("--list-count", type=int, default=0)
    run.add_argument("--allow-insecure-http", action="store_true")
    run.add_argument("--environment-level", choices=["lab", "functional", "production"], default="lab")
    run.add_argument("--functional-test", action="store_true")
    run.add_argument("--production-authorized", action="store_true")
    run.add_argument("--approved-slo", action="store_true")
    run.add_argument("--pg-dsn-env")
    run.add_argument("--pg-sql-file")
    run.add_argument("--metrics-queries")
    run.add_argument("--nats-url-env")
    run.set_defaults(func=cmd_run)

    report = sub.add_parser("report", help="render a JSON report as Markdown")
    report.add_argument("--report", required=True)
    report.add_argument("--out", required=True)
    report.set_defaults(func=cmd_report)
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    try:
        return args.func(args)
    except (ValueError, OSError, json.JSONDecodeError) as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
