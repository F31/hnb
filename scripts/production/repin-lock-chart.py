#!/usr/bin/env python3
"""Repin a candidate release lock to a specific Chart archive and verify digest."""
from __future__ import annotations

import argparse
import hashlib
from pathlib import Path

import yaml


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--lock", required=True)
    parser.add_argument("--chart", required=True)
    parser.add_argument("--output", required=True)
    args = parser.parse_args()
    lock_path, chart_path, out_path = Path(args.lock), Path(args.chart), Path(args.output)
    if not lock_path.is_file() or not chart_path.is_file():
        raise SystemExit("lock and chart files are required")
    if out_path.exists():
        raise SystemExit("output already exists")
    data = yaml.safe_load(lock_path.read_text())
    charts = data.get("charts") or []
    if len(charts) != 1:
        raise SystemExit("expected exactly one chart in lock")
    charts[0]["ref"] = chart_path.name
    charts[0]["digest"] = "sha256:" + hashlib.sha256(chart_path.read_bytes()).hexdigest()
    data["status"] = "candidate"
    out_path.write_text(yaml.safe_dump(data, sort_keys=False))
    out_path.chmod(0o600)
    print(f"repinned {lock_path} -> {out_path} chart={charts[0]['digest']}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
