package handler

const (
	backupComponentEtcd     = "etcd"
	backupComponentPostgres = "postgres"
	backupComponentNATS     = "nats"
	backupComponentHarbor   = "harbor"
)

var backupComponentOrder = []string{backupComponentEtcd, backupComponentPostgres, backupComponentNATS, backupComponentHarbor}

var backupComponentSteps = map[string]backupPlanStep{
	backupComponentEtcd: {
		ID: "etcd-snapshot", Component: backupComponentEtcd, Action: "snapshot",
		Description: "Create an etcd snapshot, record the revision, and verify the snapshot digest.",
	},
	backupComponentPostgres: {
		ID: "postgres-basebackup", Component: backupComponentPostgres, Action: "basebackup",
		Description: "Take a PostgreSQL base backup with a WAL boundary and record the start LSN.",
	},
	backupComponentNATS: {
		ID: "nats-jetstream-snapshot", Component: backupComponentNATS, Action: "snapshot",
		Description: "Snapshot JetStream stream and consumer metadata after pausing consumers.",
	},
	backupComponentHarbor: {
		ID: "harbor-metadata", Component: backupComponentHarbor, Action: "metadata",
		Description: "Back up Harbor PostgreSQL, Redis, object storage, and registry metadata; verify manifest digests.",
	},
}

type backupPlanStep struct {
	ID          string `json:"id"`
	Component   string `json:"component"`
	Action      string `json:"action"`
	Description string `json:"description"`
}

type backupPlanCheck struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

type backupPlanResult struct {
	Status     string               `json:"status"`
	Components []string             `json:"components"`
	Repository backupRepositoryItem `json:"repository"`
	Steps      []backupPlanStep     `json:"steps"`
	Checks     []backupPlanCheck    `json:"checks"`
}

func buildBackupPlan(components []string, repository backupRepositoryItem) (backupPlanResult, error) {
	ordered, err := orderedBackupComponents(components, backupComponentSteps)
	if err != nil {
		return backupPlanResult{}, err
	}
	checks := []backupPlanCheck{{
		ID: "repository-available", Status: "pass",
		Message: "Backup repository is available.",
	}}
	status := "ready"
	if repository.Availability != "available" {
		status = "blocked"
		checks[0].Status = "blocked"
		checks[0].Message = "Backup repository is unavailable; resolve it before running this plan."
	}
	steps := make([]backupPlanStep, 0, len(ordered))
	for _, component := range ordered {
		steps = append(steps, backupComponentSteps[component])
	}
	return backupPlanResult{Status: status, Components: ordered, Repository: repository, Steps: steps, Checks: checks}, nil
}
