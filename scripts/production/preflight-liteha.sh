#!/usr/bin/env bash
# Read-only preflight for the production LiteHA/Fused-3 + in-cluster-ha + air-gap
# profile. It does not install, mutate, or certify anything. Any FAIL is a blocker.
# Fused-3 requires HNB_TOPOLOGY=fused3 and hnb.io/workload-host=true on every
# control-plane node; HA3N uses HNB_TOPOLOGY=ha3n + HNB_MIN_WORKERS=N and accepts
# either dedicated workers or additional workload-host fusion nodes.
set -u -o pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
HNBCTL="${HNBCTL:-hnbctl}"
HARBOR_URL="${HARBOR_URL:-}"
HNB_AIRGAP_BUNDLE="${HNB_AIRGAP_BUNDLE:-}"
HNB_AIRGAP_LOCK="${HNB_AIRGAP_LOCK:-}"
HNB_AIRGAP_CACHE="${HNB_AIRGAP_CACHE:-}"
HNB_TOPOLOGY="${HNB_TOPOLOGY:-separated}"
HNB_MIN_WORKERS="${HNB_MIN_WORKERS:-2}"
HNB_PREFLIGHT_TOPOLOGY_ONLY="${HNB_PREFLIGHT_TOPOLOGY_ONLY:-0}"
failures=0
warnings=0

pass() { printf 'PASS  %s\n' "$*"; }
warn() { printf 'WARN  %s\n' "$*"; warnings=$((warnings + 1)); }
fail() { printf 'FAIL  %s\n' "$*"; failures=$((failures + 1)); }

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    fail "missing command: $1"
    return 1
  fi
}

need_cmd kubectl || exit 1
if ! kubectl version >/dev/null 2>&1; then
  fail "kubectl cannot reach a cluster (check KUBECONFIG)"
  exit 1
fi

context="$(kubectl config current-context 2>/dev/null || true)"
case "$HNB_TOPOLOGY" in
  separated|fused3|ha3n) : ;;
  *)
    fail "HNB_TOPOLOGY must be separated, fused3 or ha3n"
    printf '\nsummary: failures=%d warnings=%d\nresult: BLOCKED (invalid topology)\n' "$failures" "$warnings"
    exit 1
    ;;
esac
printf 'HNB LiteHA production preflight\ncontext=%s\ntopology=%s\n\n' "$context" "$HNB_TOPOLOGY"

# 1. Topology: separated LiteHA or Fused-3. Fused nodes must be explicitly
# labeled as workload hosts; the old worker grep excludes every control-plane
# line and therefore returns zero for a fused topology.
control_planes="$(kubectl get nodes --no-headers 2>/dev/null | grep -cE 'control-plane|master' || true)"
workers="$(kubectl get nodes --no-headers 2>/dev/null | grep -vcE 'control-plane|master' || true)"
if [ "${control_planes:-0}" -ge 3 ]; then
  pass "control-plane nodes: $control_planes"
else
  fail "control-plane nodes: $control_planes (LiteHA/Fused-3 requires >=3)"
