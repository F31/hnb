package handler

import (
	"fmt"
	"strings"
)

var backupRestoreSteps = map[string]backupPlanStep{
	backupComponentEtcd: {
		ID: "restore-etcd", Component: backupComponentEtcd, Action: "restore",
		Description: "Restore the etcd snapshot to the recovery control plane and verify revision and API health.",
	},
	backupComponentPostgres: {
		ID: "restore-postgres", Component: backupComponentPostgres, Action: "restore",
		Description: "Restore PostgreSQL into a new database, replay WAL, and verify the migration ledger and row counts.",
	},
	backupComponentNATS: {
		ID: "restore-nats", Component: backupComponentNATS, Action: "restore",
		Description: "Restore JetStream stream and consumer state and verify consumer sequences.",
	},
	backupComponentHarbor: {
		ID: "restore-harbor", Component: backupComponentHarbor, Action: "restore",
		Description: "Restore Harbor PostgreSQL, Redis, and object storage, then verify registry manifest digests.",
	},
}

type backupRestorePlan struct {
	Status          string            `json:"status"`
	BackupFile      string            `json:"backupFile"`
	SourceCluster   string            `json:"sourceCluster"`
	TargetNamespace string            `json:"targetNamespace"`
	Components      []string          `json:"components"`
	Steps           []backupPlanStep  `json:"steps"`
	Checks          []backupPlanCheck `json:"checks"`
}

func orderedBackupComponents(components []string, steps map[string]backupPlanStep) ([]string, error) {
	seen := map[string]bool{}
	for _, raw := range components {
		component := strings.TrimSpace(strings.ToLower(raw))
		if steps[component].ID == "" {
			return nil, fmt.Errorf("unsupported backup component %q", raw)
		}
		seen[component] = true
	}
	if len(seen) == 0 {
		return nil, fmt.Errorf("at least one backup component is required")
	}
	ordered := make([]string, 0, len(seen))
	for _, component := range backupComponentOrder {
		if seen[component] {
			ordered = append(ordered, component)
		}
	}
	return ordered, nil
}

func buildRestorePlan(components []string, backupFile, sourceCluster, backupStatus, targetNamespace string) (backupRestorePlan, error) {
	if strings.TrimSpace(targetNamespace) == "" {
		return backupRestorePlan{}, fmt.Errorf("target namespace is required")
	}
	ordered, err := orderedBackupComponents(components, backupRestoreSteps)
	if err != nil {
		return backupRestorePlan{}, err
	}
	checks := []backupPlanCheck{
		{ID: "backup-succeeded", Status: "pass", Message: "Backup file completed successfully."},
		{ID: "target-namespace", Status: "pass", Message: "Restore target namespace is set."},
	}
	status := "ready"
	if backupStatus != "success" {
		status = "blocked"
		checks[0].Status = "blocked"
		checks[0].Message = "Backup file is not successful; restore must not start."
	}
	steps := make([]backupPlanStep, 0, len(ordered))
	for _, component := range ordered {
		steps = append(steps, backupRestoreSteps[component])
	}
	return backupRestorePlan{
		Status: status, BackupFile: backupFile, SourceCluster: sourceCluster,
		TargetNamespace: targetNamespace, Components: ordered, Steps: steps, Checks: checks,
	}, nil
}
