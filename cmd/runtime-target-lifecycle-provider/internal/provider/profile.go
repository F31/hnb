package provider

import "fmt"

const ContractVersion = "2.0.0"

// Audience is the exact service-token audience that owns step execution on this
// provider. A token minted for another audience must not be accepted here.
const Audience = "hnb-runtime-target-lifecycle-provider"

// ExecuteBodyLimit bounds the execution request envelope. It must match the
// limit enforced inside the handler so authorization reads the same bytes the
// handler later decodes.
const ExecuteBodyLimit = 64 << 10

type Profile struct {
	ProviderID      string
	TargetKind      string
	ObservationKind string
	SecretPurpose   string
	StepActions     map[string]string
}

func ProfileForProviderID(providerID string) (Profile, error) {
	switch providerID {
	case "runtime-target.lifecycle.kubernetes":
		return Profile{
			ProviderID:      providerID,
			TargetKind:      "KubernetesTarget",
			ObservationKind: "Agent",
			SecretPurpose:   "kubeconfig",
			StepActions: map[string]string{
				"runtime_target.kubernetes.provision-and-register": "create",
				"runtime_target.kubernetes.register":               "import",
				"runtime_target.kubernetes.upgrade":                "upgrade",
				"runtime_target.kubernetes.add-nodes":              "node-add",
				"runtime_target.kubernetes.node-manage":            "node-manage",
				"runtime_target.kubernetes.network-policy":         "network-policy",
				"runtime_target.kubernetes.gateway":                "gateway",
				"runtime_target.kubernetes.clusterwide-policy":     "clusterwide-policy",
				"runtime_target.kubernetes.storage-class":          "storage-class",
				"runtime_target.kubernetes.pvc-create":             "pvc-create",
				"runtime_target.kubernetes.pv-create":              "pv-create",
				"runtime_target.kubernetes.pv-delete":              "pv-delete",
				"runtime_target.kubernetes.pvc-expand":             "pvc-expand",
				"runtime_target.kubernetes.snapshot-create":        "snapshot-create",
				"runtime_target.kubernetes.snapshot-restore":       "snapshot-restore",
				"runtime_target.kubernetes.pvc-clone":              "pvc-clone",
				"runtime_target.kubernetes.snapshot-delete":        "snapshot-delete",
				"runtime_target.kubernetes.pvc-delete":             "pvc-delete",
				"runtime_target.kubernetes.unregister":             "unmanage",
			},
		}, nil
	case "runtime-target.lifecycle.edge":
		return Profile{
			ProviderID:      providerID,
			TargetKind:      "EdgeRuntimeTarget",
			ObservationKind: "CloudCore",
			SecretPurpose:   "cloudcore-client",
			StepActions: map[string]string{
				"runtime_target.edge.register":   "import",
				"runtime_target.edge.upgrade":    "upgrade",
				"runtime_target.edge.unregister": "unmanage",
			},
		}, nil
	default:
		return Profile{}, fmt.Errorf("unsupported PROVIDER_ID %q", providerID)
	}
}
