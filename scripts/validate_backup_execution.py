#!/usr/bin/env python3
"""Fail-closed gate: the HARD-003 backup execution contract cannot drift.

The Go contract in ``pkg/core/backup`` and the SQL schema in migration 120 are
two encodings of the same closed sets. If they drift apart, an executor will
happily write a row the database rejects -- or worse, the database accepts a
value the Go verdict never grades. This gate pins:

1. Every closed set (kinds, planes, verification checks, outcomes, retention
   reasons) is byte-identical between the Go constants and the SQL CHECK
   constraints, and the kind set still covers the requirement text itself.
2. The schema keeps the four guards that make the contract more than type
   theatre: no plaintext key column (only a URI reference), a restore cannot
   reach ``success`` without a passed verification, a restored backup is
   ``ON DELETE RESTRICT``-pinned, and retention has an index to scan.
3. The Go contract stays dependency-free (standard library only) so hnbctl and
   the workers can share it without inheriting a driver or queue client.
4. The migration pair is registered in the rollback gate and the SQL rehearsal
   is wired into ``test-migrations.sh`` with a negative control per closed set.
5. Every engine behind the contract (etcd 3.3, postgres 3.4/3.4b, NATS 3.5,
   Harbor 3.6, secrets 3.7) verifies what it claims: an artifact is promoted
   only after its digest is recomputed and an engine-specific cross-check
   passes (etcd hash/revision, postgres dump magic + PITR probe, NATS tar entry
   set + stream binding, Harbor inner metadata/object half digests, secrets
   age armor + backup-id→secret binding), a restore refuses a live/same target,
   and the semantic checks that belong to 3.8 are reported as failed rather
   than optimistically passed.

Run: python3 scripts/validate_backup_execution.py
"""

from __future__ import annotations

import json
import re
import sys
from pathlib import Path

REPO_ROOT = Path(__file__).resolve().parent.parent

MIGRATION = "database/postgresql/migrations/120_backup_execution_schema.sql"
ROLLBACK = "database/postgresql/migrations/120_backup_execution_schema.rollback.sql"
SQL_TEST = "database/postgresql/scripts/backup_execution_schema_rollback_test.sql"
PHYSICAL_MIGRATION = "database/postgresql/migrations/121_physical_pitr_backup.sql"
PHYSICAL_ROLLBACK = "database/postgresql/migrations/121_physical_pitr_backup.rollback.sql"
PHYSICAL_SQL_TEST = "database/postgresql/scripts/physical_pitr_schema_rollback_test.sql"
REHEARSAL = "database/postgresql/scripts/test-migrations.sh"
MIGRATION_GATE = "scripts/validate_migration_rollback.py"
SPEC = "openspec/changes/production-platform-hardening/specs/platform-production-hardening/spec.md"

CONTRACT_DIR = "pkg/core/backup"
ETCD_EXECUTOR = "pkg/core/backup/etcd/etcd.go"
ETCD_EXECUTOR_TEST = "pkg/core/backup/etcd/etcd_test.go"
POSTGRES_EXECUTOR = "pkg/core/backup/postgres/postgres.go"
POSTGRES_EXECUTOR_TEST = "pkg/core/backup/postgres/postgres_test.go"
POSTGRES_DRILL = "pkg/core/backup/postgres/postgres_pgdrill_test.go"
PHYSICAL_EXECUTOR = "pkg/core/backup/postgres/physical.go"
PHYSICAL_EXECUTOR_TEST = "pkg/core/backup/postgres/physical_test.go"
PHYSICAL_DRILL = "pkg/core/backup/postgres/physical_pgdrill_test.go"
NATS_EXECUTOR = "pkg/core/backup/nats/nats.go"
NATS_EXECUTOR_TEST = "pkg/core/backup/nats/nats_test.go"
NATS_DRILL = "pkg/core/backup/nats/nats_drill_test.go"
HARBOR_EXECUTOR = "pkg/core/backup/harbor/harbor.go"
HARBOR_EXECUTOR_TEST = "pkg/core/backup/harbor/harbor_test.go"
HARBOR_DRILL = "pkg/core/backup/harbor/harbor_drill_test.go"
SECRETS_EXECUTOR = "pkg/core/backup/secrets/secrets.go"
SECRETS_EXECUTOR_TEST = "pkg/core/backup/secrets/secrets_test.go"
SECRETS_DRILL = "pkg/core/backup/secrets/secrets_drill_test.go"
# 3.10 clean-target drill evidence harness + the JSON bundle it emits against
# a real, isolated PostgreSQL instance. The harness is build-tagged and the
# bundle carries only observations a real run can produce.
RESTORE_DRILL_HARNESS = "pkg/core/backup/postgres/restoredrill_evidence_test.go"
RESTORE_DRILL_EVIDENCE = "docs/acceptance/restore-drill-evidence.json"
VERIFICATION = "pkg/core/backup/verification.go"
VERIFICATION_TEST = "pkg/core/backup/verification_test.go"
RETENTION = "pkg/core/backup/retention.go"
RETENTION_TEST = "pkg/core/backup/retention_test.go"
# Executors that implement a full Restore with grading. The physical base
# backup executor reuses the logical postgres Restore path and does not grade
# independently, so it is intentionally not in this set.
ALL_EXECUTOR_GO = [
    ETCD_EXECUTOR,
    POSTGRES_EXECUTOR,
    NATS_EXECUTOR,
    HARBOR_EXECUTOR,
    SECRETS_EXECUTOR,
]

# Go constant type -> (SQL IN-list anchor, Go All* slice variable).
CLOSED_SETS = {
    "kind": ("engine", "AllKinds"),
    "plane": ("plane", "AllPlanes"),
    "check_key": ("check_key", "AllCheckKeys"),
    "outcome": ("outcome", "AllOutcomes"),
    "retention_reason": ("reason", "AllRetentionReasons"),
}

# The kind set must still cover the requirement sentence, not just itself.
KIND_SPEC_NEEDLES = {
    "etcd": "etcd",
    "postgres": "PostgreSQL",
    "nats": "NATS JetStream",
    "harbor": "Harbor",
    "secrets": "secrets",
    "pvc": "PVC",
}

# One negative control per guard in the SQL rehearsal.
SQL_NEGATIVE_CONTROLS = [
    "engine CHECK missing",
    "plane_scope CHECK missing",
    "digest_format CHECK missing",
    "key_ref_scheme CHECK missing",
    "retain_after_created CHECK missing",
    "verification_required CHECK missing",
    "outcome CHECK missing",
    "verification uniqueness missing",
    "retention reason CHECK missing",
    "ON DELETE RESTRICT missing",
]

# One negative control per PITR invariant in the 121 rehearsal.
PHYSICAL_NEGATIVE_CONTROLS = [
    "physical_anchor CHECK missing",
    "physical_range CHECK missing",
    "timeline_positive CHECK missing",
    "wal_archive_ref_scheme CHECK missing",
    "pitr_single_target CHECK missing",
    "plane_scope CHECK missing",
    "engine CHECK missing after replacement",
]

KEY_MATERIAL_COLUMN_RE = re.compile(r"key|secret|credential|token", re.I)
ADD_COLUMN_RE = re.compile(r"ADD\s+COLUMN\s+(?:IF\s+NOT\s+EXISTS\s+)?(\w+)", re.I)
GO_IMPORT_RE = re.compile(r'^\s*(?:[\w.]+\s+)?"([^"]+)"\s*$', re.M)


def read(root: Path, rel: str) -> str:
    path = root / rel
    if not path.is_file():
        raise FileNotFoundError(f"{rel}: required file is missing")
    return path.read_text(encoding="utf-8")


def has_all(text: str, needles: tuple[str, ...]) -> bool:
    return all(needle in text for needle in needles)


