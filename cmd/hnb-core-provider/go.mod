module github.com/F31/hnb/cmd/hnb-core-provider

go 1.24.0

require (
	github.com/F31/hnb/pkg/gateway v0.0.0
	github.com/F31/hnb/pkg/iam v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/kms v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/messaging v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/network v0.0.0
	github.com/F31/hnb/pkg/providerruntime v0.0.0
	github.com/F31/hnb/pkg/storage v0.0.0
	github.com/lib/pq v1.12.3
	github.com/nats-io/nats.go v1.37.0
	github.com/prometheus/client_golang v1.19.0
	k8s.io/client-go v0.34.5
)

replace (
	github.com/F31/hnb/pkg/gateway => ../../pkg/gateway
	github.com/F31/hnb/pkg/iam => ../../pkg/iam
	github.com/F31/hnb/pkg/kms => ../../pkg/kms
	github.com/F31/hnb/pkg/messaging => ../../pkg/messaging
	github.com/F31/hnb/pkg/network => ../../pkg/network
	github.com/F31/hnb/pkg/providerruntime => ../../pkg/providerruntime
	github.com/F31/hnb/pkg/storage => ../../pkg/storage
)
