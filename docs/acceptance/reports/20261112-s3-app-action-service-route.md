# S3 应用 action 自动创建 Service/HTTPRoute（0.1.6，2026-11-12）

- 状态：**partial（lab）**。apiserver action 现在可在一次 Operation 中创建/删除
  Deployment + Service + HTTPRoute；仍未进入正式 release lock，binding 仍为 lab SQL。
- apiserver：`harbor.hnb.local/hnb/apiserver:0.1.6`，digest `sha256:5a6473e1…`。
- 环境：管理集群（0.1.2/0.1.3 原地，provider 0.1.4）+ 目标 `hnb-s4-target` + Traefik Gateway。

## 1. 代码变更

- `cmd/apiserver/internal/handler/application_actions.go`：
  - action 请求新增 `hostname`、`gatewayName`、`gatewayNamespace`、`gatewaySectionName`、`servicePort`；
  - deploy 在 binding 有 `service_name`/`ingress_name` 时追加 `service.deploy` 与 `httproute.deploy`；
  - delete 追加 `service.delete`/`httproute.delete`；
  - upgrade/rollback 保持单步，不改已有 Service/HTTPRoute。
- 单测：`application_actions_steps_test.go`（deploy 3 步/无 route/无 service、delete 3 步、upgrade 单步）。

## 2. Deploy（Operation 818247fc-329b-484f-a05f-17cf955e41d1）

- binding `f5c841b4-ad9d-4808-971a-cf781f3c2b0d`（workload `demo-route2`，
  service/ingress 同名）。
- 3/3 steps succeeded：application deploy、application service deploy、application httproute deploy。
- 目标：Deployment `demo-route2` 1/1、Service `demo-route2` ClusterIP、HTTPRoute `demo-route2`
  `Accepted=True`/`ResolvedRefs=True`。
- 外部：`GET http://172.20.0.3:30080/`（Host `app-route2.hnb.test`）→ **200**。

## 3. Delete（Operation b2dbe385-5185-4be1-bd65-506c172c4e9a）

- 初始 `pending_approval`；批准后 3/3 steps succeeded：
  application delete、service delete、httproute delete。
- Deployment 变 `0/0` 墓碑；Service/HTTPRoute 删除；外部入口 **404**。

## 4. 调度缺口（已在 worker 0.1.7 修复）

- 首版给 service/httproute 步骤加 `dependsOn` 后，deploy 步骤成功但后续步骤长期 `pending`
  （worker 未在步骤完成后重新调度依赖步骤）。
- worker 0.1.7 已修复：步骤成功后派发依赖步骤的 step-requested 事件；apiserver 0.1.7 恢复 `dependsOn`。
- live 验证：deploy `de768afa…` / delete `36403bd9…` 均 3/3，外部 200→404。详见
  `20261112-worker-dag-dispatch-fix.md`。

## 5. 未闭环

- apiserver 0.1.6 是独立镜像，未进入 0.1.5/0.1.6 release lock/Chart/conformance。
- binding 仍由 lab SQL 创建；Operation 未回写 binding status/UID/水位。
- Traefik 手工部署、NodePort 入口；无公共 DNS/TLS。
- 0.1.x 干净安装与 S2 3.5 跨租户未在 0.1.6 重跑。
