module github.com/F31/hnb/cmd/apiserver

go 1.26.0

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2
	github.com/F31/hnb/pkg/alert v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/audit v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/core v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/db v0.0.0-20261019034626-4236acce79b8
	github.com/F31/hnb/pkg/gslb v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/iam v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/messaging v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/observability v0.0.0-00010101000000-000000000000
	github.com/F31/hnb/pkg/tunnel v0.0.0-00010101000000-000000000000
	github.com/fsnotify/fsnotify v1.7.0
	github.com/google/uuid v1.6.0
	github.com/lib/pq v1.12.3
	github.com/nats-io/nats.go v1.37.0
	github.com/prometheus/client_golang v1.19.0
	golang.org/x/time v0.15.0
	gopkg.in/yaml.v3 v3.0.1
	k8s.io/apimachinery v0.37.4
)

require (
	github.com/beorn7/perks v1.0.1 // indirect
	github.com/cenkalti/backoff/v4 v4.3.0 // indirect
	github.com/cespare/xxhash/v2 v2.3.0 // indirect
	github.com/davecgh/go-spew v1.1.2-0.20180830191138-d8f796af33cc // indirect
	github.com/go-logr/logr v1.4.3 // indirect
	github.com/go-logr/stdr v1.2.2 // indirect
	github.com/gorilla/websocket v1.5.4-0.20250319132907-e064f32e3674 // indirect
	github.com/grpc-ecosystem/grpc-gateway/v2 v2.26.1 // indirect
	github.com/klauspost/compress v1.17.2 // indirect
	github.com/kr/text v0.2.0 // indirect
	github.com/nats-io/nkeys v0.4.7 // indirect
	github.com/nats-io/nuid v1.0.1 // indirect
	github.com/prometheus/client_model v0.5.0 // indirect
	github.com/prometheus/common v0.48.0 // indirect
	github.com/prometheus/procfs v0.12.0 // indirect
	go.opentelemetry.io/auto/sdk v1.1.0 // indirect
	go.opentelemetry.io/otel v1.35.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace v1.35.0 // indirect
	go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc v1.35.0 // indirect
	go.opentelemetry.io/otel/metric v1.35.0 // indirect
	go.opentelemetry.io/otel/sdk v1.35.0 // indirect
	go.opentelemetry.io/otel/trace v1.35.0 // indirect
	go.opentelemetry.io/proto/otlp v1.5.0 // indirect
	golang.org/x/crypto v0.58.0 // indirect
	golang.org/x/net v0.62.0 // indirect
	golang.org/x/sys v0.49.0 // indirect
	golang.org/x/text v0.43.0 // indirect
	google.golang.org/genproto/googleapis/api v0.0.0-20250218202821-56aae31c358a // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20250218202821-56aae31c358a // indirect
	google.golang.org/grpc v1.71.0 // indirect
	google.golang.org/protobuf v1.36.12-0.20260120151049-f2248ac996af // indirect
	k8s.io/klog/v2 v2.140.0 // indirect
	k8s.io/utils v0.0.0-20260626114624-be93311217bd // indirect
)

replace (
	github.com/F31/hnb/pkg/alert => ../../pkg/alert
	github.com/F31/hnb/pkg/audit => ../../pkg/audit
	github.com/F31/hnb/pkg/core => ../../pkg/core
	github.com/F31/hnb/pkg/db => ../../pkg/db
	github.com/F31/hnb/pkg/extension => ../../pkg/extension
	github.com/F31/hnb/pkg/gslb => ../../pkg/gslb
	github.com/F31/hnb/pkg/iam => ../../pkg/iam
	github.com/F31/hnb/pkg/messaging => ../../pkg/messaging
	github.com/F31/hnb/pkg/observability => ../../pkg/observability
	github.com/F31/hnb/pkg/tunnel => ../../pkg/tunnel
)
