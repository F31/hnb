-- Rollback: 113_console_menu_infrastructure_ops
BEGIN;

DELETE FROM console_navigation_items
WHERE item_key IN (
    'nav.home.overview', 'nav.infrastructure.topology', 'nav.operations.operations',
    'nav.operations.alerts', 'nav.operations.slo', 'nav.operations.backup'
);
DELETE FROM console_navigation_items WHERE item_key = 'nav.operations';

DELETE FROM console_routes
WHERE route_name IN (
    'resource.topology', 'resource.operations', 'resource.alerts',
    'resource.backup-restore', 'observability.slo'
);

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '首页' ELSE 'Home' END,
    route_name = 'dashboard.overview', sort_order = 10, updated_at = now()
WHERE item_key = 'nav.home';

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '应用' ELSE 'Applications' END, sort_order = 20, updated_at = now()
WHERE item_key = 'nav.application';

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '资源' ELSE 'Resources' END, sort_order = 40, updated_at = now()
WHERE item_key = 'nav.resource';

UPDATE console_navigation_items
SET title = CASE locale WHEN 'zh-CN' THEN '系统' ELSE 'System' END, sort_order = 70, updated_at = now()
WHERE item_key = 'nav.system';

UPDATE console_navigation_items
SET parent_key = NULL, level = 1, sort_order = 30, enabled = true, updated_at = now()
WHERE item_key = 'nav.container';
UPDATE console_navigation_items
SET parent_key = NULL, level = 1, sort_order = 50, enabled = true,
    title = CASE locale WHEN 'zh-CN' THEN '服务' ELSE 'Services' END,
    updated_at = now()
WHERE item_key = 'nav.service';
UPDATE console_navigation_items
SET parent_key = NULL, level = 1, sort_order = 60, enabled = true,
    title = CASE locale WHEN 'zh-CN' THEN 'AI' ELSE 'AI' END,
    updated_at = now()
WHERE item_key = 'nav.ai';

UPDATE console_navigation_items
SET parent_key = 'nav.container', level = 2, sort_order = 10, icon = 'cluster',
    title = CASE locale WHEN 'zh-CN' THEN '集群实例' ELSE 'Cluster Instances' END,
    updated_at = now()
WHERE item_key = 'nav.container.instances';
UPDATE console_navigation_items SET level = 3 WHERE parent_key = 'nav.container.instances';

UPDATE console_navigation_items
SET parent_key = 'nav.container', level = 2, sort_order = 20, icon = 'security', updated_at = now()
WHERE item_key = 'nav.container.security';
UPDATE console_navigation_items SET level = 3 WHERE parent_key = 'nav.container.security';

UPDATE console_navigation_items SET level = 2 WHERE parent_key = 'nav.service';

UPDATE console_navigation_items SET level = 2 WHERE parent_key = 'nav.ai';

UPDATE console_navigation_items
SET parent_key = 'nav.application', level = 2, sort_order = 60,
    title = CASE locale WHEN 'zh-CN' THEN '可观测' ELSE 'Observability' END,
    updated_at = now()
WHERE item_key = 'nav.application.observability';
UPDATE console_navigation_items SET level = 3 WHERE parent_key = 'nav.application.observability';

UPDATE console_navigation_items
SET parent_key = 'nav.resource', level = 2, sort_order = 70, updated_at = now()
WHERE item_key = 'nav.resource.plugin-market';

INSERT INTO console_navigation_versions (version_key, version_value) VALUES
    ('navigation', 'application-delivery-v1')
ON CONFLICT (version_key) DO UPDATE SET version_value = EXCLUDED.version_value, updated_at = now();

COMMIT;
