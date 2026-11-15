#!/usr/bin/env python3
"""Build an os-package-closure/v1 index from a fully staged Ubuntu .deb set.

This is a publisher-side material indexer, not an apt/dnf solver. Every .deb
file present is declared as a root and no dependency edges are emitted. That is
deliberately conservative: the bundle must contain every staged package, and a
missing package fails verification instead of being silently omitted. Callers
must stage the complete recipe closure first (including transitive packages)
and keep the staged directory immutable while the index is generated.

The index does not certify installation, package correctness, SBOM contents or
air-gap readiness. Those remain separate gates.
"""

from __future__ import annotations

import argparse
import hashlib
import json
import os
import shutil
import subprocess
import sys


def sha256(path: str) -> str:
    digest = hashlib.sha256()
    with open(path, "rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return "sha256:" + digest.hexdigest()


def package_version(path: str) -> str:
    output = subprocess.check_output(
        ["dpkg-deb", "-f", path, "Version"], text=True, stderr=subprocess.PIPE
    ).strip()
    if not output:
        raise ValueError(f"no Version field in {path}")
    return output


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dir", required=True, help="directory containing staged .deb files")
    parser.add_argument("--os", default="ubuntu-24.04")
    parser.add_argument("--arch", default="amd64")
    parser.add_argument("--output", required=True)
    args = parser.parse_args()

    if not shutil.which("dpkg-deb"):
        print("dpkg-deb is required", file=sys.stderr)
        return 2
    if not os.path.isdir(args.dir):
        print(f"not a directory: {args.dir}", file=sys.stderr)
        return 2

    files: list[str] = []
    for name in sorted(os.listdir(args.dir)):
        if not name.endswith(".deb"):
            continue
        path = os.path.join(args.dir, name)
        if os.path.islink(path) or not os.path.isfile(path):
            print(f"refusing non-regular package: {name}", file=sys.stderr)
            return 2
        files.append(name)
    if not files:
        print("no .deb files found", file=sys.stderr)
        return 2

    packages = []
    for name in files:
        packages.append(
            {
                "ref": name,
                "version": package_version(os.path.join(args.dir, name)),
                "digest": sha256(os.path.join(args.dir, name)),
                "dependencies": [],
            }
        )
    index = {
        "schemaVersion": "os-package-closure/v1",
        "os": args.os,
        "arch": args.arch,
        "roots": files,
        "packages": packages,
    }
    body = json.dumps(index, indent=2) + "\n"
    with open(args.output, "w", encoding="utf-8") as handle:
        handle.write(body)
    print(f"packages={len(packages)}")
    print(f"index={sha256(args.output)}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
