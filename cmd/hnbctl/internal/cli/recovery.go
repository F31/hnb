package cli

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/F31/hnb/cmd/hnbctl/internal/toolkit"
)

func runRecovery(ctx context.Context, env *Env, args []string) Result {
	if len(args) == 0 {
		return fail(ReasonInvalidConfig, "recovery verify subcommand required")
	}
	if args[0] == "restore" {
		return runRecoveryRestore(ctx, env, args[1:])
	}
	if args[0] == "backup" {
		return runRecoveryBackup(ctx, env, args[1:])
	}
	if args[0] != "verify" {
		return fail(ReasonTargetActionMissing, "recovery execution is unavailable; use verify or restore for local inputs only; no SQL, SSH or Operation history writes performed")
	}
	fs := flag.NewFlagSet("recovery verify", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var configPath, lockPath, receiptPath, backupPath, dir, format string
	fs.StringVar(&configPath, "f", "", "original DeploymentConfig")
	fs.StringVar(&lockPath, "lock", "", "original release lock override")
	fs.StringVar(&receiptPath, "receipt", "", "private initialization receipt")
	fs.StringVar(&backupPath, "backup-manifest", "", "private recovery-backup/v1 manifest")
	fs.StringVar(&dir, "backup-dir", "", "private backup material directory")
	fs.StringVar(&format, "format", "human", "human or json")
	if err := fs.Parse(args[1:]); err != nil || fs.NArg() != 0 || configPath == "" || receiptPath == "" || backupPath == "" || dir == "" {
		return fail(ReasonInvalidConfig, "recovery verify requires -f, --receipt, --backup-manifest and --backup-dir; no positional arguments")
	}
	if format != "human" && format != "json" {
		return fail(ReasonInvalidConfig, "--format must be human or json")
	}
	if _, err := toolkit.ReadRecoveryInput(configPath); err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	cfg, err := readConfig(configPath)
	if err != nil {
		return fail(ReasonInvalidConfig, "invalid original DeploymentConfig")
	}
	if lockPath == "" {
		lockPath = cfg.Spec.ReleaseLock
	}
	lockData, err := toolkit.ReadRecoveryInput(lockPath)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	data, err := toolkit.ReadRecoveryInput(receiptPath)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	receipt, err := toolkit.DecodeBootstrapReceipt(data)
	if err != nil {
		return fail(ReasonInvalidConfig, "invalid initialization receipt")
	}
	data, err = toolkit.ReadRecoveryInput(backupPath)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	backup, err := toolkit.DecodeRecoveryBackup(data)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	report, err := toolkit.VerifyRecoveryBackup(ctx, cfg, lockData, receipt, backup, dir)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	if format == "json" {
		if err := json.NewEncoder(env.Stdout).Encode(report); err != nil {
			return fail(ReasonOutputFailed, "cannot write recovery verification")
		}
	} else {
		if _, err := fmt.Fprintf(env.Stdout, "scope=%s run=%s backup=%s inputsVerified=%v restoreAuthorized=false applied=false\n", report.Scope, report.RunID, report.BackupID, report.InputsVerified); err != nil {
			return fail(ReasonOutputFailed, "cannot write recovery verification")
		}
		for _, blocker := range report.Blockers {
			if _, err := fmt.Fprintf(env.Stdout, "  execution blocked: %s\n", blocker); err != nil {
				return fail(ReasonOutputFailed, "cannot write recovery verification")
			}
		}
	}
	return success("")
}

func runRecoveryRestore(ctx context.Context, env *Env, args []string) Result {
	fs := flag.NewFlagSet("recovery restore", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var configPath, lockPath, manifestPath, dir, format, rtoFlag, rpoFlag, lastWriteFlag string
	var execute, functionalTest, yes bool
	fs.StringVar(&configPath, "f", "", "target DeploymentConfig")
	fs.StringVar(&lockPath, "lock", "", "original release lock override")
	fs.StringVar(&manifestPath, "backup-manifest", "", "functional-restore/v1 manifest")
	fs.StringVar(&dir, "backup-dir", "", "private PostgreSQL dump directory")
	fs.StringVar(&format, "format", "human", "human or json")
	fs.BoolVar(&execute, "execute", false, "execute the functional PostgreSQL restore")
	fs.BoolVar(&functionalTest, "functional-test", false, "explicit non-production functional-test restore")
	fs.BoolVar(&yes, "yes", false, "confirm the destructive restore in automation")
	fs.StringVar(&rtoFlag, "rto-budget", "", "RTO drill budget, e.g. 15m (requires --last-write-at)")
	fs.StringVar(&rpoFlag, "rpo-budget", "", "RPO drill budget, e.g. 5m (requires --last-write-at)")
	fs.StringVar(&lastWriteFlag, "last-write-at", "", "RFC3339 time of the last source write before the drill")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || configPath == "" || manifestPath == "" || dir == "" {
		return fail(ReasonInvalidConfig, "recovery restore requires -f, --backup-manifest and --backup-dir; no positional arguments")
	}
	if format != "human" && format != "json" {
		return fail(ReasonInvalidConfig, "--format must be human or json")
	}
	if execute && (!functionalTest || !yes) {
		return fail(ReasonInvalidConfig, "recovery restore --execute requires --functional-test --yes; no production restore executor is available")
	}
	var rtoBudget, rpoBudget time.Duration
	var lastWriteAt time.Time
	if rtoFlag != "" || rpoFlag != "" || lastWriteFlag != "" {
		if !execute || rtoFlag == "" || rpoFlag == "" || lastWriteFlag == "" {
			return fail(ReasonInvalidConfig, "RTO/RPO drill requires --execute, --rto-budget, --rpo-budget and --last-write-at")
		}
		var err error
		rtoBudget, err = time.ParseDuration(rtoFlag)
		if err != nil || rtoBudget <= 0 {
			return fail(ReasonInvalidConfig, "invalid --rto-budget")
		}
		rpoBudget, err = time.ParseDuration(rpoFlag)
		if err != nil || rpoBudget <= 0 {
			return fail(ReasonInvalidConfig, "invalid --rpo-budget")
		}
		lastWriteAt, err = time.Parse(time.RFC3339, lastWriteFlag)
		if err != nil {
			return fail(ReasonInvalidConfig, "invalid --last-write-at; use RFC3339")
		}
	}
	cfg, err := readConfig(configPath)
	if err != nil {
		return fail(ReasonInvalidConfig, "invalid DeploymentConfig")
	}
	if lockPath == "" {
		lockPath = cfg.Spec.ReleaseLock
	}
	lockData, err := toolkit.ReadRecoveryInput(lockPath)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	data, err := toolkit.ReadRecoveryInput(manifestPath)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	manifest, err := toolkit.DecodeFunctionalRestore(data)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	clusterUID, err := functionalClusterUID(ctx, cfg)
	if err != nil {
		return failf(ReasonPlatformNotVerified, "cannot observe target cluster identity: %v", err)
	}
	report, err := toolkit.VerifyFunctionalRestore(ctx, cfg, lockData, manifest, dir, clusterUID)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	if !execute {
		report.Applied = false
		if format == "json" {
			if err := json.NewEncoder(env.Stdout).Encode(report); err != nil {
				return fail(ReasonOutputFailed, "cannot write restore verification")
			}
		} else {
			fmt.Fprintf(env.Stdout, "scope=%s backup=%s inputsVerified=true restoreAuthorized=true applied=false functionalTest=false productionAuthorized=false\n", report.Scope, report.BackupID)
		}
		return success("")
	}
	started := time.Now().UTC()
	if err := executeFunctionalRestore(ctx, env, cfg, manifest, dir); err != nil {
		return failf(ReasonPlatformNotVerified, "functional restore failed: %v", err)
	}
	finished := time.Now().UTC()
	report.Applied = true
	report.StartedAt, report.FinishedAt = &started, &finished
	report.RTOSeconds = int64(finished.Sub(started).Seconds())
	var drillErr error
	if rtoBudget > 0 {
		rpoDuration := time.Duration(0)
		if lastWriteAt.After(manifest.SnapshotAt) {
			rpoDuration = lastWriteAt.Sub(manifest.SnapshotAt)
		}
		report.RPOSeconds = int64(rpoDuration.Seconds())
		rtoDuration := finished.Sub(started)
		drill := &toolkit.RestoreDrill{}
		obs := &toolkit.RestoreObservation{StartedAt: started, FinishedAt: finished, Completed: true, RTOAchieved: &rtoDuration, RPOAchieved: &rpoDuration}
		drillErr = toolkit.EvaluateDrill(drill, obs, rtoBudget, rpoBudget)
		report.RTOVerified, report.RPOVerified = drill.RTOVerified, drill.RPOVerified
	}
	if format == "json" {
		if err := json.NewEncoder(env.Stdout).Encode(report); err != nil {
			return fail(ReasonOutputFailed, "cannot write restore report")
		}
	} else {
		fmt.Fprintf(env.Stdout, "scope=%s backup=%s inputsVerified=true restoreAuthorized=true applied=true functionalTest=true productionAuthorized=false rtoSeconds=%d rpoSeconds=%d rtoVerified=%v rpoVerified=%v\n", report.Scope, report.BackupID, report.RTOSeconds, report.RPOSeconds, report.RTOVerified, report.RPOVerified)
	}
	if drillErr != nil {
		return failf(ReasonPlatformNotVerified, "restore drill outside budget: %v", drillErr)
	}
	return success("")
}

func runRecoveryBackup(ctx context.Context, env *Env, args []string) Result {
	fs := flag.NewFlagSet("recovery backup", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var configPath, lockPath, dir, backupID, format string
	fs.StringVar(&configPath, "f", "", "target DeploymentConfig")
	fs.StringVar(&lockPath, "lock", "", "original release lock override")
	fs.StringVar(&dir, "backup-dir", "", "private PostgreSQL dump directory")
	fs.StringVar(&backupID, "backup-id", "", "backup identity (default timestamped)")
	fs.StringVar(&format, "format", "human", "human or json")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 || configPath == "" || dir == "" {
		return fail(ReasonInvalidConfig, "recovery backup requires -f and --backup-dir; no positional arguments")
	}
	if format != "human" && format != "json" {
		return fail(ReasonInvalidConfig, "--format must be human or json")
	}
	cfg, err := readConfig(configPath)
	if err != nil {
		return fail(ReasonInvalidConfig, "invalid DeploymentConfig")
	}
	if lockPath == "" {
		lockPath = cfg.Spec.ReleaseLock
	}
	lockData, err := toolkit.ReadRecoveryInput(lockPath)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	clusterUID, err := functionalClusterUID(ctx, cfg)
	if err != nil {
		return failf(ReasonPlatformNotVerified, "cannot observe target cluster identity: %v", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fail(ReasonOutputFailed, "cannot create backup directory")
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return fail(ReasonOutputFailed, "cannot secure backup directory")
	}
	kubeconfig, namespace := cfg.Spec.Cluster.KubeconfigFile, cfg.Spec.Platform.Namespace
	pod, err := postgresPod(ctx, kubeconfig, namespace)
	if err != nil {
		return failf(ReasonPlatformNotVerified, "%v", err)
	}
	if backupID == "" {
		backupID = "postgres-" + time.Now().UTC().Format("20060102T150405Z")
	}
	entries := make([]toolkit.FunctionalRestoreEntry, 0, len(cfg.Spec.Platform.Infrastructure.Planes))
	for _, plane := range cfg.Spec.Platform.Infrastructure.Planes {
		password, err := planePassword(ctx, kubeconfig, namespace, plane.PostgreSQLSecretRef)
		if err != nil {
			return failf(ReasonPlatformNotVerified, "cannot read backup credential for plane %s", plane.Name)
		}
		name := "postgresql-" + plane.Name + ".dump"
		path := dir + string(os.PathSeparator) + name
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return fail(ReasonOutputFailed, "cannot create backup file")
		}
		var stderr bytes.Buffer
		command := exec.CommandContext(ctx, "kubectl", "--kubeconfig", kubeconfig, "-n", namespace, "exec", pod, "--",
			"env", "PGPASSWORD="+password, "pg_dump", "-h", "127.0.0.1", "-U", plane.Role, "-d", plane.Database,
			"--format=custom", "--no-owner", "--no-privileges")
		command.Stdout, command.Stderr = file, &stderr
		runErr := command.Run()
		closeErr := file.Close()
		if runErr != nil || closeErr != nil {
			_ = os.Remove(path)
			return failf(ReasonPlatformNotVerified, "pg_dump failed for plane %s: %s", plane.Name, boundedRestoreError(stderr.String()))
		}
		digest, size, err := toolkit.FileDigest(path)
		if err != nil {
			return fail(ReasonOutputFailed, "cannot hash backup file")
		}
		entries = append(entries, toolkit.FunctionalRestoreEntry{Kind: "postgresql", Plane: plane.Name, Database: plane.Database, Role: plane.Role, Path: name, Digest: digest, Size: size})
	}
	manifest, err := toolkit.BuildFunctionalRestoreManifest(cfg, lockData, clusterUID, backupID, entries)
	if err != nil {
		return fail(ReasonInvalidConfig, err.Error())
	}
	data, _ := json.MarshalIndent(manifest, "", "  ")
	if err := os.WriteFile(dir+string(os.PathSeparator)+"functional-restore.json", data, 0o600); err != nil {
		return fail(ReasonOutputFailed, "cannot write restore manifest")
	}
	if report, err := toolkit.VerifyFunctionalRestore(ctx, cfg, lockData, manifest, dir, clusterUID); err != nil || !report.InputsVerified || !report.RestoreAuthorized {
		return failf(ReasonInvalidConfig, "backup verification failed: %v", err)
	}
	if format == "json" {
		if err := json.NewEncoder(env.Stdout).Encode(manifest); err != nil {
			return fail(ReasonOutputFailed, "cannot write backup manifest")
		}
	} else {
		fmt.Fprintf(env.Stdout, "backup=%s scope=postgresql-only entries=%d dir=%s verified=true\n", backupID, len(entries), dir)
	}
	return success("")
}

func functionalClusterUID(ctx context.Context, cfg *toolkit.DeploymentConfig) (string, error) {
	runner := toolkit.KubectlRunner{}
	out, err := runner.Run(ctx, cfg.Spec.Cluster.KubeconfigFile, nil, "get", "namespace", "kube-system", "-o", "jsonpath={.metadata.uid}")
	if err != nil {
		return "", err
	}
	uid := strings.TrimSpace(out)
	if uid == "" {
		return "", fmt.Errorf("empty kube-system namespace UID")
	}
	return uid, nil
}

func executeFunctionalRestore(ctx context.Context, env *Env, cfg *toolkit.DeploymentConfig, manifest *toolkit.FunctionalRestoreManifest, dir string) error {
	runner := toolkit.KubectlRunner{}
	kubeconfig, namespace := cfg.Spec.Cluster.KubeconfigFile, cfg.Spec.Platform.Namespace
	deployments, err := deploymentReplicas(ctx, kubeconfig, namespace)
	if err != nil {
		return err
	}
	natsReplicas, err := statefulSetReplicas(ctx, kubeconfig, namespace, "nats")
	if err != nil {
		return err
	}
	if err := scaleAllDeployments(ctx, kubeconfig, namespace, 0); err != nil {
		return err
	}
	if err := scaleStatefulSet(ctx, kubeconfig, namespace, "nats", 0); err != nil {
		return err
	}
	defer func() {
		for name, replicas := range deployments {
			_, _ = runner.Run(context.Background(), kubeconfig, nil, "-n", namespace, "scale", "deployment/"+name, fmt.Sprintf("--replicas=%d", replicas))
		}
		_, _ = runner.Run(context.Background(), kubeconfig, nil, "-n", namespace, "scale", "statefulset/nats", fmt.Sprintf("--replicas=%d", natsReplicas))
	}()
	if err := waitForDatabaseWritersStopped(ctx, kubeconfig, namespace, 2*time.Minute); err != nil {
		return err
	}
	pod, err := postgresPod(ctx, kubeconfig, namespace)
	if err != nil {
		return err
	}
	planes := map[string]toolkit.PlaneConfig{}
	for _, plane := range cfg.Spec.Platform.Infrastructure.Planes {
		planes[plane.Name] = plane
	}
	postgresImage, err := postgresPodImage(ctx, kubeconfig, namespace)
	if err != nil {
		return err
	}
	ordered := []string{"postgresql", "jetstream", "identity-kms"}
	for _, kind := range ordered {
		for _, entry := range manifest.Entries {
			if entry.Kind != kind {
				continue
			}
			switch kind {
			case "postgresql":
				plane, ok := planes[entry.Plane]
				if !ok {
					return fmt.Errorf("restore plane %s is not configured", entry.Plane)
				}
				password, err := planePassword(ctx, kubeconfig, namespace, plane.PostgreSQLSecretRef)
				if err != nil {
					return fmt.Errorf("cannot read restore credential for plane %s", entry.Plane)
				}
				if err := runRestoreCommand(ctx, kubeconfig, namespace, pod, entry.Path, dir, "env", "PGPASSWORD="+password, "pg_restore",
					"-h", "127.0.0.1", "-U", plane.Role, "-d", plane.Database,
					"--clean", "--if-exists", "--no-owner", "--no-privileges", "--single-transaction", "--exit-on-error"); err != nil {
					return fmt.Errorf("pg_restore failed for plane %s: %w", entry.Plane, err)
				}
			case "jetstream":
				if err := restoreJetStream(ctx, kubeconfig, namespace, postgresImage, entry.Path, dir); err != nil {
					return err
				}
			case "identity-kms":
				path, err := functionalRestorePath(dir, entry.Path)
				if err != nil {
					return err
				}
				if err := applySecrets(ctx, kubeconfig, namespace, path); err != nil {
					return err
				}
			}
		}
	}
	for name, replicas := range deployments {
		if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "scale", "deployment/"+name, fmt.Sprintf("--replicas=%d", replicas)); err != nil {
			return fmt.Errorf("cannot restore deployment %s", name)
		}
	}
	if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "scale", "statefulset/nats", fmt.Sprintf("--replicas=%d", natsReplicas)); err != nil {
		return fmt.Errorf("cannot restore nats replicas")
	}
	if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "wait", "--for=condition=Available", "deployment", "--all", "--timeout=300s"); err != nil {
		return fmt.Errorf("restored workloads did not become ready")
	}
	if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "rollout", "status", "statefulset/nats", "--timeout=300s"); err != nil {
		return fmt.Errorf("restored nats did not become ready")
	}
	return nil
}

