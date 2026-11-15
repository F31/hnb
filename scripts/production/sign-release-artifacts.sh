#!/usr/bin/env bash
# Sign candidate release artifacts with a local RSA key and verify the
# signatures. This is a lab signing drill, not a trusted production identity.
set -euo pipefail

key="${1:-}"
out_dir="${2:-}"
shift 2 || true
if [[ -z "$key" || -z "$out_dir" || "$#" -eq 0 ]]; then
  echo "usage: $0 <private-key.pem> <output-dir> <artifact>..." >&2
  exit 2
fi
[[ -f "$key" ]] || { echo "missing signing key: $key" >&2; exit 2; }
command -v openssl >/dev/null || { echo "openssl required" >&2; exit 2; }
mkdir -p "$out_dir"
chmod 700 "$out_dir"
pub="$out_dir/signing-public.pem"
openssl rsa -in "$key" -pubout -out "$pub" >/dev/null 2>&1

for artifact in "$@"; do
  [[ -f "$artifact" ]] || { echo "missing artifact: $artifact" >&2; exit 1; }
  base="$(basename "$artifact")"
  sig="$out_dir/${base}.sha256.sig"
  openssl dgst -sha256 -sign "$key" -out "$sig" "$artifact"
  openssl dgst -sha256 -verify "$pub" -signature "$sig" "$artifact" >/dev/null
  echo "SIGNED $artifact"
  echo "SIG    $sig"
  sha256sum "$sig"
done
