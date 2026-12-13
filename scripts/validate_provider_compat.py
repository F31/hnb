#!/usr/bin/env python3
"""Validate the provider compatibility contract against its enforcement points.

HARD-011 / 11.4. The runtime-target compatibility matrix is the platform's
statement about what a target kind can do. Nothing in a single Go test can
check it, because the three parties that must agree live in three separate
modules:

  * `contracts/schema/runtime-target/v1/compatibility-matrix.json` — what the
    platform is allowed to plan (and its embedded copy in `cmd/platform-api`);
  * `cmd/operation-worker/internal/driver/http.go` — which provider IDs the
    worker can route a step to, and which protocol version it sends;
  * `cmd/runtime-target-lifecycle-provider/internal/provider/profile.go` —
    which provider IDs, target kinds and step actions actually exist.

Each disagreement fails at a different time and in a different place:

  * a protocol-version drift fails on the first lifecycle step, after planning
    has already told the operator the Operation is authorized;
  * a provider ID that the worker cannot route leaves Operations pending with
    no error at all;
  * a REQUIRED action with no step action authorizes work the provider cannot
    execute;
  * a step action that the matrix marks UNSUPPORTED is unreachable code that
    looks like a supported feature to the next reader;
  * a Gateway API version disagreement between the provider that writes the
    object and the inventory that reads it makes an applied Gateway or
    HTTPRoute invisible while the plan reports success.

Every check is fail-closed: a source the validator cannot parse is an error,
not a skip.
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path
from typing import Any

REPO_ROOT = Path(__file__).resolve().parent.parent

MATRIX = "contracts/schema/runtime-target/v1/compatibility-matrix.json"
WORKER_HTTP = "cmd/operation-worker/internal/driver/http.go"
PROVIDER_PROFILE = "cmd/runtime-target-lifecycle-provider/internal/provider/profile.go"
READ_MODEL_MIGRATION = "database/postgresql/migrations/051_cluster_read_model_projection.sql"

# The step actions that exist in the provider but that the matrix deliberately
# marks UNSUPPORTED. `node-add` is implemented for the Kubernetes provider and
# refused for both target kinds because adding nodes to an existing target has
# no acceptance evidence (6.3). Anything not listed here that is implemented but
# not REQUIRED is a compatibility drift, not a feature.
KNOWN_UNREACHABLE_ACTIONS = {
    ("runtime-target.lifecycle.kubernetes", "node-add"),
}

# The Gateway API resources the platform reads and writes, with the version each
# must use. `referencegrants` stays on v1beta1 because that is the only version
# the Gateway API releases in use serve it at.
GATEWAY_VERSION_EXPECTATIONS = {
    "gatewayclasses": "v1",
    "gateways": "v1",
    "httproutes": "v1",
    "referencegrants": "v1beta1",
}

GATEWAY_GROUP = "gateway.networking.k8s.io"

GVR_RE = re.compile(
    r'Group:\s*"' + re.escape(GATEWAY_GROUP) + r'",\s*Version:\s*"([^"]+)",\s*Resource:\s*"([^"]+)"'
)
GATEWAY_PATH_RE = re.compile(
    re.escape(GATEWAY_GROUP) + r"/(v[0-9]+(?:alpha|beta)?[0-9]*)/([^\"\s]*)"
)


def gateway_resource(tail: str) -> str | None:
    """Return the resource a URL tail names, skipping the namespaces prefix.

    `/namespaces/<ns>/referencegrants` and `/referencegrants` both name the
    referencegrants collection; only the last segment is the resource.
    """
    segments = [segment for segment in tail.split("/") if segment]
    if not segments:
        return None
    if segments[0] == "namespaces":
        segments = segments[2:]
    if not segments:
        return None
    return segments[-1]


def read(root: Path, rel: str) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(f"{rel}: compatibility source is missing")
    return path.read_text(encoding="utf-8")


def require(match: re.Match[str] | None, rel: str, what: str) -> re.Match[str]:
    if match is None:
        raise ValueError(f"{rel}: cannot find {what}; the validator refuses to guess")
    return match


def load_matrix(root: Path) -> dict[str, Any]:
    document = json.loads(read(root, MATRIX))
    for key in ("providerProtocolVersion", "rows"):
        if key not in document:
            raise ValueError(f"{MATRIX}: missing {key}")
    return document


def worker_contract(root: Path) -> tuple[str, set[str]]:
    text = read(root, WORKER_HTTP)
    version = require(
        re.search(r'contractVersion\s*=\s*"([^"]+)"', text), WORKER_HTTP, "contractVersion"
    ).group(1)
    block = require(
        re.search(r"lifecycleProviderIDs\s*=\s*map\[string\]bool\{([\s\S]*?)\n\}", text),
        WORKER_HTTP,
        "lifecycleProviderIDs",
    ).group(1)
    # Keys are the provider-id constants, not literals: resolving them keeps the
    # check working whether the worker inlines a string or names a constant.
    constants = dict(re.findall(r'(\w+)\s*=\s*"([^"]+)"', text))
    ids: set[str] = set()
    for key in re.findall(r"(\w+)\s*:\s*true", block):
        if key in constants:
            ids.add(constants[key])
        elif f'"{key}"' in block or key.startswith('"'):
            ids.add(key.strip('"'))
        else:
            raise ValueError(f"{WORKER_HTTP}: lifecycleProviderIDs key {key} has no resolvable value")
    if not ids:
        raise ValueError(f"{WORKER_HTTP}: lifecycleProviderIDs has no entries")
    return version, ids


def provider_contract(root: Path) -> tuple[str, dict[str, dict[str, Any]]]:
    text = read(root, PROVIDER_PROFILE)
    version = require(
        re.search(r'ContractVersion\s*=\s*"([^"]+)"', text), PROVIDER_PROFILE, "ContractVersion"
    ).group(1)
    start = require(
        re.search(r"func ProfileForProviderID\(", text), PROVIDER_PROFILE, "ProfileForProviderID"
    ).start()
    cases = list(re.finditer(r'case\s+"([^"]+)":', text[start:]))
    if not cases:
        raise ValueError(f"{PROVIDER_PROFILE}: ProfileForProviderID has no provider cases")
    profiles: dict[str, dict[str, Any]] = {}
    for index, case in enumerate(cases):
        provider_id = case.group(1)
        end = cases[index + 1].start() if index + 1 < len(cases) else len(text) - start
        block = text[start + case.end() : start + end]
        kind = re.search(r'TargetKind:\s*"([^"]+)"', block)
        if kind is None:
            raise ValueError(f"{PROVIDER_PROFILE}: provider {provider_id} declares no TargetKind")
        actions = set(re.findall(r'"[A-Za-z0-9._\-]+":\s+"([a-z\-]+)"', block))
        profiles[provider_id] = {"targetKind": kind.group(1), "actions": actions}
    return version, profiles


def gateway_versions(root: Path) -> dict[str, dict[str, set[str]]]:
    """resource -> version -> modules that use it."""
    observed: dict[str, dict[str, set[str]]] = {}
    scanned = 0
    for path in sorted(root.glob("cmd/**/*.go")):
        if path.name.endswith("_test.go"):
            continue
        text = path.read_text(encoding="utf-8")
        if GATEWAY_GROUP not in text:
            continue
        scanned += 1
        rel = path.relative_to(root).as_posix()
        pairs = list(GVR_RE.findall(text))
        for version, tail in GATEWAY_PATH_RE.findall(text):
            resource = gateway_resource(tail)
            if resource:
                pairs.append((version, resource))
        for version, resource in pairs:
            observed.setdefault(resource, {}).setdefault(version, set()).add(rel)
    if scanned == 0:
        raise ValueError("no module references the Gateway API group; the scan is broken")
    return observed


def validate(root: Path = REPO_ROOT) -> dict[str, Any]:
    errors: list[str] = []
    matrix = load_matrix(root)
    worker_version, worker_ids = worker_contract(root)
    provider_version, profiles = provider_contract(root)

    # 1. Protocol version: a drift here is a plan-time green / execute-time red
    #    failure, so all three copies must agree with the matrix.
    matrix_version = matrix["providerProtocolVersion"]
    for label, value in (
        (WORKER_HTTP, worker_version),
        (PROVIDER_PROFILE, provider_version),
    ):
        if value != matrix_version:
            errors.append(
                f"{label}: protocol version {value} != matrix {matrix_version}; "
                "every lifecycle step would be rejected after planning"
            )

    # 2. Provider identifiers: the matrix may only name providers the worker can
    #    route and the provider binary actually implements.
    matrix_ids = {row["providerId"] for row in matrix["rows"]}
    if matrix_ids != worker_ids:
        errors.append(
            f"{WORKER_HTTP}: routable providers {sorted(worker_ids)} != matrix {sorted(matrix_ids)}"
        )
    if matrix_ids != set(profiles):
        errors.append(
            f"{PROVIDER_PROFILE}: implemented providers {sorted(profiles)} != matrix {sorted(matrix_ids)}"
        )

    # 3. Target kinds: the matrix row kind must be a kind the provider serves and
    #    the read model can project, or plans target an unreachable shape.
    matrix_kinds = {row["targetKind"] for row in matrix["rows"]}
    provider_kinds = {profile["targetKind"] for profile in profiles.values()}
    if matrix_kinds != provider_kinds:
        errors.append(
            f"{PROVIDER_PROFILE}: target kinds {sorted(provider_kinds)} != matrix {sorted(matrix_kinds)}"
        )
    for row in matrix["rows"]:
        if row["providerId"] not in profiles:
            continue
        if profiles[row["providerId"]]["targetKind"] != row["targetKind"]:
            errors.append(
                f"{PROVIDER_PROFILE}: provider {row['providerId']} serves "
                f"{profiles[row['providerId']]['targetKind']} but the matrix maps it to {row['targetKind']}"
            )
    read_model = read(root, READ_MODEL_MIGRATION)
    for kind in sorted(matrix_kinds):
        if f"'{kind}'" not in read_model:
            errors.append(
                f"{READ_MODEL_MIGRATION}: target kind {kind} is planned but the read model cannot project it"
            )

    # 4. Action coverage: REQUIRED needs an implementation; an implementation the
    #    matrix marks UNSUPPORTED must be a recorded exception, not a surprise.
    for row in matrix["rows"]:
        provider = profiles.get(row["providerId"])
        if provider is None:
            continue
        implemented = provider["actions"]
        for action, status in sorted(row["actions"].items()):
            if status == "REQUIRED" and action not in implemented:
                errors.append(
                    f"{PROVIDER_PROFILE}: {row['providerId']} is REQUIRED for {action} "
                    "but declares no step action for it"
                )
            if status == "UNSUPPORTED" and action in implemented:
                if (row["providerId"], action) not in KNOWN_UNREACHABLE_ACTIONS:
                    errors.append(
                        f"{PROVIDER_PROFILE}: {row['providerId']} implements {action} "
                        "while the matrix marks it UNSUPPORTED; record it or remove the claim"
                    )
        for action in sorted(implemented):
            if action not in row["actions"]:
                errors.append(
                    f"{PROVIDER_PROFILE}: {row['providerId']} implements {action} "
                    "but the matrix has no cell for it"
                )

    # 5. Gateway API versions: the writer and the reader must agree per resource.
    observed = gateway_versions(root)
    for resource, expectation in sorted(GATEWAY_VERSION_EXPECTATIONS.items()):
        versions = observed.get(resource)
        if not versions:
            errors.append(f"{GATEWAY_GROUP}: no module references {resource}; the scan is stale")
            continue
        if set(versions) != {expectation}:
            detail = ", ".join(f"{version} in {sorted(files)}" for version, files in versions.items())
            errors.append(
                f"{GATEWAY_GROUP}/{resource}: expected only {expectation}, observed {detail}"
            )
    for resource in sorted(observed):
        if resource not in GATEWAY_VERSION_EXPECTATIONS:
            errors.append(
                f"{GATEWAY_GROUP}/{resource}: used by the platform but absent from the expectation "
                "table; add the version it must use"
            )

    return {
        "errors": errors,
        "protocol_version": matrix_version,
        "providers": len(matrix_ids),
        "target_kinds": len(matrix_kinds),
        "gateway_resources": len(observed),
    }


def main(argv: list[str]) -> int:
    root = REPO_ROOT
    if "--root" in argv:
        root = Path(argv[argv.index("--root") + 1]).resolve()
    try:
        result = validate(root)
    except (FileNotFoundError, ValueError, json.JSONDecodeError) as exc:
        print(f"FAILED: {exc}", file=sys.stderr)
        return 1
    print(
        f"provider compatibility: protocol {result['protocol_version']}, "
        f"{result['providers']} provider(s), {result['target_kinds']} target kind(s), "
        f"{result['gateway_resources']} Gateway API resource(s)"
    )
    if result["errors"]:
        for error in result["errors"]:
            print(f"ERROR {error}")
        return 1
    print("provider, target-kind, action and Gateway API claims match their enforcement points")
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
