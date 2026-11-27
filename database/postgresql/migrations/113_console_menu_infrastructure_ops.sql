-- 113: console_menu_infrastructure_ops
-- Description: Rework DB-driven navigation into the production foundation IA:
--   Overview / Infrastructure / Application Center / Operations Center / Platform.
--   Existing pages are reparented, not deleted; routes without prior DB entries
--   are registered here. Rollback restores the legacy tree.

BEGIN;

-- Top-level groups -----------------------------------------------------------------
UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '概览' ELSE 'Overview' END,
    route_name = NULL, sort_order = 10, updated_at = now()
WHERE item_key = 'nav.home';

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '应用中心' ELSE 'Application Center' END,
    sort_order = 20, updated_at = now()
WHERE item_key = 'nav.application';

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '基础设施' ELSE 'Infrastructure' END,
    sort_order = 30, updated_at = now()
WHERE item_key = 'nav.resource';

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '平台管理' ELSE 'Platform' END,
    sort_order = 50, updated_at = now()
WHERE item_key = 'nav.system';

INSERT INTO console_navigation_items (
    item_key, parent_key, title, icon, route_name, permission, capability, locale, level, sort_order, enabled
) VALUES
    ('nav.operations', NULL, '运维中心', 'operations', NULL, '', '', 'zh-CN', 1, 40, true),
    ('nav.operations', NULL, 'Operations Center', 'operations', NULL, '', '', 'en-US', 1, 40, true)
ON CONFLICT (item_key, locale) DO UPDATE SET
    parent_key = EXCLUDED.parent_key, title = EXCLUDED.title, icon = EXCLUDED.icon,
    route_name = EXCLUDED.route_name, level = EXCLUDED.level,
    sort_order = EXCLUDED.sort_order, enabled = true, updated_at = now();

-- Retire the old top-level containers/services/AI groups. Their child pages are
-- reparented below so no route becomes orphaned or inaccessible.
UPDATE console_navigation_items
SET enabled = false, updated_at = now()
WHERE item_key = 'nav.container';

-- Infrastructure ------------------------------------------------------------------
UPDATE console_navigation_items
SET parent_key = 'nav.resource', level = 2, sort_order = 15, icon = 'workload',
    title = CASE locale WHEN 'zh-CN' THEN '工作负载' ELSE 'Workloads' END,
    updated_at = now()
WHERE item_key = 'nav.container.instances';

UPDATE console_navigation_items
SET level = 3
WHERE parent_key = 'nav.container.instances';

-- Operations ----------------------------------------------------------------------
UPDATE console_navigation_items
SET parent_key = 'nav.operations', level = 2, sort_order = 50,
    title = CASE locale WHEN 'zh-CN' THEN '应用可观测' ELSE 'Application Observability' END,
    updated_at = now()
WHERE item_key = 'nav.application.observability';

UPDATE console_navigation_items
SET level = 3
WHERE parent_key = 'nav.application.observability';

-- Application Center --------------------------------------------------------------
UPDATE console_navigation_items
SET parent_key = 'nav.application', level = 2, sort_order = 80, enabled = true, title = CASE locale WHEN 'zh-CN' THEN '服务与数据' ELSE 'Services & Data' END, updated_at = now()
WHERE item_key = 'nav.service';

UPDATE console_navigation_items
SET level = 3
WHERE parent_key = 'nav.service';

UPDATE console_navigation_items
SET parent_key = 'nav.application', level = 2, sort_order = 90, enabled = true, title = CASE locale WHEN 'zh-CN' THEN 'AI 能力' ELSE 'AI Capabilities' END, updated_at = now()
WHERE item_key = 'nav.ai';

UPDATE console_navigation_items
SET level = 3
WHERE parent_key = 'nav.ai';

-- Platform ------------------------------------------------------------------------
UPDATE console_navigation_items
SET parent_key = 'nav.system', level = 2, sort_order = 75, updated_at = now()
WHERE item_key = 'nav.resource.plugin-market';

UPDATE console_navigation_items
SET parent_key = 'nav.system', level = 2, sort_order = 80, title = CASE locale WHEN 'zh-CN' THEN '安全治理' ELSE 'Security' END, updated_at = now()
WHERE item_key = 'nav.container.security';

UPDATE console_navigation_items
SET level = 3
WHERE parent_key = 'nav.container.security';