fi
if [ "$HNB_TOPOLOGY" = "fused3" ]; then
  workload_hosts="$(kubectl get nodes -o go-template='{{range .items}}{{if eq (index .metadata.labels "hnb.io/workload-host") "true"}}{{.metadata.name}}{{"\n"}}{{end}}{{end}}' 2>/dev/null | sed '/^$/d' | wc -l | tr -d ' ')"
  fused_hosts="$(kubectl get nodes -o go-template='{{range .items}}{{if and (index .metadata.labels "node-role.kubernetes.io/control-plane") (eq (index .metadata.labels "hnb.io/workload-host") "true")}}{{.metadata.name}}{{"\n"}}{{end}}{{end}}' 2>/dev/null | sed '/^$/d' | wc -l | tr -d ' ')"
  if [ "${fused_hosts:-0}" -ge 3 ] && [ "${fused_hosts:-0}" -eq "${control_planes:-0}" ] && [ "${workload_hosts:-0}" -eq "${fused_hosts:-0}" ]; then
    pass "fused workload hosts: $fused_hosts (control-plane + hnb.io/workload-host=true)"
  else
    fail "fused workload hosts: ${fused_hosts:-0} (requires >=3 and every control-plane node labeled hnb.io/workload-host=true; workload_hosts=${workload_hosts:-0})"
  fi
  if [ "${workers:-0}" -gt 0 ]; then
    warn "dedicated worker nodes also present: $workers (topology is mixed, not pure Fused-3)"
  fi
  cp_taints="$(kubectl get nodes -o go-template='{{range .items}}{{if index .metadata.labels "node-role.kubernetes.io/control-plane"}}{{range .spec.taints}}{{if eq .key "node-role.kubernetes.io/control-plane"}}{{.effect}}{{"\n"}}{{end}}{{end}}{{end}}{{end}}' 2>/dev/null | sed '/^$/d' | sort -u | tr '\n' ' ')"
  if [ -z "$cp_taints" ]; then
    pass "control-plane taint: none (fused workloads can schedule)"
  else
    fail "control-plane taint present: $cp_taints (remove it or prove full tolerations before Fused-3)"
  fi
elif [ "$HNB_TOPOLOGY" = "ha3n" ]; then
  case "$HNB_MIN_WORKERS" in
    *[!0-9]*|"") fail "HNB_MIN_WORKERS must be an integer >=2"; HNB_MIN_WORKERS=2 ;;
    *) if [ "$HNB_MIN_WORKERS" -lt 2 ]; then fail "HNB_MIN_WORKERS must be >=2 for HA3N"; fi ;;
  esac
  workload_hosts="$(kubectl get nodes -o go-template='{{range .items}}{{if eq (index .metadata.labels "hnb.io/workload-host") "true"}}{{.metadata.name}}{{"\n"}}{{end}}{{end}}' 2>/dev/null | sed '/^$/d' | wc -l | tr -d ' ')"
  fused_hosts="$(kubectl get nodes -o go-template='{{range .items}}{{if and (index .metadata.labels "node-role.kubernetes.io/control-plane") (eq (index .metadata.labels "hnb.io/workload-host") "true")}}{{.metadata.name}}{{"\n"}}{{end}}{{end}}' 2>/dev/null | sed '/^$/d' | wc -l | tr -d ' ')"
  labeled_extra=$(( ${workload_hosts:-0} - ${control_planes:-0} ))
  if [ "$labeled_extra" -lt 0 ]; then labeled_extra=0; fi
  additional_workers="$workers"
  if [ "$labeled_extra" -gt "$additional_workers" ]; then additional_workers="$labeled_extra"; fi
  if [ "${control_planes:-0}" -ge 3 ] && [ "$additional_workers" -ge "$HNB_MIN_WORKERS" ]; then
    pass "additional workload hosts: $additional_workers (minimum $HNB_MIN_WORKERS; dedicated_workers=${workers:-0}, labeled_extra=$labeled_extra)"
  else
    fail "additional workload hosts: $additional_workers < $HNB_MIN_WORKERS (requires >=3 control-plane and N>1 workers/fusion hosts)"
  fi
  cp_taints="$(kubectl get nodes -o go-template='{{range .items}}{{if index .metadata.labels "node-role.kubernetes.io/control-plane"}}{{range .spec.taints}}{{if eq .key "node-role.kubernetes.io/control-plane"}}{{.effect}}{{"\n"}}{{end}}{{end}}{{end}}{{end}}' 2>/dev/null | sed '/^$/d' | sort -u | tr '\n' ' ')"
  if [ -n "$cp_taints" ]; then
    warn "control-plane taint present: $cp_taints (HA3N must provide workload placement or tolerations)"
  fi
else
  if [ "${workers:-0}" -ge 3 ]; then
    pass "worker nodes: $workers"
  else
    fail "worker nodes: $workers (LiteHA production reference requires >=3)"
  fi
