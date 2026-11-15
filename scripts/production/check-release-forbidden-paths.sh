#!/usr/bin/env bash
# Scan a release Chart/bundle text for forbidden lab-only paths. This is a
# packaging gate, not a production certificate.
set -euo pipefail

if [ "$#" -eq 0 ]; then
  echo "usage: $0 <chart.tgz|bundle.json|yaml>..." >&2
  exit 2
fi
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
forbidden='skip_verify|provider-bootstrap-refresher|reverse[ _-]ssh|lab[ _-]socat|root[ _-]agent|HARBOR_ADMIN_PASSWORD|admin[ _-]secret[ _-]poll'
found=0
for path in "$@"; do
  [ -f "$path" ] || { echo "FAIL  missing input: $path" >&2; exit 1; }
  case "$path" in
    *.tgz)
      tar -xOzf "$path" > "$tmp/content" 2>/dev/null || { echo "FAIL  unreadable archive: $path" >&2; exit 1; }
      ;;
    *)
      cat "$path" > "$tmp/content"
      ;;
  esac
  if grep -E -n "$forbidden" "$tmp/content" >/dev/null; then
    echo "FAIL  forbidden lab-only path in $path" >&2
    grep -E -n "$forbidden" "$tmp/content" | head -20 >&2 || true
    found=1
  fi
done
if [ "$found" -ne 0 ]; then
  exit 1
fi
echo "PASS  release inputs contain no forbidden lab-only path markers"
