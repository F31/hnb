#!/usr/bin/env bash
# Package the release chart and reject test caches, bytecode, VCS metadata and
# local editor state. This is a packaging gate, not a functional certification.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
CHART_DIR="${1:-$ROOT/deploy/charts/hnb}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

if ! command -v helm >/dev/null 2>&1; then
  echo "FAIL  helm is required" >&2
  exit 2
fi
if [ ! -f "$CHART_DIR/.helmignore" ]; then
  echo "FAIL  chart has no .helmignore" >&2
  exit 1
fi
if ! command -v tar >/dev/null 2>&1; then
  echo "FAIL  tar is required" >&2
  exit 2
fi

helm package "$CHART_DIR" --destination "$tmp" >/dev/null
archive="$(find "$tmp" -maxdepth 1 -name '*.tgz' -type f | head -1)"
if [ -z "$archive" ]; then
  echo "FAIL  helm package produced no archive" >&2
  exit 1
fi

entries="$tmp/entries.txt"
tar -tzf "$archive" > "$entries"
forbidden='__pycache__|\.py[cod]$|test_[^/]*\.py|.*_test\.py|\.git/|\.DS_Store|\.swp$|\.tmp$'
if grep -E "$forbidden" "$entries" >/dev/null; then
  echo "FAIL  release chart contains forbidden local/test artifacts" >&2
  grep -E "$forbidden" "$entries" >&2 || true
  exit 1
fi
if ! grep -qx 'hnb/Chart.yaml' "$entries"; then
  echo "FAIL  release chart has no root Chart.yaml" >&2
  exit 1
fi

echo "PASS  chart package hygiene: $(basename "$archive")"
echo "PASS  chart entries: $(wc -l < "$entries" | tr -d ' ')"
echo "PASS  chart digest: sha256:$(sha256sum "$archive" | cut -d' ' -f1)"
if [ -n "${HNB_RELEASE_CHART_OUT:-}" ]; then
  install -m 600 "$archive" "$HNB_RELEASE_CHART_OUT"
  echo "PASS  preserved chart: $HNB_RELEASE_CHART_OUT"
fi