fi
os_images="$(kubectl get nodes -o go-template='{{range .items}}{{.status.nodeInfo.osImage}}{{"\n"}}{{end}}' 2>/dev/null | sed '/^$/d' | sort -u)"
if [ -n "$os_images" ] && [ "$(printf '%s\n' "$os_images" | wc -l | tr -d ' ')" -eq 1 ] && printf '%s' "$os_images" | grep -q '^Ubuntu 24.04'; then
  pass "node OS image: $os_images"
else
  fail "node OS images: ${os_images:-unknown} (LiteHA candidate supports Ubuntu 24.04/amd64 only)"
fi
archs="$(kubectl get nodes -o go-template='{{range .items}}{{.status.nodeInfo.architecture}}{{"\n"}}{{end}}' 2>/dev/null | sed '/^$/d' | sort -u)"
if [ -n "$archs" ] && [ "$(printf '%s\n' "$archs" | wc -l | tr -d ' ')" -eq 1 ] && [ "$archs" = "amd64" ]; then
  pass "node architecture: $archs"
else
  fail "node architectures: ${archs:-unknown} (requires amd64)"
fi
zones="$(kubectl get nodes -o go-template='{{range .items}}{{index .metadata.labels "topology.kubernetes.io/zone"}}{{"\n"}}{{end}}' 2>/dev/null | sed '/^$/d' | sort -u)"
zone_count="$(printf '%s\n' "$zones" | sed '/^$/d' | wc -l | tr -d ' ')"
if [ "${zone_count:-0}" -ge 3 ]; then
  pass "failure domains (zones): $zone_count"
else
  fail "failure domains (zones): $zone_count (LiteHA/Fused-3 production requires >=3 failure domains)"
fi
if [ "$HNB_PREFLIGHT_TOPOLOGY_ONLY" = "1" ]; then
  printf '\nsummary: failures=%d warnings=%d\n' "$failures" "$warnings"
  if [ "$failures" -gt 0 ]; then
    printf 'result: BLOCKED (topology only)\n'
    exit 1
  fi
  printf 'result: TOPOLOGY PASS\n'
  exit 0
fi

# 2. Backing: CNPG and JetStream must be replicated and ready.
pg="$(kubectl -n hnb-system get cluster.postgresql.cnpg.io postgresql -o jsonpath='{.spec.instances}{" "}{.status.readyInstances}' 2>/dev/null || true)"
if [ -n "$pg" ]; then
  set -- $pg
  if [ "${1:-0}" -ge 3 ] && [ "${2:-0}" -ge 3 ]; then
    pass "CNPG instances/ready: $pg"
  else
    fail "CNPG instances/ready: $pg (requires 3/3)"
  fi
else
  fail "CNPG cluster hnb-system/postgresql not found"
fi
nats="$(kubectl -n hnb-system get statefulset nats -o jsonpath='{.spec.replicas}{" "}{.status.readyReplicas}' 2>/dev/null || true)"
if [ -n "$nats" ]; then
  set -- $nats
  if [ "${1:-0}" -ge 3 ] && [ "${2:-0}" -ge 3 ]; then
    pass "JetStream replicas/ready: $nats"
  else
    fail "JetStream replicas/ready: $nats (requires 3/3)"
  fi
else
  fail "JetStream statefulset hnb-system/nats not found"
fi

# 3. Storage and gateway prerequisites.
if kubectl get storageclass >/dev/null 2>&1; then
  default_sc="$(kubectl get storageclass -o jsonpath='{range .items[?(@.metadata.annotations.storageclass\.kubernetes\.io/is-default-class=="true")]}{.metadata.name}{"\n"}{end}' 2>/dev/null | head -1)"
  if [ -n "$default_sc" ]; then
    pass "default StorageClass: $default_sc"
  else
    fail "no default StorageClass"
  fi
else
  fail "StorageClass API unavailable"
