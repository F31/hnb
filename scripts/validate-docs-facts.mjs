#!/usr/bin/env node
// Documentation drift gate. Four independent checks, because README drift had
// four independent causes: copied counts, hand-typed prose numbers, a project
// tree that listed directories which do not exist, and a supported-capability
// matrix that stopped tracking hnbctl's CurrentEvidence.
//
// Run: node scripts/validate-docs-facts.mjs
// Fix: node scripts/repo-facts.mjs --write   (then repair prose by hand)

import { existsSync, readFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

import {
  DOCUMENTS,
  MARKERS,
  REQUIRED_MARKERS,
  SNAPSHOT,
  collectFacts,
  refreshMarkers,
} from "./repo-facts.mjs";

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
export const MATRIX = "docs/deployment/supported-capability-matrix.md";
export const EVIDENCE_GO = "cmd/hnbctl/internal/toolkit/evidence.go";

const MARKER_RE = /<!--\s*repo-facts:([a-z0-9_]+)\s*-->([\s\S]*?)<!--\s*\/repo-facts:\1\s*-->/g;

// A bare number is not automatically wrong, but every one of these patterns has
// already drifted once. Keeping them means deleting a marker cannot hide the
// stale number it replaced.
const BARE_NUMBERS = [
  { re: /\ball\s+(\d+)\s+(?:services|modules)\b/gi, key: "cmdModules", what: "all N services/modules" },
  { re: /\b(\d+)\s+sequential\s+migrations\b/gi, key: "forwardMigrations", what: "N sequential migrations" },
  { re: /\b(\d+)\s+(?:domain specs|domains)\b/gi, key: "openspecSpecs", what: "N domains" },
  { re: /Active changes \((\d+) items\)/gi, key: "activeChanges", what: "Active changes (N items)" },
  { re: /Archived changes \((\d+) items\)/gi, key: "archivedChanges", what: "Archived changes (N items)" },
];

function read(root, rel) {
  return readFileSync(path.join(root, rel), "utf8");
}

function tryRead(root, rel) {
  try {
    return read(root, rel);
  } catch {
    return null;
  }
}

export function checkMarkers(root, facts) {
  const errors = [];
  const seen = new Map();
  for (const rel of DOCUMENTS) {
    const text = tryRead(root, rel);
    if (text === null) {
      errors.push(`${rel}: document is missing`);
      continue;
    }
    MARKER_RE.lastIndex = 0;
    let match;
    while ((match = MARKER_RE.exec(text)) !== null) {
      const [, key, raw] = match;
      const derive = MARKERS[key];
      if (!derive) {
        errors.push(`${rel}: unknown marker "${key}"`);
        continue;
      }
      const expected = derive(facts);
      const actual = raw.trim();
      seen.set(key, actual);
      if (actual !== expected) {
        errors.push(`${rel}: marker "${key}" says ${actual}, repository says ${expected}`);
      }
    }
    for (const key of REQUIRED_MARKERS) {
      if (!seen.has(key)) {
        errors.push(`${rel}: required marker "${key}" is absent (deleting it does not fix drift)`);
      }
    }
  }
  return errors;
}

export function checkBareNumbers(root, facts) {
  const errors = [];
  for (const rel of DOCUMENTS) {
    const text = tryRead(root, rel);
    if (text === null) continue;
    for (const rule of BARE_NUMBERS) {
      rule.re.lastIndex = 0;
      let match;
      while ((match = rule.re.exec(text)) !== null) {
        const claimed = Number(match[1]);
        const expected = Number(facts.counts[rule.key]);
        if (claimed !== expected) {
          errors.push(
            `${rel}: "${match[0]}" claims ${claimed}, repository says ${expected} ` +
              `(use <!-- repo-facts:${rule.key} --> instead)`,
          );
        }
      }
    }
  }
  return errors;
}

export function checkSnapshot(root, facts) {
  const raw = tryRead(root, SNAPSHOT);
  if (raw === null) return [`${SNAPSHOT}: snapshot is missing; run node scripts/repo-facts.mjs --write`];
  let parsed;
  try {
    parsed = JSON.parse(raw);
  } catch (error) {
    return [`${SNAPSHOT}: not valid JSON (${error.message})`];
  }
  if (JSON.stringify(parsed) !== JSON.stringify(facts)) {
    return [`${SNAPSHOT}: snapshot is stale; run node scripts/repo-facts.mjs --write`];
  }
  return [];
}

// The README project tree must list only paths that exist. `deploy/helm` lived
// there long after charts moved to `deploy/charts/<umbrella>`.
export function checkTreePaths(root, rel = "README.md") {
  const text = tryRead(root, rel);
  if (text === null) return [];
  const errors = [];
  const blocks = [...text.matchAll(/```[a-z]*\n([\s\S]*?)```/g)].map((m) => m[1]);
  for (const block of blocks) {
    const lines = block.split("\n");
    if (!lines.some((line) => /^[\w.-]+\/$/.test(line.trim()))) continue;
    if (!lines.some((line) => /[├└]──/.test(line))) continue;
    const stack = [];
    for (const line of lines) {
      const marker = /[├└]──\s+(\S+)/.exec(line);
      if (!marker) continue;
      const depth = Math.floor(marker.index / 4);
      const name = marker[1].replace(/#.*$/, "").replace(/\/$/, "").trim();
      if (!name || name.includes("<") || name.includes("…")) continue;
      stack.length = depth;
      stack.push(name);
      const relPath = stack.join("/");
      if (!existsSync(path.join(root, relPath))) {
        errors.push(`${rel}: tree lists "${relPath}" but it does not exist`);
      }
    }
  }
  return errors;
}

function normaliseStatus(value) {
  return value
    .replace(/\*/g, "")
    .replace(/\(candidate\)/gi, "")
    .replace(/\s+/g, " ")
    .trim()
    .toLowerCase();
}

export function parseEvidenceGo(text) {
  const version = /Version:\s+"([^"]+)"/.exec(text)?.[1] ?? null;
  const profilesBlock = /Profiles:\s*\[\]EvidenceProfile\{([\s\S]*?)\n\t\},/.exec(text)?.[1] ?? "";
  const profiles = new Map();
  // Split on the literal rather than on indentation: a reformatted entry must
  // not silently drop out of the comparison the way a missed regex would.
  for (const entry of profilesBlock.split(/\{\s*Name:\s*/).slice(1)) {
    const name = /^"([^"]+)"/.exec(entry)?.[1];
    const status = /Status:\s*"([^"]+)"/.exec(entry)?.[1];
    if (!name || !status) continue;
    const backingList = /Backings:\s*\[\]string\{([^}]*)\}/.exec(entry)?.[1] ?? "";
    const backings = [...backingList.matchAll(/"([^"]+)"/g)].map((m) => m[1]);
    profiles.set(name, { status, backings });
  }
  const certifiedOs = [...(/CertifiedOS:\s*\[\]string\{([^}]*)\}/.exec(text)?.[1] ?? "")
    .matchAll(/"([^"]+)"/g)].map((m) => m[1]);
  const kubernetes = [...(/Kubernetes:\s*\[\]EvidenceVersion\{([\s\S]*?)\n\t\},/.exec(text)?.[1] ?? "")
    .matchAll(/Version:\s*"([^"]+)",\s*Status:\s*"([^"]+)"/g)]
    .map((m) => ({ version: m[1], status: m[2] }));
  return { version, profiles, certifiedOs, kubernetes };
}

