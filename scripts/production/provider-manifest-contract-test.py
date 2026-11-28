#!/usr/bin/env python3
"""Check shipped provider manifests against the runtime-target compatibility matrix."""
import json
import pathlib
import sys

ROOT = pathlib.Path(__file__).resolve().parents[2]
MATRIX = ROOT / "cmd/platform-api/internal/engine/runtime-target-compatibility-matrix.json"
MANIFESTS = ROOT / "deploy/providers"


def main():
    matrix = json.loads(MATRIX.read_text())
    errors = []
    for row in matrix["rows"]:
        provider_id = row["providerId"]
        path = MANIFESTS / (provider_id + ".json")
        if not path.exists():
            errors.append(f"{provider_id}: manifest missing")
            continue
        manifest = json.loads(path.read_text())
        if manifest.get("protocolVersion") != matrix["providerProtocolVersion"]:
            errors.append(f"{provider_id}: protocolVersion {manifest.get('protocolVersion')!r}")
        required = {action for action, state in row["actions"].items() if state == "REQUIRED"}
        unsupported = {action for action, state in row["actions"].items() if state == "UNSUPPORTED"}
        declared = set(manifest.get("actions", []))
        if declared != required:
            errors.append(f"{provider_id}: missing={sorted(required - declared)} extra={sorted(declared - required)}")
        if declared & unsupported:
            errors.append(f"{provider_id}: declares unsupported actions {sorted(declared & unsupported)}")
    if errors:
        print("\n".join(errors), file=sys.stderr)
        return 1
    print("provider manifests match the compatibility matrix")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
