#!/usr/bin/env bash
# Generate candidate SPDX SBOMs for every locked image from a registry.
# This is evidence generation, not production certification.
set -euo pipefail

lock="${1:-}"
registry="${2:-}"
out_dir="${3:-}"
if [[ -z "$lock" || -z "$registry" || -z "$out_dir" ]]; then
  echo "usage: $0 <release.lock.yaml> <registry/repo-base> <output-dir>" >&2
  exit 2
fi
[[ -f "$lock" ]] || { echo "missing lock: $lock" >&2; exit 2; }
command -v docker >/dev/null || { echo "docker required" >&2; exit 2; }
command -v python3 >/dev/null || { echo "python3 required" >&2; exit 2; }
mkdir -p "$out_dir"
chmod 700 "$out_dir"
syft_image="${SYFT_IMAGE:-anchore/syft:latest}"
syft_network="${SYFT_NETWORK:-kind}"

python3 - "$lock" <<'PY' > "$out_dir/images.txt"
import sys,yaml
d=yaml.safe_load(open(sys.argv[1]))
for i in d['images']:
    print(i['name'], i['manifestDigest'])
PY
while read -r name digest; do
  [ -n "$name" ] || continue
  out="$out_dir/${name//\//_}.spdx.json"
  if [[ -s "$out" ]]; then
    echo "skip $name (exists)"
    continue
  fi
  echo "sbom $name@$digest"
  docker run --rm --network "$syft_network" \
    -e http_proxy= -e https_proxy= -e HTTP_PROXY= -e HTTPS_PROXY= \
    -e SYFT_CHECK_FOR_APP_UPDATE=false -e SYFT_LOG_LEVEL=error \
    "$syft_image" scan "registry:${registry}/${name}@${digest}" -o spdx-json > "$out"
done < "$out_dir/images.txt"

python3 - "$out_dir" <<'PY'
import hashlib,json,pathlib,sys
out=pathlib.Path(sys.argv[1])
manifest={"schemaVersion":"candidate-sbom/v1","generatedBy":"anchore/syft","images":[]}
for path in sorted(out.glob('*.spdx.json')):
    data=json.loads(path.read_text())
    packages=len(data.get('packages') or [])
    digest=hashlib.sha256(path.read_bytes()).hexdigest()
    manifest['images'].append({"file":path.name,"sha256":"sha256:"+digest,"packages":packages,"bytes":path.stat().st_size})
(out/'sbom-manifest.json').write_text(json.dumps(manifest,indent=2)+"\n")
print(f"wrote {len(manifest['images'])} SBOMs to {out}")
PY
