#!/usr/bin/env bash
# Point a kind cluster's containerd at the lab Harbor registry.
#
# Harbor's nginx publishes TLS on 8443 inside the Docker network. Connecting it
# to the kind bridge gives the nodes a direct route; the per-registry
# hosts.toml (mounted by kind-cluster.yaml) then uses that address. Rerun after
# a Harbor or kind restart because the container IP can change.
set -euo pipefail
CLUSTER="${1:-hnb-s4-clean}"
HARBOR_CONTAINER="${HARBOR_CONTAINER:-nginx}"
CERTS_DIR="${CERTS_DIR:-/root/hnb-s4-candidate/certs-d/harbor.hnb.local}"
NETWORK="${NETWORK:-kind}"
if ! docker inspect "$HARBOR_CONTAINER" >/dev/null 2>&1; then
  echo "harbor container $HARBOR_CONTAINER not found" >&2
  exit 1
fi
docker network connect "$NETWORK" "$HARBOR_CONTAINER" 2>/dev/null || true
IP=$(docker inspect "$HARBOR_CONTAINER" -f "{{(index .NetworkSettings.Networks \"$NETWORK\").IPAddress}}")
if [ -z "$IP" ]; then
  echo "harbor container is not attached to $NETWORK" >&2
  exit 1
fi
mkdir -p "$CERTS_DIR"
cat > "$CERTS_DIR/hosts.toml" <<REGISTRY_EOF
[host."https://${IP}:8443"]
  capabilities = ["pull", "resolve"]
  skip_verify = true
REGISTRY_EOF
echo "kind/$CLUSTER registry host -> https://${IP}:8443 (${CERTS_DIR}/hosts.toml)"
