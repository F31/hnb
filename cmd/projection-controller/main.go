// Command projection-controller projects PostgreSQL facts into the
// platform.hnb.io CustomResources (HARD-006 6.2).
//
// It is a one-way read model builder: it reads fact tables read-only and writes
// CustomResources. It never writes a fact, never queues an Operation and never
// approves an intent. Deleting every projection object is a supported state —
// the next pass rebuilds them from the facts.
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	_ "github.com/lib/pq"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/yaml"

	"github.com/F31/hnb/cmd/projection-controller/internal/facts"
	"github.com/F31/hnb/cmd/projection-controller/internal/gitops"
	"github.com/F31/hnb/cmd/projection-controller/internal/httpapi"
	"github.com/F31/hnb/cmd/projection-controller/internal/kube"
	"github.com/F31/hnb/cmd/projection-controller/internal/projection"
)

type config struct {
	dsn            string
	namespace      string
	interval       time.Duration
	controllerName string
	fieldManager   string
	once           bool
	dryRun         bool
	listenAddr     string
	kubeconfig     string
	gitopsFlavor   string
	gitopsNS       string
}

func loadConfig() config {
	return config{
		dsn:            os.Getenv("DB_DSN"),
		namespace:      getenv("PROJECTION_NAMESPACE", "hnb-system"),
		interval:       durationEnv("PROJECTION_INTERVAL", 30*time.Second),
		controllerName: getenv("PROJECTION_CONTROLLER_NAME", "projection-controller"),
		fieldManager:   getenv("PROJECTION_FIELD_MANAGER", "hnb-projection-controller"),
		once:           boolEnv("PROJECTION_ONCE", false),
		dryRun:         boolEnv("PROJECTION_DRY_RUN", false),
		listenAddr:     getenv("LISTEN_ADDR", ":8080"),
		kubeconfig:     os.Getenv("KUBECONFIG"),
		gitopsFlavor:   getenv("PROJECTION_GITOPS", "none"),
		gitopsNS:       getenv("PROJECTION_GITOPS_NAMESPACE", "argocd"),
	}
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func durationEnv(key string, fallback time.Duration) time.Duration {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		log.Printf("ignoring invalid %s=%q, using %s", key, raw, fallback)
		return fallback
	}
	return d
}

func boolEnv(key string, fallback bool) bool {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseBool(raw)
	if err != nil {
		log.Printf("ignoring invalid %s=%q, using %v", key, raw, fallback)
		return fallback
	}
	return v
}

