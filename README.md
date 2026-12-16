# HNB Cloud Native Platform

HNB 是一个云原生运维平台，采用微内核 + Provider 架构，通过 Operation Engine 实现统一的运维操作编排与执行。

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│        Portal / Web Console (web/, Vue 3 + pnpm)            │
├─────────────────────────────────────────────────────────────┤
│              apiserver (:8080)  ·  platform-api (:8080)     │
│          REST/gRPC · Validation · Tenant Isolation          │
├──────────────────────┬──────────────────────────────────────┤
│    PostgreSQL Outbox  │         NATS JetStream              │
│    (Transactional)    │         (Async Events)              │
├──────────────────────┴──────────────────────────────────────┤
│                     Operation Worker                        │
│        10-State Machine · DAG Orchestration · Fencing       │
├──────────┬──────────┬──────────┬──────────┬─────────────────┤
│ K8s      │ Edge     │ Gateway  │ Tunnel   │ RBAC            │
│ Provider │ Provider │ /Storage │ Server   │ Syncer          │
│ (:18080) │ (:18081) │ (:18083) │ (NATS)   │ (:8080/:8081)   │
└──────────┴──────────┴──────────┴──────────┴─────────────────┘
```

### Core services

`cmd/` holds <!-- repo-facts:cmd_modules -->25<!-- /repo-facts:cmd_modules --> service
modules; `deploy/charts/hnb` packages them as
<!-- repo-facts:helm_subcharts -->24<!-- /repo-facts:helm_subcharts --> subcharts behind one
umbrella chart. The table below lists the ones an operator meets first, not the full set.

| Service | Port | Protocol | Dependencies | Description |
|---------|------|----------|-------------|-------------|
| **apiserver** | 8080 | HTTP | PostgreSQL, NATS | Fleet, runtime target, alert and operator API surface |
| **platform-api** | 8080 | HTTP | PostgreSQL | 运维操作 API 入口，提交/审批/查询 |
| **operation-worker** | — | NATS | PostgreSQL, NATS | 操作状态机引擎，DAG 编排，Outbox 消费 |
| **kubernetes-provider** | 18080 | HTTP | Kubernetes API | K8s 资源管理（Deploy/Scale/Rollback） |
| **hnb-core-provider** | 18083 | HTTP | Kubernetes API, storage backend | 多角色 network/gateway/storage provider |
| **edge-provider** | 18081 | HTTP | CloudCore/KubeEdge | 边缘节点资源管理 |
| **tunnel-server** | — | NATS | NATS | Cluster agent 反向隧道与命令下发 |
| **cluster-agent** | — | gRPC | tunnel-server | 目标集群侧代理，注册与执行回传 |
| **rbac-syncer** | 8080/8081 | HTTP | PostgreSQL, K8s API | 平台 RBAC → K8s RBAC 同步 |
| **portal** | 80 | HTTP | apiserver | Web console，镜像由 `web/` 构建 |

## Prerequisites

- Go <!-- repo-facts:go_version -->1.26.0<!-- /repo-facts:go_version --> (workspace pin; individual
  module `go` directives declare their own minimum)
- PostgreSQL 16+
- NATS JetStream 2.10+
- Node 22.12+ and pnpm (Web console only)
- Docker (for container builds)

## Quick Start

```bash
# 1. Clone and enter workspace
git clone <repo>
cd hnb

# 2. Build every module under cmd/
make build

# 3. Run all unit tests
make test

# 4. Run all linters (go vet)
make lint

# 5. Build Docker images (requires Docker)
make docker

