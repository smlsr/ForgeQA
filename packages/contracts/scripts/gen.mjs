import { execFile } from "node:child_process";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";
import { generate } from "orval";
import { listOperations, loadSpec, PACKAGE_DIR, REPO_ROOT } from "./spec.mjs";

/**
 * `node scripts/gen.mjs [--out <dir>] [--spec-dir <dir>] [--check]`
 *
 * Reads the four OpenAPI files, writes one Zod module per resource plus manifest.json into the
 * output directory (default src/generated). `--check` generates into a temporary directory and
 * exits 1 naming every file that differs from the output directory.
 */

export const GENERATED_DIR = join(PACKAGE_DIR, "src", "generated");
export const MANIFEST_FILE = "manifest.json";

const SUFFIXES = ["Header", "Params", "QueryParams", "Body", "Response"];

function buildManifest(document, outDir) {
  const exported = new Map();
  for (const name of readdirSync(outDir).filter((file) => file.endsWith(".ts"))) {
    const source = readFileSync(join(outDir, name), "utf8");
    exported.set(name.replace(/\.ts$/, ""), new Set([...source.matchAll(/^export const (\w+)/gm)].map((m) => m[1])));
  }
  return listOperations(document).map((operation) => ({
    ...operation,
    exports: SUFFIXES.map((suffix) => `${operation.operationId}${suffix}`).filter((name) =>
      exported.get(operation.resource)?.has(name),
    ),
  }));
}

const SELF = fileURLToPath(import.meta.url);
const execFileAsync = promisify(execFile);

/**
 * Generates the contract modules into `outDir` and returns the manifest. orval keeps state for the
 * life of its process (a repeated run renames constants, e.g. `...Max` to `...MaxOne`), so each
 * generation runs in its own process and the output depends on the spec alone.
 */
export async function generateContracts({ outDir = GENERATED_DIR, rootDir = REPO_ROOT, specDir } = {}) {
  const args = [SELF, "--out", outDir, "--root", rootDir, ...(specDir === undefined ? [] : ["--spec-dir", specDir])];
  try {
    await execFileAsync(process.execPath, args, { cwd: PACKAGE_DIR, maxBuffer: 64 * 1024 * 1024 });
  } catch (failure) {
    throw new Error(`contract generation failed: ${failure.stderr || failure.message}`, { cause: failure });
  }
  return JSON.parse(readFileSync(join(outDir, MANIFEST_FILE), "utf8"));
}

async function generateInProcess({ outDir, rootDir, specDir }) {
  const { document } = loadSpec({ rootDir, specDir });
  const work = mkdtempSync(join(tmpdir(), "forge-qa-contracts-"));
  try {
    const input = join(work, "openapi.json");
    writeFileSync(input, JSON.stringify(document));
    await generate(
      {
        input: { target: input },
        output: {
          target: outDir,
          mode: "tags",
          client: "zod",
          fileExtension: ".ts",
          clean: true,
          prettier: false,
        },
      },
      work,
    );
    const manifest = buildManifest(document, outDir);
    writeFileSync(join(outDir, MANIFEST_FILE), `${JSON.stringify(manifest, null, 2)}\n`);
    return manifest;
  } finally {
    rmSync(work, { recursive: true, force: true });
  }
}

function listFiles(dir) {
  return readdirSync(dir).sort();
}

/** Files of `generatedDir` that differ from a fresh generation. Empty means no drift. */
export async function checkDrift({ generatedDir = GENERATED_DIR, rootDir = REPO_ROOT, specDir } = {}) {
  const fresh = mkdtempSync(join(tmpdir(), "forge-qa-contracts-drift-"));
  try {
    await generateContracts({ outDir: fresh, rootDir, specDir });
    mkdirSync(generatedDir, { recursive: true });
    const expected = listFiles(fresh);
    const actual = listFiles(generatedDir);
    const drift = [];
    for (const file of new Set([...expected, ...actual])) {
      if (!expected.includes(file)) drift.push({ file, reason: "stale: no longer generated" });
      else if (!actual.includes(file)) drift.push({ file, reason: "missing: not checked in" });
      else if (readFileSync(join(fresh, file), "utf8") !== readFileSync(join(generatedDir, file), "utf8")) {
        drift.push({ file, reason: "changed: differs from the spec" });
      }
    }
    return drift.sort((a, b) => a.file.localeCompare(b.file));
  } finally {
    rmSync(fresh, { recursive: true, force: true });
  }
}

export function formatDrift(drift, generatedDir = GENERATED_DIR) {
  const lines = drift.map(({ file, reason }) => `  ${relative(REPO_ROOT, join(generatedDir, file))} (${reason})`);
  return `Generated contracts drifted from api/openapi:\n${lines.join("\n")}\nRun \`pnpm turbo run gen --filter=@forge-qa/contracts\` and commit the result.`;
}

function parseArgs(argv) {
  const args = { check: false };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "--check") args.check = true;
    else if (arg === "--out" && argv[i + 1] !== undefined) args.out = resolve(argv[++i]);
    else if (arg === "--root" && argv[i + 1] !== undefined) args.root = resolve(argv[++i]);
    else if (arg === "--spec-dir" && argv[i + 1] !== undefined) args.specDir = resolve(argv[++i]);
    else throw new Error(`unknown argument: ${arg}`);
  }
  return args;
}

if (process.argv[1] !== undefined && resolve(process.argv[1]) === SELF) {
  const args = parseArgs(process.argv.slice(2));
  if (args.check) {
    const drift = await checkDrift({
      specDir: args.specDir,
      ...(args.root ? { rootDir: args.root } : {}),
      ...(args.out ? { generatedDir: args.out } : {}),
    });
    if (drift.length > 0) {
      console.error(formatDrift(drift, args.out));
      process.exit(1);
    }
    console.log("contracts: no drift");
  } else {
    const manifest = await generateInProcess({
      outDir: args.out ?? GENERATED_DIR,
      rootDir: args.root ?? REPO_ROOT,
      specDir: args.specDir,
    });
    console.log(`contracts: generated ${manifest.length} operations`);
  }
}
