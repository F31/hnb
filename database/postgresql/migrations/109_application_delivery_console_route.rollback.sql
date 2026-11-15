-- Rollback: 109_application_delivery_console_route
BEGIN;
DELETE FROM console_navigation_items
WHERE item_key = 'nav.application.delivery' AND locale IN ('zh-CN', 'en-US');
DELETE FROM console_routes WHERE route_name = 'application.delivery';
INSERT INTO console_navigation_versions (version_key, version_value) VALUES
    ('navigation', 'restore-resource-plugin-market-v1')
ON CONFLICT (version_key) DO UPDATE SET
    version_value = EXCLUDED.version_value,
    updated_at = now();
COMMIT;