fi
if kubectl get gatewayclass >/dev/null 2>&1; then
  accepted_gwc="$(kubectl get gatewayclass -o go-template='{{range .items}}{{$name := .metadata.name}}{{range .status.conditions}}{{if and (eq .type "Accepted") (eq .status "True")}}{{$name}}{{"\n"}}{{end}}{{end}}{{end}}' 2>/dev/null | head -1)"
  if [ -n "$accepted_gwc" ]; then
    pass "GatewayClass accepted: $accepted_gwc"
  else
    fail "no accepted GatewayClass"
  fi
else
  warn "Gateway API CRDs not installed; Gateway lifecycle is not production-ready"
fi

# 4. Harbor: HA endpoint count, trusted TLS, no insecure fallback.
if [ -n "$HARBOR_URL" ]; then
  case "$HARBOR_URL" in
    https://*) : ;;
    *) fail "HARBOR_URL must use https; plain http is not production-safe" ;;
  esac
  if curl --fail --silent --show-error --max-time 15 "${HARBOR_URL%/}/api/v2.0/systeminfo" >/dev/null 2>&1; then
    pass "Harbor trusted TLS reachable: $HARBOR_URL"
  else
    fail "Harbor unreachable with trusted TLS: $HARBOR_URL (do not use skip_verify)"
  fi
  harbor_endpoints="$(kubectl -n hnb-app get endpoints harbor-live -o jsonpath='{range .subsets[*].addresses[*]}{.ip}{"\n"}{end}' 2>/dev/null | sed '/^$/d' | wc -l | tr -d ' ')"
  if [ "${harbor_endpoints:-0}" -ge 2 ]; then
    pass "in-cluster Harbor ready endpoints: $harbor_endpoints"
  else
    fail "in-cluster Harbor ready endpoints: ${harbor_endpoints:-0} (HA requires >=2 or an external HA endpoint)"
  fi
else
  fail "HARBOR_URL is not set; cannot prove trusted TLS or HA"
fi

# 5. Air-gap material closure.
if [ -n "$HNB_AIRGAP_BUNDLE" ] && [ -n "$HNB_AIRGAP_LOCK" ] && [ -n "$HNB_AIRGAP_CACHE" ]; then
  if command -v "$HNBCTL" >/dev/null 2>&1; then
    if "$HNBCTL" bundle verify --lock "$HNB_AIRGAP_LOCK" --cache-dir "$HNB_AIRGAP_CACHE" --manifest "$HNB_AIRGAP_BUNDLE" >/dev/null 2>&1; then
      pass "air-gap bundle closure verified"
    else
      fail "air-gap bundle closure verification failed"
    fi
  else
    fail "hnbctl not found for air-gap verification"
  fi
else
  fail "air-gap bundle/lock/cache not provided (HNB_AIRGAP_BUNDLE/HNB_AIRGAP_LOCK/HNB_AIRGAP_CACHE)"
fi

# 6. Observability required by LiteHA.
if kubectl -n hnb-system get deployment alert-manager >/dev/null 2>&1; then
  am_ready="$(kubectl -n hnb-system get deployment alert-manager -o jsonpath='{.status.availableReplicas}' 2>/dev/null || true)"
  if [ "${am_ready:-0}" -ge 1 ]; then
    pass "alert-manager available replicas: $am_ready"
  else
    fail "alert-manager has no available replicas"
  fi
else
  fail "alert-manager is not deployed; LiteHA monitoring/alerting is incomplete"
fi

# 7. Obvious lab-only/security gaps.
if kubectl -n hnb-system get secret -o name 2>/dev/null | grep -q 'provider-bootstrap'; then
  warn "provider-bootstrap secret present; replace with external Secret/KMS lifecycle before GA"
fi
if kubectl -n hnb-system get deploy provider-bootstrap-refresher >/dev/null 2>&1; then
  fail "provider-bootstrap-refresher is deployed; lab bootstrap refresh is not a production secret manager"
fi

printf '\nsummary: failures=%d warnings=%d\n' "$failures" "$warnings"
if [ "$failures" -gt 0 ]; then
  printf 'result: BLOCKED (not production-ready)\n'
  exit 1
fi
printf 'result: PREFLIGHT PASS (HA/DR/air-gap evidence still required)\n'
