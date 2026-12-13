#!/usr/bin/env node
// Repository facts used by documentation. Every number here is read from the
// tree, never typed by hand: the README drifted for months because module,
// migration and chart counts were copied from an early skeleton.
//
// `--write` refreshes the `<!-- repo-facts:<key> -->…<!-- /repo-facts:<key> -->`
// markers in the documents listed in DOCUMENTS and rewrites the JSON snapshot.
// `validate-docs-facts.mjs` re-derives the same facts and fails on any mismatch,
// including bare numbers that bypass the markers.

import { readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const SNAPSHOT = "docs/repository-facts.json";
export const DOCUMENTS = Object.freeze(["README.md"]);

// Marker key -> value derived from facts. Keep this list small and factual;
// anything that needs judgement belongs in prose, not in a generated number.
export const MARKERS = Object.freeze({
  cmd_modules: (facts) => String(facts.counts.cmdModules),
  workspace_modules: (facts) => String(facts.counts.workspaceModules),
  pkg_modules: (facts) => String(facts.counts.pkgModules),
  staging_modules: (facts) => String(facts.counts.stagingModules),
  forward_migrations: (facts) => String(facts.counts.forwardMigrations),
  rollback_migrations: (facts) => String(facts.counts.rollbackMigrations),
  migration_max_sequence: (facts) => String(facts.counts.migrationMaxSequence),
  helm_subcharts: (facts) => String(facts.counts.helmSubcharts),
  openspec_specs: (facts) => String(facts.counts.openspecSpecs),
  active_changes: (facts) => String(facts.counts.activeChanges),
  archived_changes: (facts) => String(facts.counts.archivedChanges),
  go_version: (facts) => facts.goDirective.workspace,
});

// README must keep answering these questions with a generated number. Removing
// a marker to dodge the gate is itself a failure.
export const REQUIRED_MARKERS = Object.freeze([
  "cmd_modules",
  "workspace_modules",
  "forward_migrations",
  "helm_subcharts",
  "openspec_specs",
  "active_changes",
  "archived_changes",
  "go_version",
]);

const MARKER_RE = /<!--\s*repo-facts:([a-z0-9_]+)\s*-->([\s\S]*?)<!--\s*\/repo-facts:\1\s*-->/g;

function listDirs(root, rel) {
  try {
    return readdirSync(path.join(root, rel), { withFileTypes: true })
      .filter((entry) => entry.isDirectory())
      .map((entry) => entry.name)
      .sort();
  } catch {
    return [];
  }
}

function listFiles(root, rel) {
  try {
    return readdirSync(path.join(root, rel), { withFileTypes: true })
      .filter((entry) => entry.isFile())
      .map((entry) => entry.name)
      .sort();
  } catch {
    return [];
  }
}

function exists(root, rel) {
  try {
    statSync(path.join(root, rel));
    return true;
  } catch {
    return false;
  }
}

function readGoDirective(root, rel) {
  try {
    const match = /^go\s+(\S+)/m.exec(readFileSync(path.join(root, rel), "utf8"));
    return match ? match[1].trim() : null;
  } catch {
    return null;
  }
}

export function collectFacts(root = REPO_ROOT) {
  const cmdModules = listDirs(root, "cmd");
  const pkgModules = listDirs(root, "pkg");
  const stagingModules = listDirs(root, "staging");

  // Migrations: forward files only. A `.rollback.sql` is not a migration, and
  // sequence numbers are not contiguous (97 is deliberately unused), so "highest
  // sequence" and "file count" are different numbers and both are reported.
  const migrationFiles = listFiles(root, "database/postgresql/migrations");
  const forward = [];
  const rollback = [];
  for (const name of migrationFiles) {
    const match = /^(\d+)_(.+)\.sql$/.exec(name);
    if (!match) continue;
    if (name.endsWith(".rollback.sql")) rollback.push(Number(match[1]));
    else forward.push(Number(match[1]));
  }
  const forwardSequences = [...new Set(forward)].sort((a, b) => a - b);
  const maxSequence = forwardSequences.length ? forwardSequences.at(-1) : 0;
  const gaps = [];
  for (let n = 1; n <= maxSequence; n += 1) {
    if (!forwardSequences.includes(n)) gaps.push(n);
  }

  // Charts: an umbrella chart is any `deploy/charts/*` directory holding a
  // Chart.yaml; subcharts are the same check one level down.
  const umbrellaCharts = listDirs(root, "deploy/charts").filter((name) =>
    exists(root, path.join("deploy/charts", name, "Chart.yaml")),
  );
  const subcharts = [];
  for (const umbrella of umbrellaCharts) {
    for (const name of listDirs(root, path.join("deploy/charts", umbrella, "charts"))) {
      if (exists(root, path.join("deploy/charts", umbrella, "charts", name, "Chart.yaml"))) {
        subcharts.push(name);
      }
    }
  }

  const activeChanges = listDirs(root, "openspec/changes").filter((name) => name !== "archive");
  const moduleGoDirectives = [...new Set(
    [
      ...cmdModules.map((name) => `cmd/${name}/go.mod`),
      ...pkgModules.map((name) => `pkg/${name}/go.mod`),
      ...stagingModules.map((name) => `staging/${name}/go.mod`),
    ]
      .map((rel) => readGoDirective(root, rel))
      .filter(Boolean),
  )].sort();

  const missingDockerfiles = cmdModules.filter(
    (name) => !exists(root, path.join("cmd", name, "Dockerfile")),
  );

  return {
    schemaVersion: "hnb.repo-facts/v1",
    source: "repository tree (no timestamps: the snapshot must be reproducible)",
    counts: {
      cmdModules: cmdModules.length,
      pkgModules: pkgModules.length,
      stagingModules: stagingModules.length,
      workspaceModules: cmdModules.length + pkgModules.length + stagingModules.length,
      forwardMigrations: forward.length,
      rollbackMigrations: rollback.length,
      migrationMaxSequence: maxSequence,
      migrationGaps: gaps,
      umbrellaCharts: umbrellaCharts.length,
      helmSubcharts: subcharts.length,
      openspecSpecs: listDirs(root, "openspec/specs").length,
      activeChanges: activeChanges.length,
      archivedChanges: listDirs(root, "openspec/changes/archive").length,
      dockerfiles: cmdModules.length - missingDockerfiles.length,
    },
    goDirective: {
      workspace: readGoDirective(root, "go.work"),
      modules: moduleGoDirectives,
    },
    names: {
      cmdModules,
      pkgModules,
      stagingModules,
      umbrellaCharts,
      helmSubcharts: subcharts.sort(),
      activeChanges,
      missingDockerfiles,
    },
  };
}

export function renderMarkdown(facts) {
  const rows = Object.entries(facts.counts).map(([key, value]) => {
    const rendered = Array.isArray(value) ? value.join(", ") || "—" : String(value);
    return `| \`${key}\` | ${rendered} |`;
  });
  return [
    "# Repository facts",
    "",
    `Source: ${facts.source}. Generated by \`node scripts/repo-facts.mjs\`.`,
    "",
    "| Fact | Value |",
    "| --- | --- |",
    ...rows,
    `| \`goDirective.workspace\` | ${facts.goDirective.workspace ?? "unknown"} |`,
    `| \`goDirective.modules\` | ${facts.goDirective.modules.join(", ") || "—"} |`,
    "",
  ].join("\n");
}

export function refreshMarkers(text, facts) {
  const keys = [];
  const updated = text.replace(MARKER_RE, (whole, key) => {
    keys.push(key);
    const derive = MARKERS[key];
    if (!derive) return whole;
    return `<!-- repo-facts:${key} -->${derive(facts)}<!-- /repo-facts:${key} -->`;
  });
  return { text: updated, keys };
}

function main(argv) {
  const facts = collectFacts(REPO_ROOT);
  const flags = new Set(argv);
  if (flags.has("--json")) {
    process.stdout.write(`${JSON.stringify(facts, null, 2)}\n`);
    return 0;
  }
  if (flags.has("--markdown")) {
    process.stdout.write(renderMarkdown(facts));
    return 0;
  }
  if (flags.has("--write")) {
    writeFileSync(path.join(REPO_ROOT, SNAPSHOT), `${JSON.stringify(facts, null, 2)}\n`);
    for (const rel of DOCUMENTS) {
      const absolute = path.join(REPO_ROOT, rel);
      const before = readFileSync(absolute, "utf8");
      const { text, keys } = refreshMarkers(before, facts);
      if (text !== before) writeFileSync(absolute, text);
      process.stdout.write(`${rel}: refreshed ${keys.length} markers\n`);
    }
    process.stdout.write(`${SNAPSHOT}: written\n`);
    return 0;
  }
  process.stdout.write(renderMarkdown(facts));
  return 0;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  process.exitCode = main(process.argv.slice(2));
}
