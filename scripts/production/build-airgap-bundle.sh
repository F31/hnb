#!/usr/bin/env bash
# Build a transportable air-gap material bundle from a pinned release lock.
# This only prepares local material. It does not install Kubernetes/HNB and does
# not certify offline deployment.
set -euo pipefail

if [ "${1:-}" = "-h" ] || [ "${1:-}" = "--help" ]; then
  cat <<'EOF'
Usage: build-airgap-bundle.sh --config <hnb.yaml> --lock <release.lock.yaml> \
  --cache-dir <dir> --output <dir> [--source-dir <dir>] [--mirror-origin <https://...>]

The output directory contains the verified material cache, bundle manifest,
release lock, checksums and a tar archive. Network access is only allowed for
the explicit prepare source; there is no public fallback on verify/import.
EOF
  exit 0
fi

CONFIG=""
LOCK=""
CACHE_DIR=""
OUTPUT=""
SOURCE_DIR=""
MIRROR_ORIGIN=""
HNBCTL="${HNBCTL:-hnbctl}"

while [ $# -gt 0 ]; do
  case "$1" in
    --config) CONFIG="$2"; shift 2 ;;
    --lock) LOCK="$2"; shift 2 ;;
    --cache-dir) CACHE_DIR="$2"; shift 2 ;;
    --output) OUTPUT="$2"; shift 2 ;;
    --source-dir) SOURCE_DIR="$2"; shift 2 ;;
    --mirror-origin) MIRROR_ORIGIN="$2"; shift 2 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done

for value in CONFIG LOCK CACHE_DIR OUTPUT; do
  if [ -z "${!value}" ]; then
    echo "missing --$(echo "$value" | tr '[:upper:]_' '[:lower:]-')" >&2
    exit 2
  fi
done
if ! command -v "$HNBCTL" >/dev/null 2>&1; then
  echo "hnbctl not found: $HNBCTL" >&2
  exit 2
fi
mkdir -p "$CACHE_DIR" "$OUTPUT"

prepare_args=(-f "$CONFIG" --cache-dir "$CACHE_DIR")
if [ -n "$SOURCE_DIR" ]; then prepare_args+=(--source-dir "$SOURCE_DIR"); fi
if [ -n "$MIRROR_ORIGIN" ]; then prepare_args+=(--mirror-origin "$MIRROR_ORIGIN"); fi

echo "== prepare pinned material =="
"$HNBCTL" prepare "${prepare_args[@]}" --format json > "$OUTPUT/prepare.json"
echo "== build bundle manifest =="
"$HNBCTL" bundle prepare --lock "$LOCK" --cache-dir "$CACHE_DIR" \
  --manifest "$OUTPUT/bundle.json" --format json > "$OUTPUT/bundle-prepare.json"
if [ ! -f "$OUTPUT/bundle.json" ]; then
  echo "bundle prepare did not produce $OUTPUT/bundle.json" >&2
  exit 1
fi
echo "== verify local closure =="
"$HNBCTL" bundle verify --lock "$LOCK" --cache-dir "$CACHE_DIR" \
  --manifest "$OUTPUT/bundle.json" --format json > "$OUTPUT/bundle-verify.json"
cp "$LOCK" "$OUTPUT/release.lock.yaml"
(
  cd "$OUTPUT"
  sha256sum bundle.json release.lock.yaml > SHA256SUMS
)
echo "== archive =="
archive="$OUTPUT/hnb-airgap-$(date -u +%Y%m%dT%H%M%SZ).tar.gz"
cache_parent="$(cd "$(dirname "$CACHE_DIR")" && pwd)"
cache_name="$(basename "$CACHE_DIR")"
tar -C "$OUTPUT" -czf "$archive" \
  bundle.json release.lock.yaml SHA256SUMS prepare.json bundle-prepare.json bundle-verify.json \
  -C "$cache_parent" "$cache_name"
cat <<EOF
material: $OUTPUT
archive:  $archive
result:   local material prepared (offlineInstallCertified=false)
EOF
