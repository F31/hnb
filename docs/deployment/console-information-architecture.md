# Console information architecture

- Date: 2026-11-27
- Status: implemented navigation structure (DB migration 113)
- Scope: console menu only; page capabilities remain governed by routes, RBAC and capabilities

## Top-level groups

```text
概览
基础设施
应用中心
运维中心
平台管理
```

## Final tree

```text
概览
  └─ 平台总览

基础设施
  ├─ 部署拓扑
  ├─ 集群
  ├─ 节点
  ├─ 网络
  ├─ 存储
  ├─ GSLB
  └─ 工作负载 (集群实例/命名空间/访问/配置/日志/事件)

应用中心
  ├─ 应用交付
  ├─ 单体应用
  ├─ 微服务应用
  ├─ 环境管理
  ├─ 应用市场
  ├─ 应用模板
  ├─ 服务与数据
  └─ AI 能力

运维中心
  ├─ 操作中心
  ├─ 告警中心
  ├─ 监控与 SLO
  ├─ 备份与恢复
  └─ 应用可观测

平台管理
  ├─ 系统设置
  ├─ 用户
  ├─ 角色
  ├─ 租户
  ├─ 审批
  ├─ 审计
  ├─ 扩展
  ├─ 插件市场
  └─ 安全治理
```

## Positioning

- **部署拓扑**：环境级期望状态、节点池/故障域、拓扑变更与回滚；只读快照可进入集群/节点详情。
- **集群**：Kubernetes 集群资源、版本、Provider、健康、Operation；集群详情提供接入/节点/网络/存储上下文。
- **节点**：跨集群节点运维，cordon/drain/add/remove/replace、角色/标签/污点/容量。
- **运维中心**：Operation、告警、SLO、备份恢复与应用可观测。
- **平台管理**：系统治理、身份权限、审计、插件/扩展与安全。

## No duplicate resource entry

- 不再保留“目标集群”一级菜单；Agent/enrollment/credential/connectivity 属于集群详情的“接入”或运维接入诊断。
- 不再保留“容器/服务/AI”一级菜单；其页面分别归入基础设施、应用中心和平台管理。
- 旧路由保持可达；菜单迁移不删除页面。

## Implementation

- Migration: `database/postgresql/migrations/113_console_menu_infrastructure_ops.sql`
- Rollback: `database/postgresql/migrations/113_console_menu_infrastructure_ops.rollback.sql`
- Route: `resource.topology` → `DeploymentTopologyPage`
- Page: `web/plugins/resource/src/pages/cluster-management/DeploymentTopologyPage.vue`
- Tests: `DeploymentTopologyPage.test.ts`, migration baseline test