# 6. Web console (optional, pnpm workspace under web/)
cd web && pnpm install && pnpm dev
```

`make` targets are generated from `cmd/*`, so they cover every module without a
hand-maintained list. For a real deployment use `hnbctl` instead of the raw
Makefile: see [hnbctl interface](docs/deployment/hnbctl-interface.md) and the
[production lifecycle runbook](docs/runbooks/production-lifecycle.md).

## Database Setup

```bash
# Create test database
createdb hnb

# Apply forward migrations explicitly. The runner excludes every *.rollback.sql
# and stops on the first SQL error.
DATABASE_URL=postgresql:///hnb bash database/postgresql/scripts/migrate.sh

# Verify empty, repeat, legacy-upgrade, rollback, and recovery paths in an
# isolated temporary postgres:16 container.
bash database/postgresql/scripts/test-migrations.sh
```

There are <!-- repo-facts:forward_migrations -->121<!-- /repo-facts:forward_migrations -->
forward migrations (highest sequence
<!-- repo-facts:migration_max_sequence -->122<!-- /repo-facts:migration_max_sequence -->; sequence 97
is intentionally unused) and <!-- repo-facts:rollback_migrations -->92<!-- /repo-facts:rollback_migrations -->
rollback files. Not every forward migration has a rollback: a rollback exists
only where reversing the change is safe.

Docker Compose does not auto-run SQL from `/docker-entrypoint-initdb.d`.
After the `postgres` service is healthy, run the same explicit migration command
against `postgresql://hnb:hnb123@127.0.0.1:5432/hnb`.

## Integration Tests

Integration tests are gated by `HNB_TEST_POSTGRES_DSN` environment variable. They are
automatically skipped when not set.

```bash
# Run platform-api integration tests
make integration-test-platform-api

# Run operation-worker integration tests
make integration-test-operation-worker

# Run all integration tests
make integration-test
```

## Project Structure

```
hnb/
├── cmd/                          # Service entrypoints (Go modules)
│   ├── apiserver/                # Fleet/runtime/alerts API
│   ├── platform-api/             # Operation REST API
│   ├── operation-worker/         # Operation state machine engine
│   ├── kubernetes-provider/      # K8s runtime provider
│   ├── hnb-core-provider/        # network/gateway/storage provider roles
│   ├── edge-provider/            # Edge runtime provider
│   ├── tunnel-server/            # Agent reverse tunnel
│   ├── cluster-agent/            # Target-side agent
│   ├── hnbctl/                   # Install/upgrade CLI
│   └── rbac-syncer/              # RBAC sync service
├── pkg/                          # Shared libraries (Go modules)
├── staging/                      # Generated API/client/types modules
├── contracts/                    # Schema-first contracts
│   ├── openapi/                  # OpenAPI 3.1 specs
│   ├── proto/                    # Protobuf specs
│   ├── schema/                   # JSON Schema specs
│   ├── generated/                # Generated code (Go, TypeScript)
│   └── mappings/                 # Event envelope mappings
├── database/
│   └── postgresql/
│       ├── migrations/           # Forward and rollback SQL
│       └── scripts/              # migrate.sh, test-migrations.sh
├── deploy/                       # Deployment assets
│   ├── charts/hnb/               # Umbrella chart plus subcharts
│   ├── monitoring/               # Prometheus/Grafana/Loki/Tempo stack
│   ├── compat/                   # Fleet backend compatibility contract
│   ├── docker-compose/           # Local dev compose files
│   └── bom/                      # Bill of materials
├── docs/                         # Operator docs, runbooks, acceptance records
├── openspec/                     # OpenSpec governance
│   ├── specs/                    # Domain specs
│   ├── changes/                  # Active and archived changes
│   └── architecture.md           # Architecture decision records
├── scripts/                      # Tooling and gates
│   ├── repo-facts.mjs            # Generates counts used in this README
│   ├── validate-docs-facts.mjs   # Fails on documentation drift
│   ├── validate-contracts.mjs    # Contract validation gate
│   ├── validate-openspec.mjs     # OpenSpec validation gate
│   └── generate-contracts.mjs    # Code generation
├── web/                          # Web console (Vue 3, pnpm workspace)
├── go.work                       # Go workspace (all modules)
├── Makefile                      # Top-level build orchestration
└── .github/workflows/ci.yml      # GitHub Actions CI
```

The Go workspace spans <!-- repo-facts:workspace_modules -->50<!-- /repo-facts:workspace_modules -->
modules across `cmd/`, `pkg/` and `staging/`; CI and `make` iterate that tree
instead of a fixed list.

## Make Targets

| Target | Description |
|--------|-------------|
| `make build` | Build every module under `cmd/` |
| `make test` | Run all unit tests |
| `make lint` | Run `go vet` on all modules |
| `make docker` | Build Docker images for all services |
| `make integration-test` | Run PostgreSQL integration tests |
| `make build-<service>` | Build a single service (e.g., `make build-platform-api`) |
| `make test-<service>` | Test a single service |
| `make clean` | Remove build artifacts |

## Documentation facts

Counts in this file are generated, not typed:

```bash
node scripts/repo-facts.mjs            # current facts
node scripts/repo-facts.mjs --write    # refresh markers and docs/repository-facts.json
node scripts/validate-docs-facts.mjs   # fail on drift (also checks the support matrix)
```

`validate-docs-facts.mjs` additionally rejects project-tree entries that do not
exist and a supported-capability matrix that disagrees with hnbctl
`CurrentEvidence`.

## CI/CD

The CI pipeline (`.github/workflows/ci.yml`) runs on push/PR to `main`:

1. **Lint**: `go vet` + OpenSpec validation + Contract validation + documentation facts
2. **Build**: `go build` for every module under `cmd/`, `pkg/`, `staging/`
3. **Unit Test**: `go test -race` for the same module set
4. **Integration Test**: PostgreSQL 16 container + migrations + PG store tests

## OpenSpec Governance

HNB 使用 OpenSpec 进行规格驱动开发。每个变更对应一个 `openspec/changes/<name>/` 目录，
包含 proposal、design、tasks、evidence 和 specs。

Current inventory: <!-- repo-facts:openspec_specs -->38<!-- /repo-facts:openspec_specs -->
domain specs, <!-- repo-facts:active_changes -->6<!-- /repo-facts:active_changes --> active
changes and <!-- repo-facts:archived_changes -->55<!-- /repo-facts:archived_changes --> archived
changes.

```bash
# Validate all specs
node scripts/validate-openspec.mjs

# Validate contracts
npm run contracts:validate

# Bootstrap contract tools
npm run contracts:bootstrap
```

## Operator Documentation

- [Operator documentation index](docs/README.md)
- [Workload storage operator guide](docs/workload-storage-operator-guide.md)
- [Runbooks](docs/runbooks/README.md)
- [Acceptance evidence register](docs/acceptance/README.md)

## License

Internal project.
