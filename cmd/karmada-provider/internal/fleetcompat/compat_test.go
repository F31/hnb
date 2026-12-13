package fleetcompat

import (
	"errors"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func resources(groupVersion string, names ...string) *metav1.APIResourceList {
	list := &metav1.APIResourceList{GroupVersion: groupVersion}
	for _, name := range names {
		list.APIResources = append(list.APIResources, metav1.APIResource{Name: name})
	}
	return list
}

func karmadaSurface() []*metav1.APIResourceList {
	return []*metav1.APIResourceList{
		resources("policy.karmada.io/v1alpha1", "propagationpolicies"),
		resources("cluster.karmada.io/v1alpha1", "clusters"),
	}
}

func TestVerifyAcceptsDeclaredKarmadaSurface(t *testing.T) {
	report, err := Verify(BackendKarmada, karmadaSurface())
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.State != StateSupportedWithLimits {
		t.Fatalf("state = %q, want %q", report.State, StateSupportedWithLimits)
	}
	want := []string{"policy.karmada.io/v1alpha1", "cluster.karmada.io/v1alpha1"}
	if len(report.Served) != len(want) {
		t.Fatalf("served = %v, want %v", report.Served, want)
	}
	for i := range want {
		if report.Served[i] != want[i] {
			t.Fatalf("served = %v, want %v", report.Served, want)
		}
	}
	if len(report.UntestedServed) != 0 {
		t.Fatalf("untestedServed = %v, want empty", report.UntestedServed)
	}
}

func TestVerifyWarnsWhenUntestedVersionIsAlsoServed(t *testing.T) {
	lists := append(karmadaSurface(), resources("policy.karmada.io/v1alpha2", "propagationpolicies"))
	report, err := Verify(BackendKarmada, lists)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if len(report.UntestedServed) != 1 || report.UntestedServed[0] != "policy.karmada.io/v1alpha2" {
		t.Fatalf("untestedServed = %v, want [policy.karmada.io/v1alpha2]", report.UntestedServed)
	}
}

func TestVerifyRejectsMissingClusterAPI(t *testing.T) {
	lists := []*metav1.APIResourceList{resources("policy.karmada.io/v1alpha1", "propagationpolicies")}
	_, err := Verify(BackendKarmada, lists)
	if !IsReason(err, ReasonAPIMissing) {
		t.Fatalf("err = %v, want %s", err, ReasonAPIMissing)
	}
	if !strings.Contains(err.Error(), "cluster.karmada.io/v1alpha1") {
		t.Fatalf("err detail must name the missing API: %v", err)
	}
}

func TestVerifyRejectsServedGroupWithoutRequiredResource(t *testing.T) {
	lists := []*metav1.APIResourceList{
		resources("policy.karmada.io/v1alpha1", "clusterpropagationpolicies"),
		resources("cluster.karmada.io/v1alpha1", "clusters"),
	}
	_, err := Verify(BackendKarmada, lists)
	if !IsReason(err, ReasonAPIMissing) {
		t.Fatalf("err = %v, want %s", err, ReasonAPIMissing)
	}
	if !strings.Contains(err.Error(), "propagationpolicies") {
		t.Fatalf("err detail must name the missing resource: %v", err)
	}
}

func TestVerifyRejectsUntestedOnlyVersion(t *testing.T) {
	lists := []*metav1.APIResourceList{
		resources("policy.karmada.io/v1alpha2", "propagationpolicies"),
		resources("cluster.karmada.io/v1alpha1", "clusters"),
	}
	_, err := Verify(BackendKarmada, lists)
	if !IsReason(err, ReasonVersionUntested) {
		t.Fatalf("err = %v, want %s", err, ReasonVersionUntested)
	}
	if !strings.Contains(err.Error(), "v1alpha2") {
		t.Fatalf("err detail must name the untested version: %v", err)
	}
}

func TestVerifyRejectsUnsupportedBackendEvenWhenItsAPIsExist(t *testing.T) {
	lists := []*metav1.APIResourceList{
		resources("cluster.open-cluster-management.io/v1", "managedclusters"),
		resources("cluster.open-cluster-management.io/v1beta1", "placements"),
	}
	if _, err := Verify(BackendOCM, lists); !IsReason(err, ReasonUnsupported) {
		t.Fatalf("err = %v, want %s", err, ReasonUnsupported)
	}
}

func TestVerifyRejectsUnknownBackend(t *testing.T) {
	if _, err := Verify(Backend("rancher"), karmadaSurface()); !IsReason(err, ReasonUnknown) {
		t.Fatalf("err = %v, want %s", err, ReasonUnknown)
	}
}

func TestVerifyRejectsEmptyDiscovery(t *testing.T) {
	if _, err := Verify(BackendKarmada, nil); !IsReason(err, ReasonDiscoveryEmpty) {
		t.Fatalf("err = %v, want %s", err, ReasonDiscoveryEmpty)
	}
}

func TestVerifyRejectsUnparseableGroupVersion(t *testing.T) {
	lists := []*metav1.APIResourceList{{GroupVersion: "core", APIResources: []metav1.APIResource{{Name: "pods"}}}}
	if _, err := Verify(BackendKarmada, lists); !IsReason(err, ReasonDiscoveryFailed) {
		t.Fatalf("err = %v, want %s", err, ReasonDiscoveryFailed)
	}
}

func TestVerifyWithDoesNotTouchClusterForUnsupportedBackend(t *testing.T) {
	called := 0
	source := func() ([]*metav1.APIResourceList, error) {
		called++
		return karmadaSurface(), nil
	}
	if _, err := VerifyWith(BackendOCM, source); !IsReason(err, ReasonUnsupported) {
		t.Fatalf("err = %v, want %s", err, ReasonUnsupported)
	}
	if called != 0 {
		t.Fatalf("discovery source called %d times for an unsupported backend, want 0", called)
	}
}

func TestVerifyWithWrapsDiscoveryFailure(t *testing.T) {
	source := func() ([]*metav1.APIResourceList, error) {
		return nil, errors.New("forbidden")
	}
	_, err := VerifyWith(BackendKarmada, source)
	if !IsReason(err, ReasonDiscoveryFailed) {
		t.Fatalf("err = %v, want %s", err, ReasonDiscoveryFailed)
	}
	if !strings.Contains(err.Error(), "forbidden") {
		t.Fatalf("err must carry the discovery cause: %v", err)
	}
}

func TestVerifyWithPassesDiscoveredLists(t *testing.T) {
	report, err := VerifyWith(BackendKarmada, func() ([]*metav1.APIResourceList, error) {
		return karmadaSurface(), nil
	})
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if report.Backend != BackendKarmada || len(report.Served) != 2 {
		t.Fatalf("report = %+v", report)
	}
}

func TestReasonCodesAreStableAndUnique(t *testing.T) {
	codes := []string{
		ReasonUnknown, ReasonUnsupported, ReasonDiscoveryFailed,
		ReasonDiscoveryEmpty, ReasonAPIMissing, ReasonVersionUntested,
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if code == "" || !strings.HasPrefix(code, "FLEET_BACKEND_") {
			t.Fatalf("reason code %q must be a FLEET_BACKEND_ constant", code)
		}
		if seen[code] {
			t.Fatalf("duplicate reason code %q", code)
		}
		seen[code] = true
	}
}

func TestRequirementsAreCopied(t *testing.T) {
	first := Requirements(BackendKarmada)
	if len(first) == 0 {
		t.Fatal("karmada must declare required APIs")
	}
	first[0].Resource = "mutated"
	if Requirements(BackendKarmada)[0].Resource != "propagationpolicies" {
		t.Fatal("Requirements must return a copy; the declaration was mutated")
	}
	if got := Requirements(BackendOCM); len(got) != 0 {
		t.Fatalf("ocm must declare no required APIs, got %v", got)
	}
}
