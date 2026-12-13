import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";

import { REQUIRED_MARKERS, collectFacts, refreshMarkers } from "./repo-facts.mjs";
import {
  MATRIX,
  SNAPSHOT,
  validateDocsFacts,
} from "./validate-docs-facts.mjs";

// Evidence lives under cmd/alpha so the fixture cannot create a fake cmd/hnbctl
// directory and inflate the module count it is supposed to check.
const EVIDENCE_PATH = "cmd/alpha/evidence.go";

const EVIDENCE = `package toolkit

var CurrentEvidence = &EvidenceMatrix{
\tVersion:       "2026-11-13",
\tCertifiedOS:   []string{"ubuntu-24.04"},
\tKubernetes: []EvidenceVersion{
\t\t{Version: "1.36.5", Status: "certified", Report: "r"},
\t\t{Version: "1.36.6", Status: "certified", Report: "r"},
\t},
\tProfiles: []EvidenceProfile{
\t\t{Name: "Minimal", Status: "certified", Backings: []string{"bundled"}, Reasons: []string{"x"}},
\t\t{Name: "LiteHA", Status: "certified", Backings: []string{"in-cluster-ha"}, Reasons: []string{"x"}},
\t},
}
`;

const MATRIX_BODY = `# Supported capability matrix

本矩阵与 \`${EVIDENCE_PATH}\`（\`CurrentEvidence\`，版本 2026-11-13）一致。

| 档位 | 数据面 | 状态 | 说明 |
|---|---|---|---|
| Minimal | bundled | **certified** | x |
| LiteHA | in-cluster-ha | **certified** | x |

| OS | 架构 | 内核 | 路线 | 发行 | 状态 | 证据 |
|---|---|---|---|---|---|---|
| ubuntu-24.04 | amd64 | 6.8 | bootstrap | kubeadm | certified | r.md |

| 组件 | 版本 | 状态 | 证据 |
|---|---|---|---|
| Kubernetes | 1.36.5 | certified | r.md |
| Kubernetes | 1.36.6 | certified | r.md |
`;

async function write(root, rel, content = "") {
  const absolute = path.join(root, rel);
  await mkdir(path.dirname(absolute), { recursive: true });
  await writeFile(absolute, content);
}

export async function fixture(t) {
  const root = await mkdtemp(path.join(tmpdir(), "hnb-docs-"));
  t.after(() => rm(root, { recursive: true, force: true }));

  for (const module of ["alpha", "beta"]) {
    await write(root, `cmd/${module}/go.mod`, "module example\n\ngo 1.24.0\n");
  }
  await write(root, "cmd/alpha/Dockerfile", "FROM scratch\n");
  await write(root, "pkg/shared/go.mod", "module example\n\ngo 1.24.0\n");
  await write(root, "staging/api/go.mod", "module example\n\ngo 1.26.0\n");
  await write(root, "go.work", "go 1.26.0\n\nuse (\n\tcmd/alpha\n)\n");
  await write(root, "database/postgresql/migrations/001_init.sql");
  await write(root, "deploy/charts/umbrella/Chart.yaml", "name: umbrella\n");
  await write(root, "deploy/charts/umbrella/charts/sub-a/Chart.yaml", "name: sub-a\n");
  await write(root, "openspec/specs/alpha/spec.md");
  await write(root, "openspec/changes/now/tasks.md");
  await write(root, "openspec/changes/archive/old/tasks.md");
  await write(root, EVIDENCE_PATH, EVIDENCE);
  await write(root, MATRIX, MATRIX_BODY);

  const facts = collectFacts(root);
  const placeholders = REQUIRED_MARKERS.map(
    (key) => `<!-- repo-facts:${key} -->0<!-- /repo-facts:${key} -->`,
  ).join("\n");
  const readme = `# Fixture

${placeholders}

\`\`\`
hnb/
├── cmd/
│   ├── alpha/
│   └── beta/
├── go.work
└── Makefile
\`\`\`
`;
  const { text } = refreshMarkers(readme, facts);
  await write(root, "README.md", text);
  await write(root, "Makefile");
  await write(root, SNAPSHOT, `${JSON.stringify(facts, null, 2)}\n`);
  return root;
}

const codes = (errors) => errors.join("\n");

test("a consistent repository passes every check", async (t) => {
  const root = await fixture(t);
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.deepEqual(errors, []);
});

