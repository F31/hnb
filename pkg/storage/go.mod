module github.com/F31/hnb/pkg/storage

go 1.24.0

require (
	github.com/F31/hnb/pkg/providerruntime v0.0.0
	k8s.io/api v0.34.5
	k8s.io/apimachinery v0.34.5
	k8s.io/client-go v0.34.5
)

replace github.com/F31/hnb/pkg/providerruntime => ../providerruntime
