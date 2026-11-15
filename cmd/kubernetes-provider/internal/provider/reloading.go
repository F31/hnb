package provider

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type targetStamp struct {
	modTime time.Time
	size    int64
}

// ReloadingMultiExecutor periodically rebuilds target clients when the mounted
// kubeconfig file changes. It keeps the default cluster client and the same
// target routing contract as MultiExecutor.
type ReloadingMultiExecutor struct {
	defaultExecutor ExecutorAPI
	defaultTargetID string
	defaultTenantID string
	tenantIsolation bool
	dir             string
	build           func(path string) (ExecutorAPI, error)

	mu            sync.RWMutex
	targets       map[string]ExecutorAPI
	tenantTargets map[string]ExecutorAPI
	stamps        map[string]targetStamp
}

func NewReloadingMultiExecutor(defaultExecutor ExecutorAPI, defaultTargetID, defaultTenantID string, tenantIsolation bool, dir string, build func(path string) (ExecutorAPI, error)) *ReloadingMultiExecutor {
	return &ReloadingMultiExecutor{
		defaultExecutor: defaultExecutor,
		defaultTargetID: defaultTargetID,
		defaultTenantID: defaultTenantID,
		tenantIsolation: tenantIsolation,
		dir:             dir,
		build:           build,
		targets:         make(map[string]ExecutorAPI),
		tenantTargets:   make(map[string]ExecutorAPI),
		stamps:          make(map[string]targetStamp),
	}
}

func (m *ReloadingMultiExecutor) Execute(ctx context.Context, execution ExecutionContext) (Result, error) {
	if err := m.refresh(); err != nil {
		return Result{}, err
	}
	targetID, hasTarget := execution.Inputs["target_id"]
	if !hasTarget || strings.TrimSpace(fmt.Sprint(targetID)) == "" {
		if m.defaultExecutor == nil {
			return Result{}, invalid("target_id is required when no default cluster is configured")
		}
		return m.defaultExecutor.Execute(ctx, execution)
	}
	parsed, err := uuid.Parse(strings.TrimSpace(fmt.Sprint(targetID)))
	if err != nil || parsed.String() != strings.TrimSpace(fmt.Sprint(targetID)) {
		return Result{}, invalid("target_id must be a canonical UUID")
	}
	canonical := parsed.String()
	tenantID := strings.TrimSpace(execution.TenantID)
	m.mu.RLock()
	executor := m.tenantTargets[targetKey(canonical, tenantID)]
	if executor == nil && (tenantID == m.defaultTenantID || !m.tenantIsolation) {
		executor = m.targets[canonical]
	}
	m.mu.RUnlock()
	if executor == nil && m.defaultExecutor != nil && canonical == m.defaultTargetID && (tenantID == m.defaultTenantID || !m.tenantIsolation) {
		executor = m.defaultExecutor
	}
	if executor == nil {
		if m.tenantIsolation && tenantID != m.defaultTenantID {
			return Result{}, invalid("target %q has no credential for tenant %q", canonical, tenantID)
		}
		return Result{}, invalid("target %q is not configured on this provider", canonical)
	}
	capacity := len(execution.Inputs) - 1
	if capacity < 0 {
		capacity = 0
	}
	inputs := make(map[string]any, capacity)
	for key, value := range execution.Inputs {
		if key != "target_id" {
			inputs[key] = value
		}
	}
	execution.Inputs = inputs
	return executor.Execute(ctx, execution)
}

func (m *ReloadingMultiExecutor) refresh() error {
	if m.dir == "" {
		return nil
	}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return fmt.Errorf("read target kubeconfig directory: %w", err)
	}
	seen := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		targetID := entry.Name()
		parsed, err := uuid.Parse(targetID)
		if err != nil || parsed.String() != targetID {
			continue
		}
		seen[targetID] = true
		m.reloadFile(targetID, filepath.Join(m.dir, targetID, "kubeconfig"), false, "")
		tenantRoot := filepath.Join(m.dir, targetID, "tenants")
		tenantEntries, err := os.ReadDir(tenantRoot)
		if err != nil {
			continue
		}
		for _, tenantEntry := range tenantEntries {
			if !tenantEntry.IsDir() {
				continue
			}
			tenantID := tenantEntry.Name()
			m.reloadFile(targetID, filepath.Join(tenantRoot, tenantID, "kubeconfig"), true, tenantID)
		}
	}
	m.mu.Lock()
	for targetID := range m.targets {
		if !seen[targetID] {
			delete(m.targets, targetID)
			delete(m.stamps, targetID)
			for key := range m.tenantTargets {
				if strings.HasPrefix(key, targetKey(targetID, "")) {
					delete(m.tenantTargets, key)
					delete(m.stamps, key)
				}
			}
		}
	}
	m.mu.Unlock()
	return nil
}

func (m *ReloadingMultiExecutor) reloadFile(targetID, path string, tenant bool, tenantID string) {
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	key := targetID
	if tenant {
		key = targetKey(targetID, tenantID)
	}
	stamp := targetStamp{modTime: info.ModTime(), size: info.Size()}
	m.mu.RLock()
	oldStamp, known := m.stamps[key]
	_, hasExecutor := m.targets[key]
	if tenant {
		_, hasExecutor = m.tenantTargets[key]
	}
	m.mu.RUnlock()
	if known && hasExecutor && oldStamp == stamp {
		return
	}
	executor, err := m.build(path)
	if err != nil {
		return
	}
	m.mu.Lock()
	if tenant {
		m.tenantTargets[key] = executor
	} else {
		m.targets[key] = executor
	}
	m.stamps[key] = stamp
	m.mu.Unlock()
}

func targetKey(targetID, tenantID string) string {
	return targetID + "\x00" + tenantID
}