function matrixRows(text) {
  const rows = [];
  for (const line of text.split("\n")) {
    if (!line.startsWith("|")) continue;
    const cells = line.split("|").slice(1, -1).map((cell) => cell.trim());
    if (cells.length < 3) continue;
    rows.push(cells);
  }
  return rows;
}

// The matrix is the operator-facing copy of hnbctl's CurrentEvidence. hnbctl is
// the enforcement point, so it wins every disagreement.
export function checkSupportedMatrix(root, paths = {}) {
  const matrixRel = paths.matrix ?? MATRIX;
  const evidenceRel = paths.evidence ?? EVIDENCE_GO;
  const matrixText = tryRead(root, matrixRel);
  const evidenceText = tryRead(root, evidenceRel);
  if (matrixText === null) return [`${matrixRel}: missing`];
  if (evidenceText === null) return [`${evidenceRel}: missing`];

  const evidence = parseEvidenceGo(evidenceText);
  const errors = [];
  const rows = matrixRows(matrixText);

  if (!evidence.version) {
    errors.push(`${evidenceRel}: CurrentEvidence.Version not found`);
  } else {
    const claimed = /CurrentEvidence[^\n]*?版本\s*(\d{4}-\d{2}-\d{2})/.exec(matrixText)?.[1];
    if (!claimed) {
      errors.push(`${matrixRel}: does not state the CurrentEvidence version it mirrors`);
    } else if (claimed !== evidence.version) {
      errors.push(
        `${matrixRel}: mirrors CurrentEvidence ${claimed}, evidence.go says ${evidence.version}`,
      );
    }
  }

  // Only profiles hnbctl knows about are checked. The matrix may describe extra
  // candidate topologies (HA3N) that CurrentEvidence deliberately omits.
  const alias = { "nano/edge": "Nano" };
  const BACKINGS = ["in-cluster-ha", "bundled", "external"];
  const stageRows = new Map();
  for (const cell of rows) {
    if (cell.length < 3) continue;
    const name = alias[cell[0].toLowerCase()] ?? cell[0];
    if (evidence.profiles.has(name)) {
      stageRows.set(name, cell);
    }
  }
  for (const [name, meta] of evidence.profiles) {
    const row = stageRows.get(name);
    const expected = normaliseStatus(meta.status);
    if (!row) {
      errors.push(`${matrixRel}: profile "${name}" is missing (evidence.go says ${expected})`);
      continue;
    }
    const claimed = normaliseStatus(row[2]);
    if (claimed !== expected) {
      errors.push(`${matrixRel}: profile "${name}" says ${claimed}, evidence.go says ${expected}`);
    }
    // "数据面" is part of the certified range, not a preference. A row that
    // advertises a backing hnbctl does not certify would authorise an
    // un-evidenced combination in the operator's head even though the gate
    // refuses it, and a row that omits a certified backing understates it.
    if (!meta.backings.length) continue;
    const declared = BACKINGS.filter((kind) => (row[1] ?? "").toLowerCase().includes(kind));
    for (const kind of declared) {
      if (!meta.backings.includes(kind)) {
        errors.push(
          `${matrixRel}: profile "${name}" claims backing ${kind}, evidence.go certifies only [${meta.backings.join(", ")}]`,
        );
      }
    }
    for (const kind of meta.backings) {
      if (!declared.includes(kind)) {
        errors.push(
          `${matrixRel}: profile "${name}" certifies backing ${kind}, but its 数据面 cell does not list it`,
        );
      }
    }
  }

  for (const os of evidence.certifiedOs) {
    const row = rows.find((cell) => cell[0] === os);
    if (!row) {
      errors.push(`${matrixRel}: certified OS "${os}" is missing from the OS table`);
    } else if (!/certified/i.test(row[row.length - 2] ?? "")) {
      errors.push(`${matrixRel}: certified OS "${os}" is not marked certified`);
    }
  }

  for (const { version, status } of evidence.kubernetes) {
    if (status !== "certified") continue;
    const present = rows.some(
      (cell) => cell[0].toLowerCase() === "kubernetes" && cell[1] === version,
    );
    if (!present) {
      errors.push(
        `${matrixRel}: certified Kubernetes ${version} is missing from the Kubernetes table`,
      );
    }
  }

  return errors;
}

export function validateDocsFacts(root = REPO_ROOT, paths = {}) {
  const facts = collectFacts(root);
  const errors = [
    ...checkMarkers(root, facts),
    ...checkBareNumbers(root, facts),
    ...checkSnapshot(root, facts),
    ...checkTreePaths(root),
    ...checkSupportedMatrix(root, paths),
  ];
  return { facts, errors };
}

export { SNAPSHOT, refreshMarkers };

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const { errors } = validateDocsFacts();
  if (errors.length) {
    for (const error of errors) process.stderr.write(`ERROR ${error}\n`);
    process.stderr.write(`\n${errors.length} documentation drift error(s).\n`);
    process.exitCode = 1;
  } else {
    process.stdout.write("documentation facts are consistent with the repository\n");
  }
}