def go_consts(text: str, type_name: str) -> dict[str, str]:
    pattern = re.compile(r'^\s*(\w+)\s+' + type_name + r'\s*=\s*"([^"]+)"', re.M)
    return {match.group(1): match.group(2) for match in pattern.finditer(text)}


def go_slice(text: str, var: str) -> list[str]:
    match = re.search(r"var\s+" + var + r"\s*=\s*\[\]\w+\{([^}]*)\}", text, re.S)
    if not match:
        raise ValueError(f"{var}: slice literal not found")
    return [item.strip() for item in match.group(1).split(",") if item.strip()]


def go_set_values(text: str, type_name: str, var: str) -> list[str]:
    consts = go_consts(text, type_name)
    values = []
    for name in go_slice(text, var):
        if name not in consts:
            raise ValueError(f"{var}: {name} has no {type_name} constant")
        values.append(consts[name])
    return values


def sql_in_list(sql: str, anchor: str) -> list[str] | None:
    match = re.search(r"\b" + re.escape(anchor) + r"\s+IN\s*\(([^)]*)\)", sql, re.I | re.S)
    if not match:
        return None
    return [item.strip().strip("'") for item in match.group(1).split(",") if item.strip()]


def evaluate(root: Path) -> dict:
    failures: list[str] = []
    checks = 0

    def check(ok: bool, code: str) -> None:
        nonlocal checks
        checks += 1
        if not ok:
            failures.append(code)

    # ---- presence ---------------------------------------------------------
    try:
        forward = read(root, MIGRATION)
        rollback = read(root, ROLLBACK)
        sql_test = read(root, SQL_TEST)
        physical_migration = read(root, PHYSICAL_MIGRATION)
        physical_rollback = read(root, PHYSICAL_ROLLBACK)
        physical_sql_test = read(root, PHYSICAL_SQL_TEST)
    except FileNotFoundError as err:
        return {"coherent": False, "failures": ["MIGRATION_PRESENT"], "checkCount": 1, "detail": str(err)}
    check(bool(rollback.strip()), "ROLLBACK_PRESENT")

    contract = {}
    for name in ("execution.go", "verification.go", "retention.go"):
        try:
            contract[name] = read(root, f"{CONTRACT_DIR}/{name}")
        except FileNotFoundError:
            failures.append("CONTRACT_PRESENT")
            contract[name] = ""
    checks += 1
    if not all(contract.values()):
        failures.append("CONTRACT_PRESENT")

    # ---- 1. closed-set parity --------------------------------------------
    type_names = {
        "kind": "Kind",
        "plane": "Plane",
        "check_key": "CheckKey",
        "outcome": "Outcome",
        "retention_reason": "RetentionReason",
    }
    sources = {
        "kind": contract["execution.go"],
        "plane": contract["execution.go"],
        "check_key": contract["verification.go"],
        "outcome": contract["verification.go"],
        "retention_reason": contract["retention.go"],
    }
    for set_name, (anchor, var) in CLOSED_SETS.items():
        try:
            go_values = go_set_values(sources[set_name], type_names[set_name], var)
        except ValueError:
            check(False, f"{set_name.upper()}_SET_PARITY")
            continue
        # 121 replaced 120's engine CHECK, so the engine set is read from the
        # latest migration that defines it.
        source_sql = physical_migration if set_name == "kind" else forward
        sql_values = sql_in_list(source_sql, anchor) or sql_in_list(forward, anchor)
        code = f"{set_name.upper()}_SET_PARITY"
        if sql_values is None:
            check(False, code)
            continue
        # Order-insensitive equality: both sides must be the same set, with no
        # extra member on either side.
        check(sorted(set(go_values)) == sorted(set(sql_values)) and len(go_values) == len(set(go_values)), code)

    # The replacement must widen the set, not rewrite it: every engine 120 shipped
    # has to survive in 121.
    original_kinds = sql_in_list(forward, "engine") or []
    widened_kinds = sql_in_list(physical_migration, "engine") or []
    check(
        bool(original_kinds) and set(original_kinds).issubset(set(widened_kinds)) and len(widened_kinds) == len(original_kinds) + 1,
        "ENGINE_SET_WIDENED_NOT_REWRITTEN",
    )

    # ---- 2. spec coverage of the kind set --------------------------------
    try:
        spec = read(root, SPEC)
    except FileNotFoundError:
        spec = ""
    kinds = go_set_values(contract["execution.go"], "Kind", "AllKinds")
    spec_ok = bool(spec) and all(
        needle in spec for kind, needle in KIND_SPEC_NEEDLES.items() if kind in kinds
    )
    check(spec_ok, "KIND_SPEC_COVERAGE")

    # ---- 3. schema guards ------------------------------------------------
    key_columns = [
        name for name in ADD_COLUMN_RE.findall(forward) if KEY_MATERIAL_COLUMN_RE.search(name)
    ]
    check(key_columns == ["encryption_key_ref"], "NO_PLAINTEXT_KEY_COLUMN")

    key_ref_block = re.search(
        r"backup_tasks_key_ref_scheme.*?CHECK\s*\(([^;]*)\)", forward, re.S
    )
    check(
        bool(key_ref_block) and "://" in key_ref_block.group(1),
        "KEY_REF_IS_URI",
    )

    check(
        "restore_tasks_verification_required" in forward
        and "verification_status = 'passed'" in forward
        and "restored_at IS NOT NULL" in forward,
        "RESTORE_REQUIRES_VERIFICATION",
    )

    pin = re.search(
        r"source_backup_task_id\s+UUID\s+REFERENCES\s+backup_tasks\s*\(\s*id\s*\)\s+ON\s+DELETE\s+RESTRICT",
        forward,
        re.I | re.S,
    )
    cascade = re.search(r"source_backup_task_id[^,;]*ON\s+DELETE\s+CASCADE", forward, re.I | re.S)
    check(bool(pin) and cascade is None, "SOURCE_BACKUP_PINNED")

    check(
        "idx_backup_tasks_retain_until" in forward
        and re.search(r"ON\s+backup_tasks\s*\(\s*retain_until\s*\)", forward, re.I) is not None,
        "RETENTION_SCAN_INDEX",
    )

    # The rollback must reverse the two evidence tables and the pin.
    check(
        "DROP TABLE IF EXISTS backup_verifications" in rollback
        and "DROP TABLE IF EXISTS backup_retention_evaluations" in rollback
        and "DROP COLUMN IF EXISTS source_backup_task_id" in rollback,
        "ROLLBACK_COVERS_EVIDENCE",
    )

    # ---- 4. dependency-free contract ------------------------------------
    external: list[str] = []
    for name, text in contract.items():
        for path in GO_IMPORT_RE.findall(text):
            if "." in path.split("/")[0]:
                external.append(f"{name}:{path}")
    check(not external, "CONTRACT_STDLIB_ONLY")

    # ---- 5. registry fails closed --------------------------------------
    execution = contract["execution.go"]
    check(
        "ErrUnsupportedKind" in execution
        and "already registered" in execution
        and "if !ok {" in execution,
        "REGISTRY_FAIL_CLOSED",
    )

    # ---- 5b. etcd executor (HARD-003 3.3) --------------------------------
    try:
        executor = read(root, ETCD_EXECUTOR)
        executor_test = read(root, ETCD_EXECUTOR_TEST)
    except FileNotFoundError:
        executor, executor_test = "", ""
    check(bool(executor) and bool(executor_test), "ETCD_EXECUTOR_PRESENT")

    check(
        "func (e *Executor) Kind() backup.Kind { return backup.KindEtcd }" in executor,
        "ETCD_EXECUTOR_KIND",
    )
    check(
        "fileDigest(" in executor
        and "digest != art.Digest || size != art.SizeBytes" in executor,
        "ETCD_VERIFY_RECOMPUTES_DIGEST",
    )
    # A snapshot can be swapped for a different, structurally valid snapshot of
    # the same size. Only the etcd-internal hash and revision catch that, so both
    # must be compared against the manifest.
    check(
        "status.Hash != record.Hash || status.Revision != record.Revision" in executor,
        "ETCD_VERIFY_CROSSCHECKS_STATUS",
    )
    check(
        "if !req.Isolated {" in executor and "ErrNotIsolated" in executor,
        "ETCD_RESTORE_REQUIRES_ISOLATION",
    )

    def check_result_is_failed(key: str) -> bool:
        match = re.search(r"Key:\s*backup\." + key + r",\s*Outcome:\s*backup\.(\w+)", executor)
        return bool(match) and match.group(1) == "OutcomeFailed"

    # These four are HARD-003 3.8 work. Until they exist the executor must report
    # them as failed observations; marking any of them passed would let an
    # unverified restore grade successful.
    check(
        all(
            check_result_is_failed(key)
            for key in ("CheckTenantIdentity", "CheckSecrets", "CheckAuditContinuity", "CheckRPO")
        ),
        "ETCD_SEMANTIC_CHECKS_FAIL_CLOSED",
    )

    # An artifact is only promoted after it verified; a failed save or a corrupt
    # snapshot must never leave a *.snapshot behind.
    verify_at = executor.find("if err := status.verify(); err != nil {")
    promote_at = executor.find("os.Rename(tmpPath, e.snapshotPath(backupID))")
    check(0 <= verify_at < promote_at, "ETCD_PROMOTE_AFTER_VERIFY")
    check(
        "_ = os.Remove(e.manifestPath(backupID))" in executor
        and "os.Remove(e.snapshotPath" not in executor,
        "ETCD_FAILED_BACKUP_LEAVES_NOTHING",
    )
    # A failed restore keeps the previous backup set (spec: HARD-003 scenario 1).
    check(
        "os.RemoveAll(dataDir)" in executor and "os.Remove(e.snapshotPath" not in executor,
        "ETCD_RESTORE_KEEPS_PREVIOUS_SET",
    )
    check(
        "os.Chmod(tmpPath, 0o600)" in executor,
        "ETCD_SNAPSHOT_PERMISSIONS",
    )
    check(
        "an empty snapshot is not a backup" in executor
        and "refusing to treat an empty snapshot as a backup" in executor,
        "ETCD_REJECTS_EMPTY_SNAPSHOT",
    )

    executor_imports = GO_IMPORT_RE.findall(executor)
    outside_contract = [
        path
        for path in executor_imports
        if "." in path.split("/")[0] and not path.startswith("github.com/F31/hnb/pkg/core/backup")
    ]
    check(not outside_contract, "ETCD_EXECUTOR_STDLIB_ONLY")

    negative_tests = [
        "TestVerifyDetectsTamperedBytes",
        "TestVerifyDetectsSwappedSnapshotWithSameShape",
        "TestVerifyDetectsArtifactManifestMismatch",
        "TestRestoreRefusesLiveTarget",
        "TestRestoreNeverGradesPassedBeforeSemanticChecks",
        "TestBackupRejectsEmptySnapshot",
        "TestRegistryRegistersEtcdExecutor",
    ]
    check(all(name in executor_test for name in negative_tests), "ETCD_EXECUTOR_NEGATIVE_TESTS")

    # ---- 5c. postgres plane executor (HARD-003 3.4) ----------------------
    try:
        pg_executor = read(root, POSTGRES_EXECUTOR)
        pg_executor_test = read(root, POSTGRES_EXECUTOR_TEST)
        pg_drill = read(root, POSTGRES_DRILL)
    except FileNotFoundError:
        pg_executor, pg_executor_test, pg_drill = "", "", ""
    check(
        bool(pg_executor) and bool(pg_executor_test) and bool(pg_drill),
        "POSTGRES_EXECUTOR_PRESENT",
    )
    check(
        "func (e *Executor) Kind() backup.Kind { return backup.KindPostgres }" in pg_executor,
        "POSTGRES_EXECUTOR_KIND",
    )
    # "Back up all three planes" is three artifacts, not one. A backup that does
    # not name a plane must be refused rather than guessed.
    check(
        "ErrPlaneRequired" in pg_executor and "return backup.Artifact{}, ErrPlaneRequired" in pg_executor,
        "POSTGRES_REQUIRES_EXPLICIT_PLANE",
    )
    # The DSN carries a password. The sidecar may record the host, never the DSN.
    check(
        'json:"sourceHost"' in pg_executor
        and 'json:"sourceDsn"' not in pg_executor
        and 'json:"dsn"' not in pg_executor,
        "POSTGRES_NO_DSN_IN_MANIFEST",
    )
    # A zero-length file or an HTML error page must never become a dump artifact.
    # The needle is the comparison, not the word: a comment mentioning "PGDMP"
    # must not satisfy this check.
    check(
        "verifyDumpMagic" in pg_executor
        and 'if string(header) != "PGDMP" {' in pg_executor,
        "POSTGRES_REJECTS_FAKE_DUMP",
    )
    # An unreadable archiving probe must abort: recording "PITR ready" without
    # evidence would be a false claim inside the artifact.
    check(
        'len(fields) != 5' in pg_executor and "status.Ready = true" in pg_executor,
        "POSTGRES_PITR_PROBE_FAIL_CLOSED",
    )
    check(
        "ErrPITRUnavailable" in pg_executor
        and "func (e *Executor) RestorePITR(" in pg_executor
        and "return ErrPITRUnavailable" in pg_executor,
        "POSTGRES_PITR_REFUSES_LOGICAL",
    )
    check(
        "if !req.Isolated {" in pg_executor and "ErrNotIsolated" in pg_executor,
        "POSTGRES_RESTORE_REQUIRES_ISOLATION",
    )
    check(
        "has no isolated scratch DSN" in pg_executor,
        "POSTGRES_RESTORE_REQUIRES_SCRATCH",
    )

    def pg_check_result_is_failed(key: str) -> bool:
        match = re.search(r"Key:\s*backup\." + key + r",\s*Outcome:\s*backup\.(\w+)", pg_executor)
        return bool(match) and match.group(1) == "OutcomeFailed"

    check(
        all(
            pg_check_result_is_failed(key)
            for key in ("CheckTenantIdentity", "CheckSecrets", "CheckAuditContinuity", "CheckRPO")
        ),
        "POSTGRES_SEMANTIC_CHECKS_FAIL_CLOSED",
    )

    pg_magic_at = pg_executor.find("if err := verifyDumpMagic(tmpPath); err != nil {")
    pg_promote_at = pg_executor.find("os.Rename(tmpPath, e.dumpPath(backupID))")
    check(0 <= pg_magic_at < pg_promote_at, "POSTGRES_PROMOTE_AFTER_VERIFY")
    check(
        "_ = os.Remove(e.manifestPath(backupID))" in pg_executor
        and "os.Remove(e.dumpPath" not in pg_executor,
        "POSTGRES_FAILED_BACKUP_LEAVES_NOTHING",
    )
    check("os.Chmod(tmpPath, 0o600)" in pg_executor, "POSTGRES_DUMP_PERMISSIONS")

    pg_imports = GO_IMPORT_RE.findall(pg_executor)
    pg_outside = [
        path
        for path in pg_imports
        if "." in path.split("/")[0] and not path.startswith("github.com/F31/hnb/pkg/core/backup")
    ]
    check(not pg_outside, "POSTGRES_EXECUTOR_STDLIB_ONLY")

    # The rehearsal needs a live server, so it must stay behind a build tag and
    # skip without a DSN. Otherwise a plain `go test` would either fail or, worse,
    # look like it ran.
    check(
        pg_drill.startswith("//go:build pgdrill") and "HNB_PG_DRILL_DSN" in pg_drill and "t.Skip(" in pg_drill,
        "POSTGRES_DRILL_TAGGED_AND_SKIPPABLE",
    )
    pg_negative_tests = [
        "TestBackupRequiresExplicitPlane",
        "TestBackupRejectsNonPGDMPFile",
        "TestBackupFailsWhenPITRProbeIsUnreadable",
        "TestVerifyDetectsTamperedDump",
        "TestVerifyDetectsPlaneSwap",
        "TestRestoreRefusesLiveTarget",
        "TestRestoreRequiresScratchDSN",
        "TestRestoreNeverGradesPassedBeforeSemanticChecks",
        "TestRestorePITRRefusesLogicalArtifact",
        "TestPlanesAreSortedAndRegistryAccepts",
    ]
    check(all(name in pg_executor_test for name in pg_negative_tests), "POSTGRES_NEGATIVE_TESTS")

    # ---- 5d. physical base backup + PITR (HARD-003 3.4b) ------------------
    # The rollback must reverse *every* added column and restore 120's six-value
    # engine set; a partial rollback would leave a table nothing can describe.
    check(
        all(
            f"DROP COLUMN IF EXISTS {name};" in physical_rollback
            for name in (
                "base_backup_start_lsn",
                "base_backup_stop_lsn",
                "base_backup_timeline",
                "wal_archive_ref",
                "pitr_target_lsn",
                "pitr_target_time",
            )
        )
        and "CHECK (engine IS NULL OR engine IN ('etcd', 'postgres', 'nats', 'harbor', 'secrets', 'pvc'))"
        in physical_rollback,
        "PHYSICAL_ROLLBACK_REVERSES_EVERY_COLUMN",
    )
    try:
        physical = read(root, PHYSICAL_EXECUTOR)
        physical_test = read(root, PHYSICAL_EXECUTOR_TEST)
        physical_drill = read(root, PHYSICAL_DRILL)
    except FileNotFoundError:
        physical, physical_test, physical_drill = "", "", ""
    check(
        bool(physical) and bool(physical_test) and bool(physical_drill),
        "PHYSICAL_EXECUTOR_PRESENT",
    )
    check(
        "func (p *Physical) Kind() backup.Kind { return backup.KindPostgresPhysical }" in physical,
        "PHYSICAL_EXECUTOR_KIND",
    )
    # The contract change is the whole point of 3.4b: a physical artifact is
    # cluster-wide, so a plane on it must be rejected rather than ignored.
    check(
        'a.Kind == KindPostgresPhysical && a.Plane != ""' in contract["execution.go"]
        and "cluster-wide" in contract["execution.go"]
        and 'KindPostgresPhysical Kind = "postgres-physical"' in contract["execution.go"],
        "PHYSICAL_KIND_IS_CLUSTER_WIDE",
    )
    # A base backup with no WAL archive cannot be replayed. Refusing up front is
    # the only honest answer; taking it anyway produces an artifact that lies.
    check(
        "ErrArchiveNotConfigured" in physical
        and "if !status.Ready {" in physical
        and "return backup.Artifact{}, fmt.Errorf(\"%w (wal_level=" in physical,
        "PHYSICAL_REQUIRES_ARCHIVING",
    )
    check(
        "ErrPhysicalScope" in physical and "req.Scope" in physical,
        "PHYSICAL_REFUSES_PLANE_SCOPE",
    )
    # The recovery anchor must come from backup_label, not from "when we
    # started": a checkpoint makes those two different.
    check(
        "func readBackupLabel(" in physical
        and 'case "START WAL LOCATION":' in physical
        and 'case "START TIMELINE":' in physical
        and 'backupLabelFile' in physical,
        "PHYSICAL_ANCHOR_FROM_BACKUP_LABEL",
    )
    check(
        "func requireDataDir(" in physical
        and 'filepath.Join("global", "pg_control")' in physical
        and '"PG_VERSION"' in physical
        and '"pg_wal"' in physical,
        "PHYSICAL_REQUIRES_STARTABLE_DIR",
    )
    # A digest over bytes alone would let two different clusters collide; the
    # relative path is part of the identity.
    check(
        'fmt.Fprintf(hash, "%s\\x00%d\\x00", filepath.ToSlash(rel), info.Size())' in physical,
        "PHYSICAL_DIGEST_INCLUDES_NAMES",
    )
    check(
        "backup_label says %s/timeline %d, manifest says %s/timeline %d" in physical,
        "PHYSICAL_VERIFY_CROSSCHECKS_LABEL",
    )
    check(
        "func (p *Physical) RestorePITR(" in physical
        and "if !target.Isolated {" in physical
        and "ErrTargetNotEmpty" in physical
        and "ErrPITRTargetRequired" in physical
        and "ErrPITRTargetBeforeBackup" in physical,
        "PHYSICAL_RESTORE_REFUSES_UNSAFE_TARGET",
    )
    check(
        "func writeRecoverySettings(" in physical
        and "restore_command = '%s'" in physical
        and "recovery_target_lsn = '%s'" in physical
        and "recovery_target_action = '%s'" in physical
        and "restoreSignal" in physical,
        "PHYSICAL_RESTORE_WRITES_RECOVERY",
    )
    # "Recovered" is an observation, not a return value: the verifier must
    # refuse a target that is still replaying and fail on a mismatched probe.
    check(
        "func (p *Physical) VerifyPITR(" in physical
        and "ErrStillInRecovery" in physical
        and "ErrPITRProbeFailed" in physical
        and "inRecovery, err := parseBool(raw)" in physical
        and "if inRecovery {" in physical,
        "PHYSICAL_VERIFY_PITR_FAIL_CLOSED",
    )
    check(
        "func validateWALArchiveRef(" in physical
        and "strings.Contains(ref, \"@\")" in physical
        and "credentialRE" in physical,
        "PHYSICAL_WAL_REF_NO_CREDENTIALS",
    )
    physical_imports = GO_IMPORT_RE.findall(physical)
    physical_outside = [
        path
        for path in physical_imports
        if "." in path.split("/")[0] and not path.startswith("github.com/F31/hnb/pkg/core/backup")
    ]
    check(not physical_outside, "PHYSICAL_EXECUTOR_STDLIB_ONLY")
    check(
        "func parseBool(" in physical
        and 'case "t", "true":' in physical
        and 'case "f", "false":' in physical
        and "inRecovery, err := parseBool(fields[3])" in pg_executor,
        "PHYSICAL_BOOLEAN_PARSED_EXPLICITLY",
    )
    physical_negative_tests = [
        "TestPhysicalBackupRefusesPlaneScope",
        "TestPhysicalBackupRefusesUnarchivedInstance",
        "TestPhysicalBackupRefusesUnstartableDirectory",
        "TestPhysicalVerifyDetectsTampering",
        "TestPhysicalVerifyDetectsAnchorDrift",
        "TestPhysicalArtifactRejectsPlane",
        "TestRestorePITRRefusesUnsafeTargets",
        "TestVerifyPITRDetectsStillReplaying",
        "TestVerifyPITRDetectsWrongTarget",
        "TestDirDigestIsNameSensitive",
        "TestParseBoolAcceptsBothPsqlShapes",
    ]
    check(all(name in physical_test for name in physical_negative_tests), "PHYSICAL_NEGATIVE_TESTS")
    check(
        physical_drill.startswith("//go:build pgdrill")
        and "HNB_PG_PHYSICAL_DRILL" in physical_drill
        and "t.Skip(" in physical_drill,
        "PHYSICAL_DRILL_TAGGED_AND_SKIPPABLE",
    )
    missing_physical_controls = [
        needle for needle in PHYSICAL_NEGATIVE_CONTROLS if needle not in physical_sql_test
    ]
    check(not missing_physical_controls, "PHYSICAL_SQL_NEGATIVE_CONTROLS")
    check(
        "base_backup_start_lsn PG_LSN" in physical_migration
        and "base_backup_stop_lsn PG_LSN" in physical_migration
        and "base_backup_stop_lsn >= base_backup_start_lsn" in physical_migration,
        "PHYSICAL_ANCHOR_TYPED_AND_ORDERED",
    )
    squashed_migration = " ".join(physical_migration.split())
    check(
        "(engine = 'postgres-physical') = ( base_backup_start_lsn IS NOT NULL"
        " AND base_backup_stop_lsn IS NOT NULL"
        " AND base_backup_timeline IS NOT NULL" in squashed_migration,
        "PHYSICAL_ANCHOR_BOUND_TO_ENGINE",
    )
    check(
        "restore_tasks_pitr_single_target" in physical_migration
        and "NOT (pitr_target_lsn IS NOT NULL AND pitr_target_time IS NOT NULL)" in physical_migration,
        "PHYSICAL_PITR_SINGLE_TARGET",
    )
    check(
        "wal_archive_ref !~ '@'" in physical_migration
        and "(password|secret|token)=" in physical_migration,
        "PHYSICAL_WAL_REF_REJECTS_CREDENTIALS",
    )

    # ---- 5e. NATS JetStream executor (HARD-003 3.5) ---------------------
    try:
        nats = read(root, NATS_EXECUTOR)
        nats_test = read(root, NATS_EXECUTOR_TEST)
        nats_drill = read(root, NATS_DRILL)
    except FileNotFoundError:
        nats, nats_test, nats_drill = "", "", ""
    check(
        bool(nats) and bool(nats_test) and bool(nats_drill),
        "NATS_EXECUTOR_PRESENT",
    )
    check(
        "func (e *Executor) Kind() backup.Kind { return backup.KindNATS }" in nats,
        "NATS_EXECUTOR_KIND",
    )
    # One artifact is one stream (as one postgres artifact is one plane). A
    # backup that does not name its stream must be refused, not guessed.
    check(
        "ErrStreamRequired" in nats
        and "return backup.Artifact{}, ErrStreamRequired" in nats,
        "NATS_REQUIRES_EXPLICIT_STREAM",
    )
    # The server URL can carry a token/password. Only its bare host may be
    # written to the sidecar, and a manifest that ever carried credentials is
    # rejected on read.
    check(
        'json:"sourceHost"' in nats
        and 'json:"serverUrl"' not in nats
        and "sourceHost(e.cfg.ServerURL)" in nats
        and "credentialRe.Match(payload)" in nats,
        "NATS_NO_CREDENTIALS_IN_MANIFEST",
    )
    # Empty streams and truncated/HTML "backups" are not restore points.
    check(
        "an empty stream is not a backup" in nats
        and "func tarEntries(" in nats
        and "func verifyTarHasContent(" in nats,
        "NATS_REJECTS_EMPTY_STREAM_OR_FAKE_TAR",
    )
    check(
        "digest != art.Digest || size != art.SizeBytes" in nats,
        "NATS_VERIFY_RECOMPUTES_DIGEST",
    )
    # Re-hashing alone cannot catch a swapped-but-rehashed backup of another
    # stream. Both the tar member set and the artifact->stream binding must be
    # cross-checked against the manifest.
    check(
        "!sameStringSet(entries, record.TarEntries)" in nats
        and '!strings.HasPrefix(art.BackupID, "nats-"+record.Stream.Stream+"-")' in nats,
        "NATS_VERIFY_CROSSCHECKS_STREAM",
    )
    check(
        "if !req.Isolated {" in nats and "ErrNotIsolated" in nats,
        "NATS_RESTORE_REQUIRES_ISOLATION",
    )
    check(
        "sameServer(e.cfg.ServerURL, req.Target)" in nats and "ErrSameTarget" in nats,
        "NATS_RESTORE_REFUSES_SAME_SERVER",
    )

    def nats_check_result_is_failed(key: str) -> bool:
        match = re.search(r"Key:\s*backup\." + key + r",\s*Outcome:\s*backup\.(\w+)", nats)
        return bool(match) and match.group(1) == "OutcomeFailed"

    check(
        all(
            nats_check_result_is_failed(key)
            for key in ("CheckTenantIdentity", "CheckSecrets", "CheckAuditContinuity", "CheckRPO")
        ),
        "NATS_SEMANTIC_CHECKS_FAIL_CLOSED",
    )
    verify_at = nats.find("if err := verifyTarHasContent(entries); err != nil {")
    promote_at = nats.find("os.Rename(tmpPath, e.backupPath(backupID))")
    check(0 <= verify_at < promote_at, "NATS_PROMOTE_AFTER_VERIFY")
    check(
        "_ = os.Remove(e.manifestPath(backupID))" in nats
        and "os.Remove(e.backupPath" not in nats,
        "NATS_FAILED_BACKUP_LEAVES_NOTHING",
    )
    nats_imports = GO_IMPORT_RE.findall(nats)
    nats_outside = [
        path
        for path in nats_imports
        if "." in path.split("/")[0] and not path.startswith("github.com/F31/hnb/pkg/core/backup")
    ]
    check(not nats_outside, "NATS_EXECUTOR_STDLIB_ONLY")
    nats_negative_tests = [
        "TestBackupRequiresExplicitStream",
        "TestBackupRejectsEmptyStreamState",
        "TestBackupRejectsNameMismatchInProbe",
        "TestBackupKeepsCredentialsOutOfManifest",
        "TestVerifyDetectsTamperedBytes",
        "TestVerifyDetectsSwappedEntrySet",
        "TestVerifyDetectsStreamNameMismatch",
        "TestRestoreRefusesLiveTarget",
        "TestRestoreRefusesSameServer",
        "TestRestoreNeverGradesPassedBeforeSemanticChecks",
        "TestRegistryRegistersNATSEncoding",
    ]
    check(all(name in nats_test for name in nats_negative_tests), "NATS_NEGATIVE_TESTS")
    # The real-server rehearsal must stay behind a build tag and skip without a
    # live source/target pair, so a plain `go test` never claims a drill ran.
    check(
        nats_drill.startswith("//go:build natsdrill")
        and "HNB_NATS_DRILL_URL" in nats_drill
        and "t.Skip(" in nats_drill,
        "NATS_DRILL_TAGGED_AND_SKIPPABLE",
    )

    # ---- 5f. Harbor metadata + object-store executor (HARD-003 3.6) ----
    try:
        harbor = read(root, HARBOR_EXECUTOR)
        harbor_test = read(root, HARBOR_EXECUTOR_TEST)
        harbor_drill = read(root, HARBOR_DRILL)
    except FileNotFoundError:
        harbor, harbor_test, harbor_drill = "", "", ""
    check(
        bool(harbor) and bool(harbor_test) and bool(harbor_drill),
        "HARBOR_EXECUTOR_PRESENT",
    )
    check(
        "func (e *Executor) Kind() backup.Kind { return backup.KindHarbor }" in harbor,
        "HARBOR_EXECUTOR_KIND",
    )
    # A Harbor restore point is two halves bound into one bundle. A scope would
    # let two "planes" share the pair, so it must be refused.
    check(
        "ErrScopeNotAllowed" in harbor
        and "return backup.Artifact{}, ErrScopeNotAllowed" in harbor,
        "HARBOR_IS_CLUSTER_WIDE",
    )
    # Freshness: a fake dump, a truncated dump and an empty object tar must all
    # be rejected before a bundle is promoted.
    check(
        'string(header) != "PGDMP"' in harbor
        and "metadataSize < minMetadataDumpBytes" in harbor
        and "len(objectMembers) == 0" in harbor,
        "HARBOR_REJECTS_EMPTY_HALVES",
    )
    # Credentials/DSN never persisted; only bare host provenance, rejected on
    # read if a URL or secret ever sneaks in.
    check(
        'json:"metadataHost"' in harbor
        and 'json:"metadataDsn"' not in harbor
        and "credentialRe.Match(payload)" in harbor
        and 'strings.Contains(record.ObjectHost, "://")' in harbor,
        "HARBOR_NO_CREDENTIALS_IN_MANIFEST",
    )
    check(
        "digest != art.Digest || size != art.SizeBytes" in harbor,
        "HARBOR_VERIFY_RECOMPUTES_DIGEST",
    )
    # Re-tarring the bundle with a swapped half and fixing only the outer digest
    # must still fail: each inner half is re-hashed against the manifest.
    check(
        "mdDigest != record.MetadataDigest" in harbor
        and "objDigest != record.ObjectDigest" in harbor
        and "len(objectNames) != record.ObjectMembers" in harbor,
        "HARBOR_VERIFY_CROSSCHECKS_BOTH_HALVES",
    )
    check(
        "if !req.Isolated {" in harbor and "ErrNotIsolated" in harbor,
        "HARBOR_RESTORE_REQUIRES_ISOLATION",
    )
    # Scratch targets must be configured and must differ from both live sources.
    check(
        "ErrSameTarget" in harbor
        and "e.cfg.ScratchMetadataDSN == e.cfg.MetadataDSN" in harbor
        and "e.cfg.ScratchObjectDir == e.cfg.ObjectSource" in harbor,
        "HARBOR_RESTORE_REFUSES_SAME_TARGET",
    )

    def harbor_check_result_is_failed(key: str) -> bool:
        match = re.search(r"Key:\s*backup\." + key + r",\s*Outcome:\s*backup\.(\w+)", harbor)
        return bool(match) and match.group(1) == "OutcomeFailed"

    check(
        all(
            harbor_check_result_is_failed(key)
            for key in ("CheckTenantIdentity", "CheckSecrets", "CheckAuditContinuity", "CheckRPO")
        ),
        "HARBOR_SEMANTIC_CHECKS_FAIL_CLOSED",
    )
    # Promotion is a rename of the freshly hashed bundle; verification of both
    # halves must happen first, and a failed backup leaves no sidecar behind.
    verify_at = harbor.find("if err := verifyDumpMagic(metadataPath); err != nil {")
    promote_at = harbor.find("os.Rename(bundlePath, e.bundlePath(backupID))")
    check(0 <= verify_at < promote_at, "HARBOR_PROMOTE_AFTER_VERIFY")
    check(
        "_ = os.Remove(e.manifestPath(backupID))" in harbor
        and "os.Remove(e.bundlePath" not in harbor,
        "HARBOR_FAILED_BACKUP_LEAVES_NOTHING",
    )
    # Restore unpacks the object tar into the isolated scratch dir, rejecting
    # path traversal rather than trusting archive member names.
    check(
        "func unpackTarToDir(" in harbor
        and 'strings.Contains(name, "/../")' in harbor,
        "HARBOR_RESTORE_REJECTS_PATH_TRAVERSAL",
    )
    harbor_imports = GO_IMPORT_RE.findall(harbor)
    harbor_outside = [
        path
        for path in harbor_imports
        if "." in path.split("/")[0] and not path.startswith("github.com/F31/hnb/pkg/core/backup")
    ]
    check(not harbor_outside, "HARBOR_EXECUTOR_STDLIB_ONLY")
    harbor_negative_tests = [
        "TestBackupRejectsScope",
        "TestBackupRejectsFakeDump",
        "TestBackupRejectsTruncatedDump",
        "TestBackupRejectsEmptyObjectTar",
        "TestBackupKeepsCredentialsOutOfManifest",
        "TestVerifyDetectsTamperedBundle",
        "TestVerifyDetectsSwappedInnerHalf",
        "TestRestoreRefusesLiveTarget",
        "TestRestoreRefusesSameTarget",
        "TestRestoreNeverGradesPassedBeforeSemanticChecks",
        "TestRegistryRegistersHarborExecutor",
    ]
    check(all(name in harbor_test for name in harbor_negative_tests), "HARBOR_NEGATIVE_TESTS")
    check(
        harbor_drill.startswith("//go:build harbordrill")
        and "HNB_HARBOR_DRILL_DSN" in harbor_drill
        and "t.Skip(" in harbor_drill,
        "HARBOR_DRILL_TAGGED_AND_SKIPPABLE",
    )

    # ---- 5g. secrets/master-key executor (HARD-003 3.7) -----------------
    try:
        secrets = read(root, SECRETS_EXECUTOR)
        secrets_test = read(root, SECRETS_EXECUTOR_TEST)
        secrets_drill = read(root, SECRETS_DRILL)
    except FileNotFoundError:
        secrets, secrets_test, secrets_drill = "", "", ""
    check(
        bool(secrets) and bool(secrets_test) and bool(secrets_drill),
        "SECRETS_EXECUTOR_PRESENT",
    )
    check(
        "func (e *Executor) Kind() backup.Kind { return backup.KindSecrets }" in secrets,
        "SECRETS_EXECUTOR_KIND",
    )
    # One secret per artifact: an empty/unsafe scope must be refused, else one
    # archive could claim to be all secrets.
    check(
        "ErrScopeRequired" in secrets
        and "if scope == \"\"" in secrets
        and "func safeName(" in secrets,
        "SECRETS_REQUIRES_SAFE_SCOPE",
    )
    # Plaintext is never persisted: source is handed to an encryption CLI, the
    # plaintext work file is removed before promotion, and only age armor is
    # accepted as a real ciphertext.
    check(
        'ageHeader = "-----BEGIN AGE ENCRYPTED FILE-----"' in secrets
        and "os.Remove(plainPath)" in secrets
        and 'string(header) != ageHeader' in secrets,
        "SECRETS_ENCRYPT_ONLY_NEVER_PLAINTEXT",
    )
    # Inline credential assignments and plaintext keyRef are rejected both on
    # input and when a manifest is read back.
    check(
        "credentialRe.Match(plain)" in secrets
        and "credentialRe.Match(payload)" in secrets
        and "keyRefRE.MatchString(record.KeyRef)" in secrets,
        "SECRETS_REJECTS_INLINE_CREDENTIALS",
    )
    check(
        "digest != art.Digest || size != art.SizeBytes" in secrets,
        "SECRETS_VERIFY_RECOMPUTES_DIGEST",
    )
    # Rebinding the manifest to another secret must fail via the backup-id
    # prefix binding, so digests alone cannot carry a swapped secret.
    check(
        '"secrets-"+record.Secret+"-"' in secrets
        and "record.CipherDigest != art.Digest" in secrets,
        "SECRETS_VERIFY_CROSSCHECKS_BINDING",
    )
    check(
        "if !req.Isolated" in secrets and "sameDir(e.cfg.ScratchDir, e.cfg.SourceDir)" in secrets,
        "SECRETS_RESTORE_REQUIRES_ISOLATION",
    )
    # Semantic checks (tenant/secrets/audit/RPO) belong to 3.8 and are reported
    # failed, so verdict can never pass early.
    check(
        all(
            re.search(
                r"backup\.Check" + key + r",\s*\n\s*Outcome:\s*backup\.OutcomeFailed",
                secrets,
            )
            is not None
            for key in ("TenantIdentity", "Secrets", "AuditContinuity", "RPO")
        )
        and "backup.EvaluateRestore(checks, e.cfg.Budget)" in secrets,
        "SECRETS_SEMANTIC_CHECKS_FAIL_CLOSED",
    )
    check(
        "os.Rename(cipherPath, e.archivePath(backupID))" in secrets
        and "os.Remove(e.manifestPath(backupID))" in secrets,
        "SECRETS_FAILED_BACKUP_LEAVES_NOTHING",
    )
    secrets_imports = GO_IMPORT_RE.findall(secrets)
    secrets_outside = [
        path
        for path in secrets_imports
        if "." in path.split("/")[0] and not path.startswith("github.com/F31/hnb/pkg/core/backup")
    ]
    check(not secrets_outside, "SECRETS_EXECUTOR_STDLIB_ONLY")
    secrets_negative_tests = [
        "TestBackupRejectsEmptyScopeAndUnsafeName",
        "TestBackupRejectsInlineCredentialAndEmptySource",
        "TestFailedEncryptionLeavesNoArtifact",
        "TestVerifyRecomputesDigestAndDetectsTamper",
        "TestVerifyDetectsSecretNameMismatch",
        "TestVerifyRejectsManifestWithInlineSecret",
        "TestRestoreRequiresIsolationAndDistinctTarget",
        "TestRestoreSemanticChecksFailClosed",
        "TestNewRejectsPlaintextKeyRef",
    ]
    check(all(name in secrets_test for name in secrets_negative_tests), "SECRETS_NEGATIVE_TESTS")
    check(
        secrets_drill.startswith("//go:build secretsdrill")
        and "HNB_SECRETS_DRILL_RECIPIENT" in secrets_drill
        and "t.Skip(" in secrets_drill,
        "SECRETS_DRILL_TAGGED_AND_SKIPPABLE",
    )

    # ---- 5h. restore verification + retention behavior (3.8/3.9) -------
    # The check framework and evaluation functions are the deliverable of 3.8
    # and 3.9. The real observations (tenant identity, secrets resolvability,
    # audit continuity, RPO) depend on the clean-target drill (3.10), so until
    # it lands every executor MUST report those checks as failed rather than
    # optimistically passing them. This gate locks the fail-closed grading and
    # the wiring, so "the checks exist" can never become false certification.
    verification = contract["verification.go"]
    retention = contract["retention.go"]
    try:
        verification_test_text = read(root, VERIFICATION_TEST)
        retention_test_text = read(root, RETENTION_TEST)
    except FileNotFoundError:
        verification_test_text, retention_test_text = "", ""
    check(
        "func EvaluateRestore(" in verification
        and 'VerdictBudgetUndeclared' in verification
        and "budget.RTOSeconds <= 0 || budget.RPOSeconds <= 0" in verification,
        "VERIFY_RESTORE_REQUIRES_DECLARED_BUDGET",
    )
    check(
        all(
            code in verification
            for code in (
                "VerdictIncomplete",
                "VerdictCheckFailed",
                "VerdictUnknownCheck",
                "VerdictDuplicateCheck",
                "VerdictUnknownOutcome",
                "VerdictBudgetExceeded",
            )
        ),
        "VERIFY_RESTORE_FAIL_CLOSED_REASONS",
    )
    check(
        "RequiredChecks = []CheckKey{" in verification
        and "BudgetChecks = []CheckKey{CheckRTO, CheckRPO}" in verification,
        "VERIFY_REQUIRED_VS_BUDGET_SPLIT",
    )
    # No "skipped" outcome: an unrun check is a failed restore, not a pass.
    check(
        "OutcomePassed Outcome = \"passed\"" in verification
        and "OutcomeFailed Outcome = \"failed\"" in verification
        and "no \"skipped\"" in verification,
        "VERIFY_NO_SKIPPED_OUTCOME",
    )
    # Every executor grades its restore through the shared evaluator; no
    # executor may hand-write Verdict.Passed = true.
    graded = 0
    for path in ALL_EXECUTOR_GO:
        try:
            go = read(root, path)
        except FileNotFoundError:
            go = ""
        if "backup.EvaluateRestore(checks, e.cfg.Budget)" in go:
            graded += 1
        if "Verdict.Passed = true" in go or "Verdict{Passed: true" in go:
            failures.append(f"VERIFY_EXECUTOR_HANDWRITES_PASS:{path}")
            checks += 1
    check(graded == len(ALL_EXECUTOR_GO), "VERIFY_ALL_EXECUTORS_GRADED")
    # Semantic checks stay failed across every executor until the real drill.
    semantic_failed = 0
    for path in ALL_EXECUTOR_GO:
        try:
            go = read(root, path)
        except FileNotFoundError:
            go = ""
        if re.search(r"CheckTenantIdentity,[\s\S]{0,120}?Outcome:\s*backup\.OutcomeFailed", go) and re.search(
            r"CheckAuditContinuity,[\s\S]{0,120}?Outcome:\s*backup\.OutcomeFailed", go
        ):
            semantic_failed += 1
    check(semantic_failed == len(ALL_EXECUTOR_GO), "VERIFY_SEMANTIC_CHECKS_STAY_FAILED")
    check(
        "func TestEvaluateRestoreFailsClosed(" in verification_test_text
        and "rto exceeded" in verification_test_text
        and "duplicate check key" in verification_test_text,
        "VERIFY_NEGATIVE_TESTS",
    )

    # 3.9 retention: report-only decisions, last-restore-point protection.
    check(
        "func EvaluateRetention(" in retention
        and "ErrRetainUntilUnknown" in retention
        and "point.RetainUntil.IsZero()" in retention,
        "RETENTION_REJECTS_UNGOVERNED",
    )
    check(
        "RetentionProtectedLastRestore" in retention
        and "point.LastRestorePoint && !policy.AllowDeleteLastRestorePoint" in retention,
        "RETENTION_PROTECTS_LAST_RESTORE_POINT",
    )
    check(
        "AllowDeleteLastRestorePoint" in retention
        and "Default false" in retention,
        "RETENTION_LAST_RESTORE_OPT_IN",
    )
    check(
        "Candidate bool" in retention
        and "never a deletion" in retention,
        "RETENTION_IS_REPORT_NOT_DELETE",
    )
    check(
        "func ReportRetention(" in retention
        and "preserving input order" in retention,
        "RETENTION_REPORT_PRESERVES_ORDER",
    )
    check(
        "func TestEvaluateRetention(" in retention_test_text
        and "func TestEvaluateRetentionRefusesUngovernedBackup(" in retention_test_text
        and "func TestReportRetentionPreservesOrderAndFailsClosed(" in retention_test_text,
        "RETENTION_NEGATIVE_TESTS",
    )

    # ---- 6. rehearsal wiring -------------------------------------------
    missing_controls = [needle for needle in SQL_NEGATIVE_CONTROLS if needle not in sql_test]
    check(not missing_controls, "SQL_NEGATIVE_CONTROLS")
    check(
        re.search(r"DO\s+\$\w*\$", sql_test) is not None and "RAISE EXCEPTION" in sql_test,
        "SQL_FAIL_CLOSED",
    )

    try:
        rehearsal = read(root, REHEARSAL)
    except FileNotFoundError:
        rehearsal = ""
    check(
        f'[[ -f "$script_dir/backup_execution_schema_rollback_test.sql" ]]' in rehearsal
        and '--file "$script_dir/backup_execution_schema_rollback_test.sql"' in rehearsal
        and "120_backup_execution_schema.rollback.sql" in rehearsal,
        "REHEARSAL_WIRED",
    )
    # The 120 pair is rehearsed on its own (121 builds on its columns), and the
    # 121 pair after it. Post-rollback the physical engine must be rejected again.
    check(
        f'[[ -f "$script_dir/physical_pitr_schema_rollback_test.sql" ]]' in rehearsal
        and '--file "$script_dir/physical_pitr_schema_rollback_test.sql"' in rehearsal
        and "121_physical_pitr_backup.rollback.sql" in rehearsal
        and "'postgres-physical'" in rehearsal
        and 'run_forward hnb_backup_exec 001 119' in rehearsal,
        "PHYSICAL_REHEARSAL_WIRED",
    )

    try:
        migration_gate = read(root, MIGRATION_GATE)
    except FileNotFoundError:
        migration_gate = ""
    check(
        '"120_backup_execution_schema": "backup_execution_schema_rollback_test.sql"' in migration_gate,
        "MIGRATION_GATE_REGISTERED",
    )
    check(
        '"121_physical_pitr_backup": "physical_pitr_schema_rollback_test.sql"' in migration_gate,
        "PHYSICAL_MIGRATION_GATE_REGISTERED",
    )

    # ---- 6. clean-target restore drill evidence (3.10) ---------------------
    # The harness must stay build-tagged (a plain `go test` must never claim a
    # drill ran), must refuse to run without a DSN, must use a distinct clean
    # target database, and must keep the verdict fail-closed. Most importantly
    # the emitted bundle is re-graded here from its own recorded checks: a
    # hand-written "passed" verdict or a fabricated observation cannot satisfy
    # the gate, because the same closed-set rules as EvaluateRestore are
    # re-applied to the payload.
    try:
        harness = read(root, RESTORE_DRILL_HARNESS)
        evidence = read(root, RESTORE_DRILL_EVIDENCE)
    except FileNotFoundError:
        harness, evidence = "", ""

    check(harness.startswith("//go:build restoredrill"), "RESTORE_DRILL_HARNESS_TAGGED")
    check(
        has_all(harness, (
            "HNB_PG_DRILL_DSN",
            "HNB_DRILL_EVIDENCE_OUT",
            "t.Skip(",
            "result.Verdict.Passed",
        )),
        "RESTORE_DRILL_HARNESS_GUARDED",
    )
    check(
        has_all(harness, ("_scratch", "DistinctDatabase", "TargetTableBeforeRestore", "TamperRejected")),
        "RESTORE_DRILL_HARNESS_ISOLATION_AND_TAMPER",
    )

    bundle = None
    if evidence:
        try:
            bundle = json.loads(evidence)
        except json.JSONDecodeError:
            bundle = None
    check(isinstance(bundle, dict), "RESTORE_DRILL_EVIDENCE_VALID_JSON")

    required_check_keys = [
        "data_integrity", "tenant_identity", "secrets",
        "audit_continuity", "rto", "rpo",
    ]
    semantic_keys = {"tenant_identity", "secrets", "audit_continuity", "rpo"}
    valid_outcomes = {"passed", "failed"}

    def regrade(checks: list, budget: dict) -> tuple[bool, str]:
        """Mirror backup.EvaluateRestore: fail closed on any drift."""
        if not isinstance(budget, dict) or budget.get("rtoSeconds", 0) <= 0 or budget.get("rpoSeconds", 0) <= 0:
            return False, "budget_undeclared"
        seen: dict[str, dict] = {}
        for c in checks:
            if not isinstance(c, dict):
                return False, "unknown_check"
            key, outcome = c.get("key"), c.get("outcome")
            if key not in required_check_keys:
                return False, "unknown_check"
            if key in seen:
                return False, "duplicate_check"
            if outcome not in valid_outcomes:
                return False, "unknown_outcome"
            seen[key] = c
        if any(k not in seen for k in required_check_keys):
            return False, "incomplete_verification"
        failed = [k for k, c in seen.items() if c["outcome"] != "passed"]
        if failed:
            return False, "check_failed"
        if seen["rto"].get("observedSeconds", 0) > budget["rtoSeconds"]:
            return False, "budget_exceeded"
        if seen["rpo"].get("observedSeconds", 0) > budget["rpoSeconds"]:
            return False, "budget_exceeded"
        return True, "all_checks_passed"

    if isinstance(bundle, dict):
        env = bundle.get("environment", {})
        iso = bundle.get("isolation", {})
        overall = bundle.get("overall", {})
        planes = bundle.get("planes", [])
        budget = env.get("budget", {}) if isinstance(env, dict) else {}

        check(bundle.get("schemaVersion") == "hnb.restore-drill-evidence/v1", "RESTORE_DRILL_EVIDENCE_SCHEMA")
        check(bundle.get("status") == "executed", "RESTORE_DRILL_EVIDENCE_EXECUTED")
        check(
            isinstance(env, dict)
            and env.get("level") == "functional"
            and env.get("productionAuthorized") is False
            and env.get("engine") == "postgres",
            "RESTORE_DRILL_ENV_NOT_PRODUCTION",
        )
        check(
            isinstance(iso, dict)
            and iso.get("mode") == "distinct-database"
            and iso.get("distinctDatabase") is True
            and iso.get("targetTableBeforeRestore") == 0
            and iso.get("sourceDatabase") != iso.get("cleanTargetDatabase"),
            "RESTORE_DRILL_EVIDENCE_ISOLATED",
        )
        check(isinstance(planes, list) and len(planes) == 3, "RESTORE_DRILL_EVIDENCE_ALL_PLANES")
        check(
            {p.get("plane") for p in planes if isinstance(p, dict)} == {"platform", "market", "artifact"},
            "RESTORE_DRILL_EVIDENCE_PLANE_SET",
        )

        every_plane_ok = bool(planes)
        every_verdict_fail_closed = bool(planes)
        for p in planes:
            if not isinstance(p, dict):
                every_plane_ok = every_verdict_fail_closed = False
                continue
            restore = p.get("restore", {})
            observed_checks = restore.get("checks", []) if isinstance(restore, dict) else []
            verdict = restore.get("verdict", {}) if isinstance(restore, dict) else {}
            # Data really came back into the clean target; tamper was rejected.
            if not (restore.get("rowsExpected") == 250 and restore.get("rowsObserved") == 250):
                every_plane_ok = False
            if p.get("tamperRejected") is not True:
                every_plane_ok = False
            # Re-derive the verdict from the recorded checks and require it to
            # match the recorded verdict exactly -- no hand-written green.
            passed, reason = regrade(observed_checks, budget)
            if passed is not verdict.get("passed") or reason != verdict.get("reason"):
                every_verdict_fail_closed = False
            if verdict.get("passed") is not False or verdict.get("reason") != "check_failed":
                every_verdict_fail_closed = False
            observed_keys = {c.get("key") for c in observed_checks if isinstance(c, dict)}
            if not semantic_keys.issubset(observed_keys):
                every_verdict_fail_closed = False
        check(every_plane_ok, "RESTORE_DRILL_EVIDENCE_DATA_RECOVERED")
        check(every_verdict_fail_closed, "RESTORE_DRILL_EVIDENCE_VERDICT_REGRADED_FAIL_CLOSED")
        check(
            isinstance(overall, dict)
            and overall.get("planesRecovered") == 3
            and overall.get("planesExpected") == 3
            and overall.get("tamperRejected") is True
            and overall.get("verdictsFailClosed") is True
            and overall.get("drillAssertionsPassed") is True,
            "RESTORE_DRILL_EVIDENCE_OVERALL_ASSERTIONS",
        )
    else:
        for code in (
            "RESTORE_DRILL_EVIDENCE_SCHEMA", "RESTORE_DRILL_EVIDENCE_EXECUTED",
            "RESTORE_DRILL_ENV_NOT_PRODUCTION", "RESTORE_DRILL_EVIDENCE_ISOLATED",
            "RESTORE_DRILL_EVIDENCE_ALL_PLANES", "RESTORE_DRILL_EVIDENCE_PLANE_SET",
            "RESTORE_DRILL_EVIDENCE_DATA_RECOVERED",
            "RESTORE_DRILL_EVIDENCE_VERDICT_REGRADED_FAIL_CLOSED",
            "RESTORE_DRILL_EVIDENCE_OVERALL_ASSERTIONS",
        ):
            check(False, code)

    return {"coherent": not failures, "failures": failures, "checkCount": checks}


def main() -> int:
    result = evaluate(REPO_ROOT)
    if not result["coherent"]:
        for code in result["failures"]:
            print(f"FAIL {code}")
        print(f"\n{len(result['failures'])} failure(s); HARD-003 backup execution contract is not coherent")
        return 1
    print(f"OK   HARD-003 backup execution contract coherent ({result['checkCount']} checks)")
    return 0


if __name__ == "__main__":
    sys.exit(main())