func main() {
	cfg := loadConfig()
	if cfg.dryRun {
		// A dry run renders what the controller would write; it is inherently a
		// single pass, because nothing is applied to be observed afterwards.
		cfg.once = true
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if cfg.dsn == "" {
		log.Fatal("DB_DSN is required")
	}
	db, err := sql.Open("postgres", cfg.dsn)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		log.Fatalf("ping database: %v", err)
	}

	var writer projection.Writer
	var dry *dryRunWriter
	if cfg.dryRun {
		dry = newDryRunWriter(os.Stdout)
		writer = dry
		log.Printf("dry run: no cluster calls; projections are printed to stdout")
	} else {
		dynamicClient, err := dynamicClient(cfg.kubeconfig)
		if err != nil {
			log.Fatalf("kubernetes client: %v", err)
		}
		writer = kube.NewWriter(dynamicClient, cfg.namespace, cfg.fieldManager, cfg.controllerName)
	}

	store := facts.NewStore(db)
	controller := &projection.Controller{
		Reader:         store,
		Writer:         writer,
		ControllerName: cfg.controllerName,
	}

	// Delivery drift is off unless asked for. Reading another controller's CRDs
	// is a deliberate integration, not a default: a cluster that delivers with
	// Flux has no argoproj.io group, and a cluster where the platform is not the
	// delivery source may have Applications this controller should not judge.
	flavor := gitops.Flavor("")
	var reader gitops.ClusterReader
	absentReason := "PROJECTION_GITOPS is off"
	if cfg.gitopsFlavor != "" && cfg.gitopsFlavor != "none" {
		parsed, err := gitops.ParseFlavor(cfg.gitopsFlavor)
		if err != nil {
			log.Fatalf("PROJECTION_GITOPS: %v", err)
		}
		flavor = parsed
		if cfg.dryRun {
			absentReason = "dry run: the cluster was not consulted"
		} else {
			dynamicClient, err := dynamicClient(cfg.kubeconfig)
			if err != nil {
				log.Fatalf("kubernetes client for gitops drift: %v", err)
			}
			switch flavor {
			case gitops.ArgoCD:
				reader = gitops.NewArgoReader(dynamicClient)
			case gitops.Flux:
				// Flux drift needs HelmRelease/OCIRepository status semantics
				// that are not verified here; the flag is accepted so the
				// limitation is explicit rather than a silent no-op.
				absentReason = "flux drift assessment is not implemented yet"
			}
		}
	}

	state := &controllerState{controllerName: cfg.controllerName}

	var ready atomic.Bool
	srv := &http.Server{
		Addr:              cfg.listenAddr,
		ReadHeaderTimeout: 5 * time.Second,
		Handler: httpapi.NewHandler(httpapi.Options{
			ControllerName: cfg.controllerName,
			Ready:          ready.Load,
			Snapshot:       state.snapshot,
			Handoff:        handoffFunc(store),
		}),
	}
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server: %v", err)
		}
	}()

	pass := func() {
		started := time.Now()
		reports, err := controller.RunOnce(ctx)
		gitopsReport := assessDelivery(ctx, store, flavor, reader, cfg.gitopsNS, absentReason, err == nil)
		state.record(reports, gitopsReport, err, started, time.Since(started))
		logReports(reports, time.Since(started))
		logGitOps(gitopsReport)
		if err != nil {
			ready.Store(false)
			log.Printf("reconcile failed: %v", err)
			return
		}
		ready.Store(true)
		if dry != nil {
			if err := dry.Flush(); err != nil {
				log.Printf("flush dry-run output: %v", err)
			}
		}
	}

	pass()
	if cfg.once {
		return
	}

	ticker := time.NewTicker(cfg.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = srv.Shutdown(shutdownCtx)
			log.Printf("stopped")
			return
		case <-ticker.C:
			pass()
		}
	}
}

// controllerState is the single place the last pass result is kept. The HTTP
// server reads it under a mutex, so a report never mixes two passes.
type controllerState struct {
	mu             sync.Mutex
	controllerName string
	passes         int64
	started        *time.Time
	finished       *time.Time
	lastErr        string
	reports        []projection.ResourceReport
	gitops         httpapi.GitOpsReport
}

func (s *controllerState) record(reports []projection.ResourceReport, delivery httpapi.GitOpsReport, err error, started time.Time, elapsed time.Duration) {
	finished := started.Add(elapsed)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.passes++
	s.started = &started
	s.finished = &finished
	s.reports = reports
	s.gitops = delivery
	if err != nil {
		s.lastErr = err.Error()
	} else {
		s.lastErr = ""
	}
}

func (s *controllerState) snapshot() httpapi.Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snap := httpapi.Snapshot{
		Controller:         s.controllerName,
		Passes:             s.passes,
		LastPassStartedAt:  s.started,
		LastPassFinishedAt: s.finished,
		LastError:          s.lastErr,
		GitOps:             s.gitops,
		Ready:              s.lastErr == "" && s.passes > 0,
	}
	for _, report := range s.reports {
		kind := httpapi.KindReport{
			Kind:      report.Resource.Kind,
			FactTable: report.Resource.FactTable,
			Facts:     report.Facts,
			Created:   report.Created,
			Updated:   report.Updated,
			Unchanged: report.Unchanged,
			Pruned:    report.Pruned,
			Skipped:   report.Skipped,
		}
		for _, entry := range report.Drifted {
			name, reason, _ := strings.Cut(entry, ": ")
			kind.Drift = append(kind.Drift, httpapi.DriftEntry{Name: name, Reason: reason})
		}
		snap.Projection = append(snap.Projection, kind)
	}
	return snap
}

