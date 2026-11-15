# Gateway 公网入口、Portal delivery seed 与 HLVM collector/SMART（2026-11-13）

- 状态：**passed（lab 公网入口/Gateway/应用路由）**；Portal seed 与 HLVM
  collector 已实测。独立目标、离线 bundle、外部 backing 不在本报告范围。

## 1. Gateway / 公网入口

- 安装 Traefik `3.7.18`（Chart `42.4.0`，镜像
  `ghcr.nju.edu.cn/traefik/traefik:v3.7.18@sha256:9c437ac4…`），DaemonSet +
  `hostPort 80/443`；Gateway API CRD `v1.6.3`；`GatewayClass/traefik` Accepted，
  `hnb-app/hnb-gateway` Programmed，`HTTPRoute` Accepted/ResolvedRefs。
- Portal 通过 Traefik 公网入口（catch-all Ingress）验证：
  `http://117.50.198.124/` 200，`https://117.50.198.124/` 200（默认 self-signed），
  `POST /api/v1/auth/login` 200 且返回 token。`*.sslip.io`/`nip.io` SNI 被云
  侧过滤，因此公网域名探针使用 `demo.117.50.198.124`/`ha2.117.50.198.124`
  的 Host/SNI，真实受信 DNS/TLS 仍待提供。
- 通过 HNB 应用动作真实验证 HTTPRoute：binding
  `9aa873d1-eb13-431b-ae64-e5b74411cd07`，Operation
  `424f94b3-eec6-4aee-9061-defe52d52cfc`（deploy + service.deploy +
  httproute.deploy）succeeded；目标 `hnb-app/ha-gateway-probe2` 1/1，
  公网 `Host: ha2.117.50.198.124` HTTP 200。前一次失败
  `ha-gateway-probe` 暴露 provider executor RBAC 缺少 `get gateways`，已在
  chart `executor-rbac.yaml` 和现场 Role 补齐后重跑成功。

## 2. Portal delivery 产品 seed

- 新迁移 `109_application_delivery_console_route.sql`（checksum
  `64b8bd1e730f3f0fdb2cc82399037363db226a517d5847109c24fda629e627df`）插入
  `console_routes.application.delivery`（`/application/delivery`、
  `ApplicationDelivery`、sort 15）与 `nav.application.delivery` 双语导航，
  并推进 `console_navigation_versions.navigation=application-delivery-v1`。
- 云 HNB 已应用并写入 `platform_schema_migrations(109)`；查询确认 route/nav
  存在。该 seed 已进入 0.1.10 lock/chart 迁移物料，不再依赖 lab SQL。

## 3. HLVM collector / SMART

- 为三节点 `vdc` 建 `NodeDisk`：`vdc-187`/`vdc-153`/`vdc-202`，
  `device.path=/dev/vdc`，`wipePolicy=none`；设备插件已排除 `vdb`（HLVM VG），
  每节点 `hlvm.io/disk=1`。
- collector Pod `hlvm-collector-…` 3/3 Ready；端口 `9105/metrics` 返回
  `storage_agent_heartbeat=1`、`storage_disk_capacity_bytes=42949672960`、
  `storage_disk_smart_health{device="vdc"}=0`。云主机 `vdc` 为 virtio，未提供
  可用 SMART 数据，`0` 按文档表示未知/回退，不能当作“磁盘健康”。
- 结论：collector 授权、盘位保护、指标端点和生命周期在真机通过；真实
  SMART 数值（温度/介质错误）受 virtio 限制，未声称通过。