func deploymentReplicas(ctx context.Context, kubeconfig, namespace string) (map[string]int, error) {
	runner := toolkit.KubectlRunner{}
	out, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "get", "deployments", "-o", "jsonpath={range .items[*]}{.metadata.name}={.spec.replicas}{\"\\n\"}{end}")
	if err != nil {
		return nil, fmt.Errorf("cannot read deployment replicas")
	}
	replicas := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 || parts[0] == "" {
			continue
		}
		n, err := strconv.Atoi(parts[1])
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid deployment replica count")
		}
		replicas[parts[0]] = n
	}
	if len(replicas) == 0 {
		return nil, fmt.Errorf("no deployments found for restore")
	}
	return replicas, nil
}

func scaleAllDeployments(ctx context.Context, kubeconfig, namespace string, replicas int) error {
	runner := toolkit.KubectlRunner{}
	if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "scale", "deployment", "--all", fmt.Sprintf("--replicas=%d", replicas)); err != nil {
		return fmt.Errorf("cannot scale platform deployments")
	}
	return nil
}

func waitForDatabaseWritersStopped(ctx context.Context, kubeconfig, namespace string, timeout time.Duration) error {
	runner := toolkit.KubectlRunner{}
	deadline := time.Now().Add(timeout)
	for {
		out, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "get", "pods", "-o", "jsonpath={range .items[*]}{.metadata.name}{\"\\n\"}{end}")
		if err == nil {
			remaining := false
			for _, name := range strings.Split(strings.TrimSpace(out), "\n") {
				if name != "" && !strings.HasPrefix(name, "postgresql-") && !strings.HasPrefix(name, "nats-") {
					remaining = true
					break
				}
			}
			if !remaining {
				return nil
			}
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return fmt.Errorf("database writers did not stop before restore")
		}
		time.Sleep(2 * time.Second)
	}
}

