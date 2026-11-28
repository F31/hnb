#!/usr/bin/env bash
# Offline topology-only tests for preflight-liteha.sh. The fake kubectl exposes
# only the commands read by the topology gate; no cluster is contacted.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
PREFLIGHT="$ROOT/scripts/production/preflight-liteha.sh"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

mkdir -p "$TMP/bin"
cat > "$TMP/bin/kubectl" <<'KUBECTL'
#!/usr/bin/env bash
case "$*" in
  "version")
    printf 'Client Version: test\n'
    ;;
  "config current-context")
    printf 'fake-context\n'
    ;;
  "get nodes --no-headers")
    printf 'node-1 control-plane\nnode-2 control-plane\nnode-3 control-plane\n'
    for i in $(seq 1 "${FAKE_WORKERS:-0}"); do
      printf 'worker-%s worker\n' "$i"
    done
    ;;
  *"osImage"*)
    printf 'Ubuntu 24.04\nUbuntu 24.04\nUbuntu 24.04\n'
    ;;
  *"architecture"*)
    printf 'amd64\namd64\namd64\n'
    ;;
  *"topology.kubernetes.io/zone"*)
    if [ "${FAKE_ZONES:-3}" = "1" ]; then
      printf 'az-1\n'
    else
      printf 'az-1\naz-2\naz-3\n'
    fi
    ;;
  *"hnb.io/workload-host"*"node-role.kubernetes.io/control-plane"*)
    printf 'node-1\nnode-2\nnode-3\n'
    ;;
  *"hnb.io/workload-host"*)
    for i in $(seq 1 "${FAKE_WORKLOAD_HOSTS:-0}"); do
      printf 'workload-%s\n' "$i"
    done
    ;;
  *"spec.taints"*)
    if [ "${FAKE_CP_TAINT:-0}" = "1" ]; then
      printf 'NoSchedule\n'
    fi
    ;;
esac
exit 0
KUBECTL
chmod +x "$TMP/bin/kubectl"
export PATH="$TMP/bin:$PATH"
export HNB_PREFLIGHT_TOPOLOGY_ONLY=1

run_case() {
  local name="$1" expected="$2" want="$3" topology="$4" fused="$5" workers="$6" hosts="$7" zones="$8" taint="$9" min="${10:-2}"
  local output code
  set +e
  output="$(HNB_TOPOLOGY="$topology" HNB_MIN_WORKERS="$min" FAKE_FUSED="$fused" FAKE_WORKERS="$workers" FAKE_WORKLOAD_HOSTS="$hosts" FAKE_ZONES="$zones" FAKE_CP_TAINT="$taint" bash "$PREFLIGHT" 2>&1)"
  code=$?
  set -e
  if [ "$code" -ne "$expected" ]; then
    printf 'FAIL %s: exit=%d want=%d\n%s\n' "$name" "$code" "$expected" "$output"
    exit 1
  fi
  if ! printf '%s' "$output" | grep -q "$want"; then
    printf 'FAIL %s: missing %q\n%s\n' "$name" "$want" "$output"
    exit 1
  fi
  printf 'PASS %s\n' "$name"
}

run_case separated-3plus3 0 'PASS  worker nodes: 3' separated 0 3 0 3 0 2
run_case separated-no-workers 1 'FAIL  worker nodes: 0' separated 0 0 0 3 0 2
run_case fused3-pass 0 'PASS  fused workload hosts: 3' fused3 1 0 3 3 0 2
run_case fused3-missing-label 1 'FAIL  fused workload hosts: 0' fused3 1 0 0 3 0 2
run_case fused3-single-zone 1 'FAIL  failure domains (zones): 1' fused3 1 0 3 1 0 2
run_case fused3-control-plane-taint 1 'FAIL  control-plane taint present' fused3 1 0 3 3 1 2
run_case ha3n-2-dedicated 0 'PASS  additional workload hosts: 2' ha3n 0 2 0 3 0 2
run_case ha3n-1-dedicated 1 'FAIL  additional workload hosts: 1' ha3n 0 1 0 3 0 2
run_case ha3n-2-fused 0 'PASS  additional workload hosts: 2' ha3n 1 0 5 3 0 2
run_case ha3n-min3-two 1 'FAIL  additional workload hosts: 2' ha3n 0 2 0 3 0 3
run_case invalid-topology 1 'FAIL  HNB_TOPOLOGY must be separated, fused3 or ha3n' invalid 1 0 3 3 0 2

printf 'all topology preflight tests passed\n'
