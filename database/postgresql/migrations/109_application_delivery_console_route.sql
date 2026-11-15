-- 109: application_delivery_console_route
-- Description: Seed the Application Delivery console route and navigation item.
-- The Portal plugin already implements ApplicationDelivery; this migration binds
-- it into DB-driven navigation so a fresh install does not need lab SQL.
-- Dependencies: 108_application_delivery_resource_names

BEGIN;

INSERT INTO console_routes (
    route_name, path, plugin_id, component_key, permission, sort_order, enabled
) VALUES (
    'application.delivery', '/application/delivery', 'application', 'ApplicationDelivery', '', 15, true
)
ON CONFLICT (route_name) DO UPDATE SET
    path = EXCLUDED.path,
    plugin_id = EXCLUDED.plugin_id,
    component_key = EXCLUDED.component_key,
    schema_id = NULL,
    permission = EXCLUDED.permission,
    enabled = true,
    sort_order = EXCLUDED.sort_order,
    updated_at = now();

INSERT INTO console_navigation_items (
    item_key, parent_key, title, icon, route_name, locale, level, sort_order, enabled
) VALUES
    ('nav.application.delivery', 'nav.application', '应用交付', 'delivery', 'application.delivery', 'zh-CN', 2, 15, true),
    ('nav.application.delivery', 'nav.application', 'Application Delivery', 'delivery', 'application.delivery', 'en-US', 2, 15, true)
ON CONFLICT (item_key, locale) DO UPDATE SET
    parent_key = EXCLUDED.parent_key,
    title = EXCLUDED.title,
    icon = EXCLUDED.icon,
    route_name = EXCLUDED.route_name,
    level = EXCLUDED.level,
    sort_order = EXCLUDED.sort_order,
    enabled = true,
    updated_at = now();

INSERT INTO console_navigation_versions (version_key, version_value) VALUES
    ('navigation', 'application-delivery-v1')
ON CONFLICT (version_key) DO UPDATE SET
    version_value = EXCLUDED.version_value,
    updated_at = now();

COMMIT;
