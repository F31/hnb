// Package e2e holds the HARD-006 6.7 evidence that the projection CustomResources
// are a read model and cannot become an execution channel.
//
// The requirement under test is one sentence with two clauses:
//
//	a CRD or a GitOps bundle can never stand in for an approved Operation.
//
// That sentence cannot be proved by a single assertion, because "cannot" is a
// property of what code exists at all. So the evidence is layered, and each layer
// answers a different question:
//
//  1. guard_test.go — does any component in this repository *consume* the CRDs?
//     A consumer is what would turn an applied manifest into work. The guard reads
//     the repository, not the cluster: no Go source outside this module may name
//     the projection group, no other subchart may grant RBAC on it, and this
//     controller's own Role must not carry `watch` (subscribing to CRD state is the
//     first half of becoming a consumer). This layer runs everywhere, including a
//     laptop with no cluster, and it fails when someone adds a consumer later.
//
//  2. bypass_test.go — does a reconcile pass touch anything other than the
//     projection objects? This layer runs against a fake dynamic client, so it
//     needs no cluster either. It does not check what the controller intends;
//     it checks the API calls it actually made: every action lands in
//     platform.hnb.io, no action is a plain `create`, and no fact row is written.
//
//  3. cluster_test.go — the same claims on a real apiserver with real server-side
//     apply, skipping when no kube context is configured. This layer is the only
//     one that can exercise field ownership, admission and the status subresource
//     as the server actually implements them.
//
// What layer 2 cannot prove, stated here so nobody over-reads a green run:
//
//   - The fake dynamic client implements apply as a strategic merge patch, not as
//     server-side apply, and that path fails outright on an unstructured object's
//     `metadata` key. Layer 2 installs its own apply reactor that merges at the top
//     level instead: a key the payload names is taken from the payload, a key it
//     does not name is left alone, and metadata is merged key by key so a status
//     apply cannot erase the labels a spec apply wrote. Field ownership and
//     conflict resolution are therefore absent; the test shows that the controller
//     rewrites what it owns on every pass, not how the apiserver arbitrates.
//   - Server-side apply creates an object that does not exist, but the fake
//     tracker requires it to exist. The reactor closes that gap by creating the
//     object the apply payload describes, which is what the apiserver does on first
//     apply.
//   - The fake's List applies label selectors client-side rather than in the
//     apiserver, so `ListManaged` sees the same set it would see in a cluster. That
//     one is not a gap: pruning is gated on `spec.provenance.controller` rather
//     than on the label, and the manual-object test seeds a same-labelled object to
//     prove exactly that.
package e2e