func postgresPod(ctx context.Context, kubeconfig, namespace string) (string, error) {
	runner := toolkit.KubectlRunner{}
	out, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "get", "pods", "-l", "app.kubernetes.io/name=postgresql", "-o", "jsonpath={.items[0].metadata.name}")
	if err != nil || strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("PostgreSQL pod not found for restore")
	}
	return strings.TrimSpace(out), nil
}

func planePassword(ctx context.Context, kubeconfig, namespace, secretName string) (string, error) {
	runner := toolkit.KubectlRunner{}
	out, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "get", "secret", secretName, "-o", "jsonpath={.data.password}")
	if err != nil {
		return "", err
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(out))
	if err != nil || len(decoded) == 0 {
		return "", fmt.Errorf("invalid PostgreSQL secret")
	}
	return string(decoded), nil
}

func functionalRestorePath(dir, name string) (string, error) {
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return "", fmt.Errorf("restore material path is unsafe")
	}
	return dir + string(os.PathSeparator) + name, nil
}

func boundedRestoreError(stderr string) string {
	stderr = strings.TrimSpace(stderr)
	if len(stderr) > 200 {
		stderr = stderr[:200]
	}
	if stderr == "" {
		return "pg_restore returned an error"
	}
	return stderr
}

func statefulSetReplicas(ctx context.Context, kubeconfig, namespace, name string) (int, error) {
	runner := toolkit.KubectlRunner{}
	out, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "get", "statefulset", name, "-o", "jsonpath={.spec.replicas}")
	if err != nil {
		return 0, fmt.Errorf("cannot read %s replicas", name)
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid %s replica count", name)
	}
	return n, nil
}

