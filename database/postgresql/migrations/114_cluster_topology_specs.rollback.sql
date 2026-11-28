-- Rollback: 114_cluster_topology_specs
BEGIN;
DROP TABLE IF EXISTS cluster_topology_specs;
COMMIT;
