#!/usr/bin/env bash
# Prepare the lab RBAC that Karmada's Pull agent bootstrap needs.
#
# Karmada v1.18 does not create these objects from the operator CR: the agent
# must read kube-public/cluster-info, submit CSRs, and (in this lab) generate
# its own RBAC. This script is intentionally lab-only; the generator binding
# to cluster-admin must not be used as a production trust model.
#
# Usage:
#   KARMADA_KUBECONFIG=/path/to/karmada-admin.kubeconfig \
#     scripts/lab/prepare-karmada-pull-bootstrap.sh
set -euo pipefail

KARMADA_KUBECONFIG=${KARMADA_KUBECONFIG:?KARMADA_KUBECONFIG is required}
KUBECTL=${KUBECTL:-kubectl}

kubectl_karmada() {
  "$KUBECTL" --kubeconfig "$KARMADA_KUBECONFIG" "$@"
}

kubectl_karmada apply -f - <<'YAML'
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: karmada:bootstrap-signer-clusterinfo
  namespace: kube-public
rules:
  - apiGroups: [""]
    resourceNames: ["cluster-info"]
    resources: ["configmaps"]
    verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: karmada:bootstrap-signer-clusterinfo
  namespace: kube-public
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: karmada:bootstrap-signer-clusterinfo
subjects:
  - apiGroup: rbac.authorization.k8s.io
    kind: Group
    name: system:bootstrappers:karmada:default-cluster-token
  - apiGroup: rbac.authorization.k8s.io
    kind: Group
    name: system:unauthenticated
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: karmada:node-bootstrapper
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: system:node-bootstrapper
subjects:
  - apiGroup: rbac.authorization.k8s.io
    kind: Group
    name: system:bootstrappers:karmada:default-cluster-token
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: karmada:agent-rbac-generator-lab
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: cluster-admin
subjects:
  - apiGroup: rbac.authorization.k8s.io
    kind: User
    name: system:karmada:agent:rbac-generator
YAML

cat <<MSG
Karmada Pull bootstrap RBAC is ready (lab only).

Next:
  karmadactl --kubeconfig "$KARMADA_KUBECONFIG" register <cluster-name> \\
    --cluster-kubeconfig <target-kubeconfig> --mode Pull
Then approve the agent-rbac-generator and <cluster-name> CSRs on the Karmada
control plane. The rbac-generator cluster-admin binding must be replaced by a
least-privilege policy before production use.
MSG