func scaleStatefulSet(ctx context.Context, kubeconfig, namespace, name string, replicas int) error {
	runner := toolkit.KubectlRunner{}
	if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "scale", "statefulset/"+name, fmt.Sprintf("--replicas=%d", replicas)); err != nil {
		return fmt.Errorf("cannot scale statefulset %s", name)
	}
	return nil
}

func postgresPodImage(ctx context.Context, kubeconfig, namespace string) (string, error) {
	runner := toolkit.KubectlRunner{}
	out, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "get", "pods", "-l", "app.kubernetes.io/name=postgresql", "-o", "jsonpath={.items[0].spec.containers[0].image}")
	if err != nil || strings.TrimSpace(out) == "" {
		return "", fmt.Errorf("PostgreSQL image not found for restore helper")
	}
	return strings.TrimSpace(out), nil
}

func runRestoreCommand(ctx context.Context, kubeconfig, namespace, pod, entryPath, dir string, command ...string) error {
	path, err := functionalRestorePath(dir, entryPath)
	if err != nil {
		return err
	}
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("cannot open restore material")
	}
	defer file.Close()
	var stderr bytes.Buffer
	args := []string{"--kubeconfig", kubeconfig, "-n", namespace, "exec", "-i", pod, "--"}
	args = append(args, command...)
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	cmd.Stdin, cmd.Stderr = file, &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s", boundedRestoreError(stderr.String()))
	}
	return nil
}

