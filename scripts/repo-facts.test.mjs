import assert from "node:assert/strict";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import test from "node:test";

import { collectFacts, refreshMarkers, renderMarkdown } from "./repo-facts.mjs";

async function write(root, rel, content = "") {
  const absolute = path.join(root, rel);
  await mkdir(path.dirname(absolute), { recursive: true });
  await writeFile(absolute, content);
}

export async function fixture(t) {
  const root = await mkdtemp(path.join(tmpdir(), "hnb-facts-"));
  t.after(() => rm(root, { recursive: true, force: true }));

  for (const module of ["alpha", "beta"]) {
    await write(root, `cmd/${module}/go.mod`, "module example\n\ngo 1.24.0\n");
  }
  await write(root, "cmd/alpha/Dockerfile", "FROM scratch\n");
  await write(root, "pkg/shared/go.mod", "module example\n\ngo 1.24.0\n");
  await write(root, "staging/api/go.mod", "module example\n\ngo 1.26.0\n");
  await write(root, "go.work", "go 1.26.0\n\nuse (\n\tcmd/alpha\n)\n");

  // Two forward migrations (1 and 3), one rollback, one gap at 2.
  await write(root, "database/postgresql/migrations/001_init.sql");
  await write(root, "database/postgresql/migrations/001_init.rollback.sql");
  await write(root, "database/postgresql/migrations/003_next.sql");

  await write(root, "deploy/charts/umbrella/Chart.yaml", "name: umbrella\n");
  await write(root, "deploy/charts/umbrella/charts/sub-a/Chart.yaml", "name: sub-a\n");
  await write(root, "deploy/charts/umbrella/charts/not-a-chart/README.md", "no chart here\n");

  await write(root, "openspec/specs/alpha/spec.md");
  await write(root, "openspec/changes/now/tasks.md");
  await write(root, "openspec/changes/archive/old/tasks.md");

  return root;
}

test("collectFacts reads counts from the tree, not from a list", async (t) => {
  const root = await fixture(t);
  const facts = collectFacts(root);

  assert.equal(facts.counts.cmdModules, 2);
  assert.equal(facts.counts.pkgModules, 1);
  assert.equal(facts.counts.stagingModules, 1);
  assert.equal(facts.counts.workspaceModules, 4);
  assert.equal(facts.counts.forwardMigrations, 2);
  assert.equal(facts.counts.rollbackMigrations, 1);
  assert.equal(facts.counts.migrationMaxSequence, 3);
  assert.deepEqual(facts.counts.migrationGaps, [2]);
  assert.equal(facts.counts.umbrellaCharts, 1);
  assert.equal(facts.counts.helmSubcharts, 1);
  assert.deepEqual(facts.names.helmSubcharts, ["sub-a"]);
  assert.equal(facts.counts.openspecSpecs, 1);
  assert.equal(facts.counts.activeChanges, 1);
  assert.equal(facts.counts.archivedChanges, 1);
  assert.equal(facts.counts.dockerfiles, 1);
  assert.deepEqual(facts.names.missingDockerfiles, ["beta"]);
  assert.equal(facts.goDirective.workspace, "1.26.0");
  assert.deepEqual(facts.goDirective.modules, ["1.24.0", "1.26.0"]);
});

test("a rollback file is not counted as a migration", async (t) => {
  const root = await fixture(t);
  await write(root, "database/postgresql/migrations/002_mid.rollback.sql");
  const facts = collectFacts(root);
  assert.equal(facts.counts.rollbackMigrations, 2);
  assert.equal(facts.counts.forwardMigrations, 2);
  assert.deepEqual(facts.counts.migrationGaps, [2], "a rollback must not fill a forward gap");
});

test("missing directories degrade to zero instead of throwing", async (t) => {
  const root = await mkdtemp(path.join(tmpdir(), "hnb-facts-empty-"));
  t.after(() => rm(root, { recursive: true, force: true }));
  const facts = collectFacts(root);
  assert.equal(facts.counts.cmdModules, 0);
  assert.equal(facts.counts.forwardMigrations, 0);
  assert.equal(facts.counts.migrationMaxSequence, 0);
  assert.equal(facts.goDirective.workspace, null);
});

test("refreshMarkers rewrites known keys and leaves unknown ones alone", async (t) => {
  const root = await fixture(t);
  const facts = collectFacts(root);
  const before = [
    "modules: <!-- repo-facts:cmd_modules -->99<!-- /repo-facts:cmd_modules -->",
    "mystery: <!-- repo-facts:not_a_key -->keep<!-- /repo-facts:not_a_key -->",
  ].join("\n");

  const { text, keys } = refreshMarkers(before, facts);

  assert.deepEqual(keys, ["cmd_modules", "not_a_key"]);
  assert.match(text, /modules: <!-- repo-facts:cmd_modules -->2<!-- \/repo-facts:cmd_modules -->/);
  assert.match(text, /mystery: <!-- repo-facts:not_a_key -->keep<!-- \/repo-facts:not_a_key -->/);
});

test("renderMarkdown reports array facts without collapsing them", async (t) => {
  const root = await fixture(t);
  const markdown = renderMarkdown(collectFacts(root));
  assert.match(markdown, /\| `migrationGaps` \| 2 \|/);
  assert.match(markdown, /\| `cmdModules` \| 2 \|/);
});