-- New routes ----------------------------------------------------------------------
INSERT INTO console_routes (
    route_name, path, plugin_id, component_key, schema_id, permission, capability,
    redirect_to, sort_order, enabled
) VALUES
    ('resource.topology', '/resource/topology', 'resource', 'DeploymentTopologyPage', NULL, 'cluster:list', '', NULL, 5, true),
    ('resource.operations', '/resource/operations', 'resource', 'OperationList', NULL, 'operation:list', '', NULL, 20, true),
    ('resource.alerts', '/resource/alerts', 'resource', 'AlertCenterPage', NULL, 'alert:list', '', NULL, 30, true),
    ('resource.backup-restore', '/resource/backup-restore', 'resource', 'BackupRestorePage', NULL, 'cluster:read', '', NULL, 80, true),
    ('observability.slo', '/observability/slo', 'dashboard', 'SloDashboard', NULL, 'cluster:list', '', NULL, 20, true)
ON CONFLICT (route_name) DO UPDATE SET
    path = EXCLUDED.path, plugin_id = EXCLUDED.plugin_id,
    component_key = EXCLUDED.component_key, schema_id = NULL,
    permission = EXCLUDED.permission, capability = EXCLUDED.capability,
    redirect_to = EXCLUDED.redirect_to, sort_order = EXCLUDED.sort_order,
    enabled = true, updated_at = now();

-- New navigation items -------------------------------------------------------------
INSERT INTO console_navigation_items (
    item_key, parent_key, title, icon, route_name, permission, capability, locale, level, sort_order, enabled
) VALUES
    ('nav.home.overview', 'nav.home', '平台总览', 'dashboard', 'dashboard.overview', '', '', 'zh-CN', 2, 10, true),
    ('nav.home.overview', 'nav.home', 'Platform Overview', 'dashboard', 'dashboard.overview', '', '', 'en-US', 2, 10, true),
    ('nav.infrastructure.topology', 'nav.resource', '部署拓扑', 'topology', 'resource.topology', 'cluster:list', '', 'zh-CN', 2, 5, true),
    ('nav.infrastructure.topology', 'nav.resource', 'Deployment Topology', 'topology', 'resource.topology', 'cluster:list', '', 'en-US', 2, 5, true),
    ('nav.operations.operations', 'nav.operations', '操作中心', 'operation', 'resource.operations', 'operation:list', '', 'zh-CN', 2, 10, true),
    ('nav.operations.operations', 'nav.operations', 'Operation Center', 'operation', 'resource.operations', 'operation:list', '', 'en-US', 2, 10, true),
    ('nav.operations.alerts', 'nav.operations', '告警中心', 'alert', 'resource.alerts', 'alert:list', '', 'zh-CN', 2, 20, true),
    ('nav.operations.alerts', 'nav.operations', 'Alert Center', 'alert', 'resource.alerts', 'alert:list', '', 'en-US', 2, 20, true),
    ('nav.operations.slo', 'nav.operations', '监控与 SLO', 'monitor', 'observability.slo', 'cluster:list', '', 'zh-CN', 2, 30, true),
    ('nav.operations.slo', 'nav.operations', 'Monitoring & SLO', 'monitor', 'observability.slo', 'cluster:list', '', 'en-US', 2, 30, true),
    ('nav.operations.backup', 'nav.operations', '备份与恢复', 'backup', 'resource.backup-restore', 'cluster:read', '', 'zh-CN', 2, 40, true),
    ('nav.operations.backup', 'nav.operations', 'Backup & Restore', 'backup', 'resource.backup-restore', 'cluster:read', '', 'en-US', 2, 40, true)
ON CONFLICT (item_key, locale) DO UPDATE SET
    parent_key = EXCLUDED.parent_key, title = EXCLUDED.title, icon = EXCLUDED.icon,
    route_name = EXCLUDED.route_name, permission = EXCLUDED.permission,
    capability = EXCLUDED.capability, level = EXCLUDED.level,
    sort_order = EXCLUDED.sort_order, enabled = true, updated_at = now();

-- Stable ordering inside the new groups.
UPDATE console_navigation_items SET sort_order = 40, updated_at = now() WHERE item_key = 'nav.resource.network';
UPDATE console_navigation_items SET sort_order = 50, updated_at = now() WHERE item_key = 'nav.resource.storage';
UPDATE console_navigation_items SET sort_order = 60, updated_at = now() WHERE item_key = 'nav.resource.gslb';
UPDATE console_navigation_items SET sort_order = 70, updated_at = now() WHERE item_key = 'nav.container.instances';
UPDATE console_navigation_items SET sort_order = 60, updated_at = now() WHERE item_key = 'nav.service';
UPDATE console_navigation_items SET sort_order = 70, updated_at = now() WHERE item_key = 'nav.ai';

INSERT INTO console_navigation_versions (version_key, version_value) VALUES
    ('navigation', 'production-foundation-menu-v1')
ON CONFLICT (version_key) DO UPDATE SET version_value = EXCLUDED.version_value, updated_at = now();

COMMIT;
