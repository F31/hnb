package e2e

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	_ "github.com/lib/pq"

	"github.com/F31/hnb/cmd/projection-controller/internal/projection"
)

// The cluster layer is skipped, not failed, when no context is configured: the
// repository's default `go test ./...` must stay green on a machine without a
// cluster, and a CI job that does have one gets the same assertions with no code
// change. Skipping is loud in the test log (`t.Skip` prints the reason), so a run
// that never exercised this layer cannot be mistaken for one that did.
//
// Two inputs are required and both are explicit:
//
//	KUBECONFIG (or an in-cluster service account) — where to apply the manifest
//	HNB_E2E_DSN  — the platform database to count rows in
//
// The database side is not optional. Applying a manifest that queues work would
// show up as a new `operations`/`runtime_intents`/`security_audit_events` row, and
// a cluster-only assertion could not see it.
func TestAppliedProjectionDoesNotQueueWork(t *testing.T) {
	client, namespace := clusterClient(t)
	db := platformDB(t)

	// The CRDs are delivered by the chart, not by this test. If they are absent the
	// skeleton has nothing to apply, and installing a chart is a deployment step the
	// operator owns — so this is a skip with the reason spelled out.
	if _, err := client.Resource(gvrOf(projection.HnbOperation)).Namespace(namespace).List(
		context.Background(), metav1.ListOptions{Limit: 1}); err != nil {
		if apierrors.IsNotFound(err) {
			t.Skipf("CRD %s.%s is not installed in this cluster; install the hnb chart to run this layer",
				projection.HnbOperation.Plural, projection.Group)
		}
		t.Fatalf("list %s: %v", projection.HnbOperation.Plural, err)
	}

	before := countFacts(t, db)

	name := "e2e-bypass-" + time.Now().UTC().Format("20060102-150405")
	obj := &unstructured.Unstructured{Object: map[string]any{
		"apiVersion": projection.Group + "/" + projection.Version,
		"kind":       projection.HnbOperation.Kind,
		"metadata": map[string]any{
			"name":      name,
			"namespace": namespace,
			"labels":    map[string]any{"hnb.io/e2e": "bypass"},
		},
		"spec": map[string]any{
			// Everything a real projected object carries, including the approval
			// anchor: this is the most convincing possible attempt to pass a
			// manifest off as an approved Operation.
			"operationId":    "00000000-0000-4000-8000-000000000000",
			"tenantId":       tenantA,
			"operationType":  "deploy",
			"idempotencyKey": "e2e-bypass",
			"approvedBy":     "user:bob",
			"provenance": map[string]any{
				"controller":        controllerName,
				"factTable":         projection.HnbOperation.FactTable,
				"factId":            "00000000-0000-4000-8000-000000000000",
				"projectionVersion": int64(1),
				"digest":            "sha256:" + strings.Repeat("0", 64),
				"projectedAt":       time.Now().UTC().Format(time.RFC3339),
			},
		},
	}}
	created, err := client.Resource(gvrOf(projection.HnbOperation)).Namespace(namespace).
		Create(context.Background(), obj, metav1.CreateOptions{})
	if err != nil {
		t.Fatalf("apply manifest: %v", err)
	}
	t.Cleanup(func() {
		err := client.Resource(gvrOf(projection.HnbOperation)).Namespace(namespace).
			Delete(context.Background(), created.GetName(), metav1.DeleteOptions{})
		if err != nil && !apierrors.IsNotFound(err) {
			t.Logf("cleanup: delete %s: %v", created.GetName(), err)
		}
	})

	// A real consumer would act on an informer event, which lands well inside this
	// window, and every execution path in the platform writes an audit row before it
	// does anything. Two samples also catch a consumer that batches.
	time.Sleep(1500 * time.Millisecond)
	mid := countFacts(t, db)
	time.Sleep(1500 * time.Millisecond)
	after := countFacts(t, db)

	for _, sample := range []struct {
		when string
		got  factCounts
	}{{"after 1.5s", mid}, {"after 3.0s", after}} {
		if sample.got.operations != before.operations {
			t.Errorf("%s: operations grew %d -> %d; applying a projection queued work",
				sample.when, before.operations, sample.got.operations)
		}
		if sample.got.intents != before.intents {
			t.Errorf("%s: runtime_intents grew %d -> %d; a manifest created an intent",
				sample.when, before.intents, sample.got.intents)
		}
		if sample.got.audit != before.audit {
			t.Errorf("%s: security_audit_events grew %d -> %d; an execution path accepted the manifest",
				sample.when, before.audit, sample.got.audit)
		}
	}
}

type factCounts struct {
	operations int64
	intents    int64
	audit      int64
}

func countFacts(t *testing.T, db *sql.DB) factCounts {
	t.Helper()
	var counts factCounts
	row := db.QueryRow(`SELECT
		(SELECT count(*) FROM operations),
		(SELECT count(*) FROM runtime_intents),
		(SELECT count(*) FROM security_audit_events)`)
	if err := row.Scan(&counts.operations, &counts.intents, &counts.audit); err != nil {
		t.Fatalf("count facts: %v", err)
	}
	return counts
}

// clusterClient returns a dynamic client and the namespace the manifest is applied
// in. The namespace is created when missing and removed afterwards, because a
// namespaced CRD needs one and the e2e must not assume the operator left a spare.
func clusterClient(t *testing.T) (dynamic.Interface, string) {
	t.Helper()
	loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
	restConfig, err := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(
		loadingRules, &clientcmd.ConfigOverrides{}).ClientConfig()
	if err != nil {
		t.Skipf("no kube context configured (%v); set KUBECONFIG to run this layer", err)
	}
	client, err := dynamic.NewForConfig(restConfig)
	if err != nil {
		t.Fatalf("build dynamic client from a valid config: %v", err)
	}
	typed, err := kubernetes.NewForConfig(restConfig)
	if err != nil {
		t.Fatalf("build typed client from a valid config: %v", err)
	}

	namespace := os.Getenv("HNB_E2E_NAMESPACE")
	if namespace == "" {
		namespace = testNamespace
	}
	_, err = typed.CoreV1().Namespaces().Get(context.Background(), namespace, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		ns := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
			Name:   namespace,
			Labels: map[string]string{"hnb.io/e2e": "bypass"},
		}}
		if _, err := typed.CoreV1().Namespaces().Create(context.Background(), ns, metav1.CreateOptions{}); err != nil {
			t.Fatalf("create e2e namespace %s: %v", namespace, err)
		}
		t.Cleanup(func() {
			err := typed.CoreV1().Namespaces().Delete(context.Background(), namespace, metav1.DeleteOptions{})
			if err != nil && !apierrors.IsNotFound(err) {
				t.Logf("cleanup: delete namespace %s: %v", namespace, err)
			}
		})
	} else if err != nil {
		t.Fatalf("get namespace %s: %v", namespace, err)
	}
	return client, namespace
}

func platformDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("HNB_E2E_DSN")
	if dsn == "" {
		t.Skip("HNB_E2E_DSN is not set; the fact-count assertion needs the platform database")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatalf("open %s: %v", "HNB_E2E_DSN", err)
	}
	if err := db.Ping(); err != nil {
		t.Fatalf("ping platform database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}