test("a stale marker is caught with both values", async (t) => {
  const root = await fixture(t);
  await write(root, "README.md", [
    "<!-- repo-facts:cmd_modules -->7<!-- /repo-facts:cmd_modules -->",
    ...REQUIRED_MARKERS.filter((key) => key !== "cmd_modules").map(
      (key) => `<!-- repo-facts:${key} -->${
        key === "go_version" ? "1.26.0" : "1"
      }<!-- /repo-facts:${key} -->`,
    ),
  ].join("\n"));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /marker "cmd_modules" says 7, repository says 2/);
});

test("deleting a marker does not hide the drift", async (t) => {
  const root = await fixture(t);
  const text = (await import("node:fs")).readFileSync(path.join(root, "README.md"), "utf8");
  await write(root, "README.md", text.replace(/\n*<!-- repo-facts:cmd_modules -->.*?<!-- \/repo-facts:cmd_modules -->/, ""));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /required marker "cmd_modules" is absent/);
});

test("a hand-typed number is caught even without markers", async (t) => {
  const root = await fixture(t);
  const fs = await import("node:fs");
  const text = fs.readFileSync(path.join(root, "README.md"), "utf8");
  await write(root, "README.md", `${text}\n\nBuild all 7 services with make.\n`);
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /"all 7 services" claims 7, repository says 2/);
});

test("a missing snapshot is an error, not a silent pass", async (t) => {
  const root = await fixture(t);
  await rm(path.join(root, SNAPSHOT));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /snapshot is missing/);
});

test("a stale snapshot is an error", async (t) => {
  const root = await fixture(t);
  await write(root, SNAPSHOT, "{}\n");
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /snapshot is stale/);
});

test("a project-tree entry that does not exist is caught", async (t) => {
  const root = await fixture(t);
  const fs = await import("node:fs");
  const text = fs.readFileSync(path.join(root, "README.md"), "utf8");
  await write(root, "README.md", text.replace("├── go.work", "├── deploy/\n│   └── helm/\n├── go.work"));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /tree lists "deploy\/helm" but it does not exist/);
});

test("a matrix mirroring an older CurrentEvidence version is caught", async (t) => {
  const root = await fixture(t);
  await write(root, MATRIX, MATRIX_BODY.replace("版本 2026-11-13", "版本 2026-11-08"));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /mirrors CurrentEvidence 2026-11-08, evidence.go says 2026-11-13/);
});

test("a profile whose status drifted from hnbctl is caught", async (t) => {
  const root = await fixture(t);
  await write(
    root,
    MATRIX,
    MATRIX_BODY.replace("| LiteHA | in-cluster-ha | **certified** | x |", "| LiteHA | in-cluster-ha | blocked | x |"),
  );
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /profile "LiteHA" says blocked, evidence.go says certified/);
});

test("a matrix advertising a backing hnbctl does not certify is caught", async (t) => {
  const root = await fixture(t);
  await write(
    root,
    MATRIX,
    MATRIX_BODY.replace("| LiteHA | in-cluster-ha |", "| LiteHA | in-cluster-ha / external |"),
  );
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /profile "LiteHA" claims backing external, evidence\.go certifies only \[in-cluster-ha\]/);
});

test("a matrix dropping a certified backing is caught", async (t) => {
  const root = await fixture(t);
  await write(root, MATRIX, MATRIX_BODY.replace("| LiteHA | in-cluster-ha |", "| LiteHA | |"));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /profile "LiteHA" certifies backing in-cluster-ha, but its 数据面 cell does not list it/);
});

test("a certified Kubernetes version missing from the matrix is caught", async (t) => {  const root = await fixture(t);
  await write(root, MATRIX, MATRIX_BODY.replace("| Kubernetes | 1.36.6 | certified | r.md |\n", ""));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /certified Kubernetes 1\.36\.6 is missing/);
});

test("a certified OS missing from the matrix is caught", async (t) => {
  const root = await fixture(t);
  await write(root, MATRIX, MATRIX_BODY.replace(/\| ubuntu-24\.04 \|.*\n/, ""));
  const { errors } = validateDocsFacts(root, { evidence: EVIDENCE_PATH });
  assert.match(codes(errors), /certified OS "ubuntu-24\.04" is missing/);
});

test("the committed repository is currently consistent", async () => {
  const result = validateDocsFacts();
  assert.deepEqual(result.errors, []);
  assert.ok(result.facts.counts.cmdModules > 0);
});
