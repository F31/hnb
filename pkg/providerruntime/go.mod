module github.com/F31/hnb/pkg/providerruntime

go 1.24.0

require (
	github.com/F31/hnb/pkg/iam v0.0.0-00010101000000-000000000000
	github.com/prometheus/client_golang v1.19.0
)

replace github.com/F31/hnb/pkg/iam => ../iam
