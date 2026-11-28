#!/usr/bin/env python3
"""Diff shipped provider manifests against platform-api; optionally apply them."""
import argparse
import json
import os
import pathlib
import sys
import urllib.error
import urllib.request

FIELDS = ("name", "version", "protocolVersion", "capabilities", "actions")


def api(api_url, method, path, token, body=None, timeout=15):
    data = None if body is None else json.dumps(body).encode()
    request = urllib.request.Request(api_url.rstrip("/") + path, data=data, method=method)
    request.add_header("Authorization", "Bearer " + token)
    if data is not None:
        request.add_header("Content-Type", "application/json")
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return response.status, json.loads(response.read() or b"{}")
    except urllib.error.HTTPError as error:
        payload = error.read()
        try:
            payload = json.loads(payload or b"{}")
        except json.JSONDecodeError:
            payload = {"error": payload.decode(errors="replace")}
        return error.code, payload


def normalize(value):
    return sorted(set(value or []))


def diff(desired, current):
    changes = {}
    for field in FIELDS:
        left = normalize(desired.get(field)) if field in ("actions", "capabilities") else desired.get(field)
        right = normalize(current.get(field)) if field in ("actions", "capabilities") else current.get(field)
        if left != right:
            changes[field] = {"desired": left, "current": right}
    return changes


def load_manifests(directory):
    manifests = {}
    for path in sorted(pathlib.Path(directory).glob("*.json")):
        manifest = json.loads(path.read_text())
        provider_id = manifest.pop("providerId", path.stem)
        manifests[provider_id] = manifest
    return manifests


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--api", default=os.environ.get("PLATFORM_API_URL"), required=not os.environ.get("PLATFORM_API_URL"))
    parser.add_argument("--manifest-dir", default="deploy/providers")
    parser.add_argument("--apply", action="store_true")
    parser.add_argument("--allow-conformance-reset", action="store_true")
    parser.add_argument("--token-file", default=os.environ.get("PLATFORM_API_TOKEN_FILE"))
    args = parser.parse_args()
    token = os.environ.get("PLATFORM_API_TOKEN", "")
    if args.token_file:
        token = pathlib.Path(args.token_file).read_text().strip()
    if not token:
        print("PLATFORM_API_TOKEN or --token-file is required", file=sys.stderr)
        return 2
    drift = False
    for provider_id, desired in load_manifests(args.manifest_dir).items():
        status, current = api(args.api, "GET", "/v1/providers/" + provider_id + "/manifest", token)
        if status == 404:
            drift = True
            print(f"missing {provider_id}")
            changes = {"all": "missing"}
        elif status != 200:
            print(f"error {provider_id}: HTTP {status} {current}", file=sys.stderr)
            return 2
        else:
            changes = diff(desired, current)
            if changes:
                drift = True
                print(f"drift {provider_id}: {json.dumps(changes, sort_keys=True)}")
            else:
                print(f"ok {provider_id}")
                continue
        if not args.apply:
            continue
        if status == 200 and current.get("conformanceLevel") not in ("", "none") and not args.allow_conformance_reset:
            print(f"refusing {provider_id}: conformance is {current.get('conformanceLevel')}; rerun conformance or pass --allow-conformance-reset", file=sys.stderr)
            return 3
        status, body = api(args.api, "POST", "/v1/providers/" + provider_id + "/manifest", token, desired)
        if status not in (200, 201):
            print(f"apply failed {provider_id}: HTTP {status} {body}", file=sys.stderr)
            return 2
        print(f"applied {provider_id}")
    return 1 if drift and not args.apply else 0


if __name__ == "__main__":
    raise SystemExit(main())
