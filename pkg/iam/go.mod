module github.com/F31/hnb/pkg/iam

go 1.24

require (
	github.com/DATA-DOG/go-sqlmock v1.5.2
	github.com/google/uuid v1.6.0
	github.com/lib/pq v1.12.3
)

require golang.org/x/crypto v0.36.0 // indirect

replace github.com/F31/hnb/pkg/core => ../core