func restoreJetStream(ctx context.Context, kubeconfig, namespace, image, entryPath, dir string) error {
	runtime := toolkit.KubectlRunner{}
	helper := "hnb-nats-restore"
	_, _ = runtime.Run(ctx, kubeconfig, nil, "-n", namespace, "delete", "pod", helper, "--ignore-not-found", "--wait=false")
	manifest := fmt.Sprintf(`apiVersion: v1
kind: Pod
metadata:
  name: %s
  namespace: %s
  labels:
    app.kubernetes.io/name: hnb-nats-restore
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  securityContext:
    runAsUser: 1000
    runAsGroup: 1000
    fsGroup: 1000
    fsGroupChangePolicy: OnRootMismatch
  containers:
  - name: restore
    image: %s
    imagePullPolicy: IfNotPresent
    command: ["sh", "-c", "sleep 3600"]
    volumeMounts:
    - name: data
      mountPath: /data
  volumes:
  - name: data
    persistentVolumeClaim:
      claimName: nats-data
`, helper, namespace, image)
	cmd := exec.CommandContext(ctx, "kubectl", "--kubeconfig", kubeconfig, "apply", "-f", "-")
	cmd.Stdin = strings.NewReader(manifest)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("cannot create NATS restore helper: %s", boundedRestoreError(string(out)))
	}
	deleted := false
	defer func() {
		if !deleted {
			_, _ = runtime.Run(context.Background(), kubeconfig, nil, "-n", namespace, "delete", "pod", helper, "--ignore-not-found", "--wait=false")
		}
	}()
	if _, err := runtime.Run(ctx, kubeconfig, nil, "-n", namespace, "wait", "--for=condition=Ready", "pod/"+helper, "--timeout=120s"); err != nil {
		return fmt.Errorf("NATS restore helper did not become ready")
	}
	if err := runRestoreCommand(ctx, kubeconfig, namespace, helper, entryPath, dir, "sh", "-c", "rm -rf /data/jetstream && mkdir -p /data && tar -C /data -xzf -"); err != nil {
		return fmt.Errorf("JetStream restore failed: %w", err)
	}
	_, _ = runtime.Run(ctx, kubeconfig, nil, "-n", namespace, "delete", "pod", helper, "--ignore-not-found", "--wait=true")
	deleted = true
	return nil
}

func applySecrets(ctx context.Context, kubeconfig, namespace, path string) error {
	runner := toolkit.KubectlRunner{}
	if _, err := runner.Run(ctx, kubeconfig, nil, "-n", namespace, "apply", "-f", path, "--server-side=false"); err != nil {
		return fmt.Errorf("identity/KMS secrets restore failed")
	}
	return nil
}
