#!/usr/bin/env bash
# Verify every locked image manifest is resolvable at a target registry.
# This is a reference inventory, not a GC execution or production certificate.
set -euo pipefail

lock="${1:-}"
registry="${2:-}"
if [[ -z "$lock" || -z "$registry" ]]; then
  echo "usage: $0 <release.lock.yaml> <registry/repo-base>" >&2
  exit 2
fi
[[ -f "$lock" ]] || { echo "missing lock: $lock" >&2; exit 2; }
command -v crane >/dev/null || { echo "crane required" >&2; exit 2; }
command -v python3 >/dev/null || { echo "python3 required" >&2; exit 2; }

python3 - "$lock" <<'PY' > /tmp/locked-image-refs.$$
import sys,yaml
d=yaml.safe_load(open(sys.argv[1]))
for i in d['images']:
    print(i['name'], i['manifestDigest'])
PY
refs="/tmp/locked-image-refs.$$"
trap 'rm -f "$refs"' EXIT
count=0
missing=0
while read -r name digest; do
  count=$((count + 1))
  ref="${registry}/${name}@${digest}"
  if env -u http_proxy -u https_proxy -u HTTP_PROXY -u HTTPS_PROXY crane manifest --insecure "$ref" >/dev/null 2>&1; then
    echo "PASS  $ref"
  else
    echo "FAIL  $ref" >&2
    missing=$((missing + 1))
  fi
done < "$refs"
echo "summary: images=$count missing=$missing"
[[ "$missing" -eq 0 ]]
