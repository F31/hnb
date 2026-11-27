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
    if [ "${FAKE_FUSED:-0}" = "1" ]; then
      printf 'node-1 control-plane\nnode-2 control-plane\nnode-3 control-plane\n'
    else
      printf 'node-1 control-plane\nnode-2 control-plane\nnode-3 control-plane\n'
      if [ "${FAKE_WORKERS:-1}" = "1" ]; then
        printf 'worker-1 worker\nworker-2 worker\nworker-3 worker\n'
      fi
    fi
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
    if [ "${FAKE_WORKLOAD_HOSTS:-1}" = "1" ]; then
      printf 'node-1\nnode-2\nnode-3\n'
    fi
    ;;
  *"hnb.io/workload-host"*)
    if [ "${FAKE_WORKLOAD_HOSTS:-1}" = "1" ]; then
      printf 'node-1\nnode-2\nnode-3\n'
    fi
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
  local name="$1" expected="$2" want="$3" topology="$4" fused="$5" workers="$6" hosts="$7" zones="$8" taint="$9"
  local output code
  set +e
  output="$(HNB_TOPOLOGY="$topology" FAKE_FUSED="$fused" FAKE_WORKERS="$workers" FAKE_WORKLOAD_HOSTS="$hosts" FAKE_ZONES="$zones" FAKE_CP_TAINT="$taint" bash "$PREFLIGHT" 2>&1)"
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

run_case separated-3plus3 0 'PASS  worker nodes: 3' separated 0 1 1 3 0
run_case separated-no-workers 1 'FAIL  worker nodes: 0' separated 0 0 0 3 0
run_case fused3-pass 0 'PASS  fused workload hosts: 3' fused3 1 0 1 3 0
run_case fused3-missing-label 1 'FAIL  fused workload hosts: 0' fused3 1 0 0 3 0
run_case fused3-single-zone 1 'FAIL  failure domains (zones): 1' fused3 1 0 1 1 0
run_case fused3-control-plane-taint 1 'FAIL  control-plane taint present' fused3 1 0 1 3 1
run_case invalid-topology 1 'FAIL  HNB_TOPOLOGY must be separated or fused3' invalid 1 0 1 3 0

printf 'all topology preflight tests passed\n'