// assessDelivery reads the delivery controller and compares it with the facts.
// It runs after the projection pass so a failing pass does not skip drift: the
// two are independent read-only observations.
func assessDelivery(ctx context.Context, store *facts.Store, flavor gitops.Flavor, reader gitops.ClusterReader, namespace, absentReason string, passOK bool) httpapi.GitOpsReport {
	report := httpapi.GitOpsReport{Counts: map[string]int{}}
	if flavor == "" {
		report.Reason = absentReason
		return report
	}
	report.Flavor = string(flavor)

	apps, err := store.Applications(ctx)
	if err != nil {
		report.Reason = "cannot read applications: " + err.Error()
		return report
	}
	units, refused := gitops.BuildUnits(apps)
	report.Units = len(units)

	var states map[string]gitops.ApplicationState
	reason := absentReason
	if reader != nil && passOK {
		states, err = reader.Applications(ctx, namespace)
		switch {
		case errors.Is(err, gitops.ErrFlavorAbsent):
			states = nil
			reason = err.Error()
		case err != nil:
			states = nil
			reason = err.Error()
		default:
			report.Read = true
		}
	} else if !passOK {
		reason = "reconcile pass failed; delivery state not read"
	}
	report.Reason = reason

	drifts := gitops.Assess(units, flavor, states, reason)
	report.Drift = drifts
	report.Counts = gitops.CountByState(drifts)
	// A unit refused at build time (name collision) is invisible to Assess, so
	// it is reported as refused here instead of disappearing.
	for id, reasons := range refused {
		report.Drift = append(report.Drift, gitops.Drift{
			ApplicationID: id,
			Kind:          string(flavor),
			State:         gitops.StateRefused,
			Reasons:       reasons,
		})
		report.Counts[gitops.StateRefused]++
	}
	sort.Slice(report.Drift, func(i, j int) bool { return report.Drift[i].ApplicationID < report.Drift[j].ApplicationID })
	return report
}

// handoffFunc serves GET /api/v1/handoff/{applicationId}. It reads current facts
// on every request — no cache — so the bundle always describes the facts the
// caller is about to inspect.
func handoffFunc(store *facts.Store) httpapi.HandoffFunc {
	return func(ctx context.Context, applicationID string, flavor gitops.Flavor) (gitops.Bundle, error) {
		apps, err := store.Applications(ctx)
		if err != nil {
			return gitops.Bundle{}, err
		}
		for _, app := range apps {
			if app.ID != applicationID {
				continue
			}
			return gitops.Render(gitops.UnitFrom(app), flavor)
		}
		return gitops.Bundle{}, httpapi.ErrNotFound
	}
}

func logGitOps(report httpapi.GitOpsReport) {
	if report.Flavor == "" {
		return
	}
	if !report.Read {
		log.Printf("gitops drift (%s): not read: %s", report.Flavor, report.Reason)
		return
	}
	log.Printf("gitops drift (%s): units=%d counts=%v", report.Flavor, report.Units, report.Counts)
	for _, d := range report.Drift {
		if d.State == gitops.StateInSync {
			continue
		}
		log.Printf("gitops %s: %s (%s)", d.State, d.Name, strings.Join(d.Reasons, "; "))
	}
}

func logReports(reports []projection.ResourceReport, elapsed time.Duration) {
	for _, r := range reports {
		log.Printf("%s: facts=%d created=%d updated=%d unchanged=%d pruned=%d",
			r.Resource.Kind, r.Facts, r.Created, r.Updated, r.Unchanged, r.Pruned)
		for _, name := range r.Drifted {
			log.Printf("%s drift: %s", r.Resource.Kind, name)
		}
		for _, name := range r.Skipped {
			log.Printf("%s skipped: %s", r.Resource.Kind, name)
		}
	}
	log.Printf("reconcile pass finished in %s", elapsed.Round(time.Millisecond))
}

