#!/usr/bin/env bash
# Create a 3-node kind cluster and verify that a maxUnavailable=1 PDB permits
# a controlled node drain without dropping below quorum.
set -euo pipefail

CLUSTER="${KIND_CLUSTER:-hnb-ha-pdb-drill}"
IMAGE="${DRILL_IMAGE:-registry.k8s.io/pause:3.9}"
TMP="$(mktemp -d)"
cleanup() {
  kind delete cluster --name "$CLUSTER" >/dev/null 2>&1 || true
  rm -rf "$TMP"
}
trap cleanup EXIT

cat >"$TMP/kind.yaml" <<'YAML'
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
nodes:
  - role: control-plane
  - role: worker
    labels: {topology.kubernetes.io/zone: az-a}
  - role: worker
    labels: {topology.kubernetes.io/zone: az-b}
  - role: worker
    labels: {topology.kubernetes.io/zone: az-c}
YAML

kind create cluster --name "$CLUSTER" --config "$TMP/kind.yaml" --wait 120s >/dev/null
kubectl config use-context "kind-$CLUSTER" >/dev/null
if docker image inspect "$IMAGE" >/dev/null 2>&1; then
  kind load docker-image "$IMAGE" --name "$CLUSTER" >/dev/null
fi

cat >"$TMP/drill.yaml" <<YAML
apiVersion: apps/v1
kind: Deployment
metadata:
  name: pdb-drill
  namespace: default
spec:
  replicas: 3
  selector:
    matchLabels: {app: pdb-drill}
  template:
    metadata:
      labels: {app: pdb-drill}
    spec:
      topologySpreadConstraints:
        - maxSkew: 1
          topologyKey: topology.kubernetes.io/zone
          whenUnsatisfiable: ScheduleAnyway
          labelSelector:
            matchLabels: {app: pdb-drill}
      containers:
        - name: pause
          image: ${IMAGE}
          imagePullPolicy: IfNotPresent
---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: pdb-drill
  namespace: default
spec:
  maxUnavailable: 1
  selector:
    matchLabels: {app: pdb-drill}
YAML

kubectl apply -f "$TMP/drill.yaml" >/dev/null
kubectl rollout status deployment/pdb-drill --timeout=120s >/dev/null

NODE="$(kubectl get nodes -l 'topology.kubernetes.io/zone=az-a' -o jsonpath='{.items[0].metadata.name}')"
kubectl drain "$NODE" --ignore-daemonsets --delete-emptydir-data --timeout=60s >/dev/null

READY="$(kubectl get deployment pdb-drill -o jsonpath='{.status.availableReplicas}')"
if [[ "${READY:-0}" -lt 2 ]]; then
  echo "PDB drain drill failed: availableReplicas=$READY" >&2
  kubectl get pods -o wide >&2
  exit 1
fi

kubectl uncordon "$NODE" >/dev/null
echo "PDB drain drill passed: node=$NODE availableReplicas=$READY"
