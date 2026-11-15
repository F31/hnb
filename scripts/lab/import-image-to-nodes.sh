#!/usr/bin/env bash
# Import a docker-save tar into k3s/containerd on every management node.
#
# The lab cluster cannot resolve harbor.hnb.local, so release candidates are
# copied into containerd instead of pulled. This script recreates that path
# explicitly and tags the imported image to the Harbor reference used by the
# rendered manifests.
#
# Usage:
#   scripts/lab/import-image-to-nodes.sh IMAGE_TAR SOURCE_IMAGE TARGET_IMAGE
# Example:
#   scripts/lab/import-image-to-nodes.sh /tmp/worker.tar \
#     hnb/operation-worker:0.1.11 harbor.hnb.local/hnb/operation-worker:0.1.11
set -euo pipefail

TAR=${1:?image tar is required}
SOURCE=${2:?source image reference is required}
TARGET=${3:?target image reference is required}
NAMESPACE=${NAMESPACE:-hnb-system}
KUBECTL=${KUBECTL:-kubectl}

mapfile -t NODES < <("$KUBECTL" get nodes -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}')
if [ "${#NODES[@]}" -eq 0 ]; then
  echo "no nodes found" >&2
  exit 1
fi

pods=()
cleanup() {
  for pod in "${pods[@]}"; do
    "$KUBECTL" -n "$NAMESPACE" delete pod "$pod" --ignore-not-found >/dev/null 2>&1 || true
  done
}
trap cleanup EXIT

for node in "${NODES[@]}"; do
  suffix=$(printf '%s' "$node" | tr -c 'a-z0-9' '-' | sed 's/^-*//;s/-*$//' | cut -c1-40)
  pod="hnb-image-import-${suffix}"
  cat <<YAML | "$KUBECTL" apply -f - >/dev/null
apiVersion: v1
kind: Pod
metadata:
  name: ${pod}
  namespace: ${NAMESPACE}
spec:
  nodeName: ${node}
  restartPolicy: Never
  hostPID: true
  containers:
    - name: import
      image: busybox:1.36
      command: ["sh", "-c", "sleep 3600"]
      securityContext:
        privileged: true
      volumeMounts:
        - name: host
          mountPath: /host
  volumes:
    - name: host
      hostPath:
        path: /
YAML
  pods+=("$pod")
  "$KUBECTL" -n "$NAMESPACE" wait --for=condition=Ready "pod/$pod" --timeout=120s >/dev/null
  "$KUBECTL" -n "$NAMESPACE" cp "$TAR" "$pod:/host/tmp/$(basename "$TAR")" >/dev/null
  "$KUBECTL" -n "$NAMESPACE" exec "$pod" -- sh -c \
    "chroot /host ctr -n k8s.io images import /tmp/$(basename "$TAR") && (chroot /host ctr -n k8s.io images tag '$SOURCE' '$TARGET' 2>/dev/null || chroot /host ctr -n k8s.io images tag 'docker.io/$SOURCE' '$TARGET')" >/dev/null
  echo "$node: imported $SOURCE as $TARGET"
done
