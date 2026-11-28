-- Rollback: 116_node_maintenance_policies
BEGIN;
DROP TABLE IF EXISTS cluster_node_maintenance_policies;
COMMIT;
