# HNB in-cluster HA 真机故障演练（2026-11-13）

- 状态：**passed（LiteHA / in-cluster-ha，真机 3 控制面）**。
- 环境：3 台云主机原地扩为 3 control-plane + worker；etcd 3 成员；Kubernetes
  `v1.36.6`；HLVM `v0.1.0-preview.5` + TopoLVM `0.42.0`，SC `hlvm-b`。
- 物料：HNB `0.1.9`（Chart `0.1.9`）；CloudNativePG `1.24.1`（CRD + operator）；
  PostgreSQL operand `16.6`（`ghcr.nju.edu.cn/cloudnative-pg/postgresql:16.6@sha256:53be6d72…`）；
  NATS `2.11.1-scratch`。Chart 使用 in-cluster-ha：CNPG 3 实例 + JetStream 3 节点。
- 数据迁移：停写后从单实例 PostgreSQL 以 `pg_dump -Fc` 导出三个 plane
  （`hnb_platform`/`hnb_market`/`hnb_artifact`），恢复到 CNPG primary 的同名库；
  恢复后 public 表数分别为 136/134/134；原有 delivery bindings
  `a935e1e9…`（Ready）与 `73a89f53…`（Deleted）和目标行保留。
- 数据库拓扑：CNPG `3/3` Ready，primary 经历 `postgresql-1 → postgresql-2`；
  `postgresql` 写服务通过 `cnpg.io/instanceRole=primary` 指向当前主库。
- PostgreSQL 主实例故障：在 `postgresql-1` 上删除 Pod 后，CNPG 在
  **15,851 ms** 内完成新主 `postgresql-2` 提升并恢复 3/3；failover 前写入的
  `ha_probe` 行在故障后仍可读，已提交行 RPO=0；HNB 公网 API 登录 200。
- JetStream 节点故障：删除 `nats-0` 后保留节点继续服务，StatefulSet 在
  **12,523 ms** 内恢复 3/3；HNB 公网 API 登录 200；JetStream 仍有 2 个 stream。
- 修复：CloudNativePG 需要 CNPG operand 镜像（普通 `postgres:16` 的 UID 不匹配）；
  initdb 早于 managed roles，故 Chart 增加只使用各 plane 自身登录（`CREATEDB`）
  的幂等 `postgresql-bootstrap-dbs-v1` Job，创建数据库；`postgresql` Service
  保持既有 DSN 契约。
- `hnbctl 0.1.10` 升级路径：`Minimal -> LiteHA`、`backing=in-cluster-ha`、
  `control-node-count=3`、`operator-ready=true` 的 plan `authorized=true`；
  `--execute` run `35d5a7d65b93924285e1cae2e46eb31b` succeeded，阶段
  `preflight/backup/data-plane-rebacking/database-migration/platform-release/platform-verified`
  全部通过。迁移 109（application delivery console route）已写入
  `platform_schema_migrations` 并保留；升级后 HNB 34 Running、目标 `FRESH
  gen3/rev62`、Portal 公网 API 登录 200、Gateway 外部探针 200。
- 边界：这是 3×2C/4GiB lab，不是生产容量或跨 AZ 的 RTO/RPO 承诺；NATS 只删除
  一个节点、未做持久 stream 的业务写入 SLO；备份/恢复、etcd 故障、跨域 RPO
  仍按 S7/DR 范围另测。Operator CRD 作为安装前置由 pinned release 应用。
  Portal/HNB 公网 TLS 当前为 self-signed 或 Traefik 默认证书，不是受信 CA。
