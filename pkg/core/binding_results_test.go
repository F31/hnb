package core

import (
	"errors"
	"testing"
)

type fakeBindingResultStore struct {
	binding *ProviderBinding
	updates []ProviderPhase
	deleted bool
}

func (f *fakeBindingResultStore) GetByClusterAndProvider(clusterID, provider string) (*ProviderBinding, error) {
	if f.binding == nil || f.binding.ClusterID != clusterID || f.binding.Provider != provider {
		return nil, errors.New("not found")
	}
	clone := *f.binding
	return &clone, nil
}

func (f *fakeBindingResultStore) UpdatePhase(_ string, phase ProviderPhase, _ int, _ string) error {
	f.updates = append(f.updates, phase)
	return nil
}

func (f *fakeBindingResultStore) Delete(string) error {
	f.deleted = true
	return nil
}

func TestProviderBindingResultsAdvanceInstallAndHealthLifecycle(t *testing.T) {
	store := &fakeBindingResultStore{binding: &ProviderBinding{ID: "binding-a", ClusterID: "cluster-a", Provider: "cilium", Phase: PhaseInstalling}}
	if err := applyProviderBindingResult([]byte(`{"operation_id":"reconciler-install-cluster-a-cilium","status":"succeeded","provider":"cilium"}`), store); err != nil {
		t.Fatal(err)
	}
	if len(store.updates) != 1 || store.updates[0] != PhaseReady {
		t.Fatalf("updates = %+v", store.updates)
	}

	store.updates = nil
	if err := applyProviderBindingResult([]byte(`{"operation_id":"reconciler-install-cluster-a-cilium","status":"failed","provider":"cilium","error":"helm failed"}`), store); err != nil {
		t.Fatal(err)
	}
	if len(store.updates) != 1 || store.updates[0] != PhaseDegraded {
		t.Fatalf("updates = %+v", store.updates)
	}

	store.updates = nil
	if err := applyProviderBindingResult([]byte(`{"operation_id":"reconciler-uninstall-cluster-a-cilium","status":"succeeded","provider":"cilium"}`), store); err != nil {
		t.Fatal(err)
	}
	if !store.deleted {
		t.Fatal("successful uninstall did not delete binding")
	}
}

func TestProviderBindingResultsIgnoreUnrelatedOperations(t *testing.T) {
	store := &fakeBindingResultStore{binding: &ProviderBinding{ID: "binding-a", ClusterID: "cluster-a", Provider: "cilium"}}
	for _, operationID := range []string{
		"reconciler-health-cluster-a-cilium",
		"other-install-cluster-a-cilium",
		"reconciler-install-cluster-a-calico",
	} {
		if err := applyProviderBindingResult([]byte(`{"operation_id":"`+operationID+`","status":"succeeded","provider":"cilium"}`), store); err != nil {
			t.Fatalf("%s: %v", operationID, err)
		}
	}
	if len(store.updates) != 0 || store.deleted {
		t.Fatalf("unrelated result changed binding: updates=%+v deleted=%v", store.updates, store.deleted)
	}
}