func dynamicClient(kubeconfig string) (dynamic.Interface, error) {
	cfg, err := rest.InClusterConfig()
	if err != nil {
		if kubeconfig == "" {
			if home, homeErr := os.UserHomeDir(); homeErr == nil {
				kubeconfig = home + "/.kube/config"
			}
		}
		cfg, err = clientcmd.BuildConfigFromFlags("", kubeconfig)
		if err != nil {
			return nil, fmt.Errorf("resolve kubernetes config: %w", err)
		}
	}
	return dynamic.NewForConfig(cfg)
}

// dryRunWriter renders projections instead of applying them. It keeps the same
// semantics as a live writer — including pruning — so `PROJECTION_DRY_RUN=1` is
// a faithful preview of a real pass, not a different code path.
type dryRunWriter struct {
	out     io.Writer
	objects map[string]*projection.Object
	order   []string
}

func newDryRunWriter(out io.Writer) *dryRunWriter {
	return &dryRunWriter{out: out, objects: map[string]*projection.Object{}}
}

func (d *dryRunWriter) key(res projection.Resource, name string) string {
	return res.Kind + "/" + name
}

func (d *dryRunWriter) Get(_ context.Context, res projection.Resource, name string) (*projection.Object, error) {
	return d.objects[d.key(res, name)], nil
}

func (d *dryRunWriter) ApplySpec(_ context.Context, obj *projection.Object) error {
	key := d.key(obj.Resource, obj.Name)
	stored, ok := d.objects[key]
	if !ok {
		stored = &projection.Object{Resource: obj.Resource, Name: obj.Name}
		d.objects[key] = stored
		d.order = append(d.order, key)
	}
	stored.Labels = copyStringMap(obj.Labels)
	stored.Annotations = copyStringMap(obj.Annotations)
	stored.Spec = copyMap(obj.Spec)
	return nil
}

func (d *dryRunWriter) ApplyStatus(_ context.Context, obj *projection.Object) error {
	key := d.key(obj.Resource, obj.Name)
	stored, ok := d.objects[key]
	if !ok {
		stored = &projection.Object{Resource: obj.Resource, Name: obj.Name}
		d.objects[key] = stored
		d.order = append(d.order, key)
	}
	stored.Status = copyMap(obj.Status)
	return nil
}

func (d *dryRunWriter) ListManaged(_ context.Context, res projection.Resource) ([]*projection.Object, error) {
	var out []*projection.Object
	for _, key := range d.order {
		obj := d.objects[key]
		if obj.Resource == res {
			out = append(out, obj)
		}
	}
	return out, nil
}

func (d *dryRunWriter) Delete(_ context.Context, res projection.Resource, name string) error {
	key := d.key(res, name)
	if _, ok := d.objects[key]; !ok {
		return nil
	}
	delete(d.objects, key)
	for i, k := range d.order {
		if k == key {
			d.order = append(d.order[:i], d.order[i+1:]...)
			break
		}
	}
	return nil
}

// Flush writes the collected objects as a multi-document YAML stream, sorted by
// kind and name so two runs of the same facts produce byte-identical output.
func (d *dryRunWriter) Flush() error {
	keys := make([]string, len(d.order))
	copy(keys, d.order)
	sort.Strings(keys)
	for _, key := range keys {
		obj := d.objects[key]
		doc := map[string]any{
			"apiVersion": projection.Group + "/" + projection.Version,
			"kind":       obj.Resource.Kind,
			"metadata": map[string]any{
				"name":        obj.Name,
				"labels":      obj.Labels,
				"annotations": obj.Annotations,
			},
			"spec":   obj.Spec,
			"status": obj.Status,
		}
		raw, err := yaml.Marshal(doc)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(d.out, "---\n%s", raw); err != nil {
			return err
		}
	}
	return nil
}

func copyMap(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if nested, ok := v.(map[string]any); ok {
			out[k] = copyMap(nested)
			continue
		}
		out[k] = v
	}
	return out
}

func copyStringMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
