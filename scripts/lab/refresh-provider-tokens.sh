#!/usr/bin/env bash
# Refresh the short-lived provider bootstrap tokens and restart operation-worker.
#
# operation-worker renews its in-memory service credential while it is running,
# but a restart after the bootstrap token's 60s TTL needs a fresh token. This
# lab script performs the documented recovery sequence:
#   admin login -> issue fresh service credentials -> update Secret -> restart.
# It is intentionally lab-only and prints no credential values. Set
# TENANT_B_ADMIN_PASSWORD and TENANT_B_IDENTITY_ID to also refresh the optional
# tenant-specific provider bootstrap; otherwise the existing key is preserved.
set -euo pipefail

NS=${NS:-hnb-system}
APISERVER_URL=${APISERVER_URL:-http://127.0.0.1:18083}
KUBERNETES_IDENTITY_ID=${KUBERNETES_IDENTITY_ID:-}
LIFECYCLE_IDENTITY_ID=${LIFECYCLE_IDENTITY_ID:-}
KUBECTL=${KUBECTL:-kubectl}

password=$("$KUBECTL" -n "$NS" get secret hnb-admin -o jsonpath='{.data.password}' | base64 -d)
login=$(curl -sS --noproxy '*' --fail-with-body -X POST "$APISERVER_URL/api/v1/auth/login" \
  -H 'Content-Type: application/json' \
  --data "{\"username\":\"admin\",\"password\":\"$password\"}")
access=$(ACCESS="$login" python3 -c 'import json,os; print(json.loads(os.environ["ACCESS"])["data"]["access_token"])')

if [ -z "$KUBERNETES_IDENTITY_ID" ] || [ -z "$LIFECYCLE_IDENTITY_ID" ]; then
  identities=$(curl -sS --noproxy '*' --fail-with-body "$APISERVER_URL/api/v1/service-identities"     -H "Authorization: Bearer $access")
  KUBERNETES_IDENTITY_ID=$(IDENTITIES="$identities" python3 -c 'import json,os; print(next(x["id"] for x in json.loads(os.environ["IDENTITIES"])["data"] if x["audience"]=="hnb-kubernetes-provider" and x["status"]=="active"))')
  LIFECYCLE_IDENTITY_ID=$(IDENTITIES="$identities" python3 -c 'import json,os; print(next(x["id"] for x in json.loads(os.environ["IDENTITIES"])["data"] if x["audience"]=="hnb-runtime-target-lifecycle-provider" and x["status"]=="active"))')
fi

issue_for() {
  local identity=$1
  local token=$2
  local response
  response=$(curl -sS --noproxy '*' --fail-with-body -X POST \
    "$APISERVER_URL/api/v1/service-identities/$identity/credentials" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    --data '{"ttlSeconds":50}')
  RESPONSE="$response" python3 -c 'import json,os; d=json.loads(os.environ["RESPONSE"]); print((d.get("data") or d)["credential"])'
}

kubernetes=$(issue_for "$KUBERNETES_IDENTITY_ID" "$access")
lifecycle=$(issue_for "$LIFECYCLE_IDENTITY_ID" "$access")

# Preserve or refresh the optional tenant-specific provider bootstrap. A
# restart after its TTL needs a fresh tenant credential, so set
# TENANT_B_ADMIN_PASSWORD and TENANT_B_IDENTITY_ID to refresh it explicitly.
tenant_b=""
if [ -n "${TENANT_B_ADMIN_PASSWORD:-}" ] && [ -n "${TENANT_B_IDENTITY_ID:-}" ]; then
  tenant_login=$(curl -sS --noproxy '*' --fail-with-body -X POST "$APISERVER_URL/api/v1/auth/login" \
    -H 'Content-Type: application/json' \
    --data "{\"username\":\"${TENANT_B_ADMIN_USERNAME:-tenant-b-admin}\",\"password\":\"$TENANT_B_ADMIN_PASSWORD\"}")
  tenant_access=$(LOGIN="$tenant_login" python3 -c 'import json,os; print(json.loads(os.environ["LOGIN"])["data"]["access_token"])')
  tenant_b=$(issue_for "$TENANT_B_IDENTITY_ID" "$tenant_access")
else
  tenant_b=$("$KUBECTL" -n "$NS" get secret hnb-provider-tokens -o jsonpath='{.data.kubernetes-tenant-b}' 2>/dev/null | base64 -d || true)
fi

args=(--from-literal=kubernetes="$kubernetes" --from-literal=lifecycle="$lifecycle")
if [ -n "$tenant_b" ]; then
  args+=(--from-literal=kubernetes-tenant-b="$tenant_b")
fi
"$KUBECTL" -n "$NS" create secret generic hnb-provider-tokens "${args[@]}" \
  --dry-run=client -o yaml | "$KUBECTL" apply -f - >/dev/null
"$KUBECTL" -n "$NS" rollout restart deploy/operation-worker >/dev/null
"$KUBECTL" -n "$NS" rollout status deploy/operation-worker --timeout=120s

echo "provider tokens refreshed; operation-worker restarted"
