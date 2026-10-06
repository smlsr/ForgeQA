import { spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { parse, stringify } from "yaml";
import { checkDrift, formatDrift, generateContracts, GENERATED_DIR } from "../scripts/gen.mjs";
import { resolveSpecFiles, resourceOf } from "../scripts/spec.mjs";
import { PACKAGE_DIR } from "./helpers";

const scratch: string[] = [];
afterEach(() => {
  for (const dir of scratch.splice(0)) rmSync(dir, { recursive: true, force: true });
});

function tempDir(prefix: string): string {
  const dir = mkdtempSync(join(tmpdir(), prefix));
  scratch.push(dir);
  return dir;
}

/** A private copy of the four spec files the generator resolves for this checkout. */
function copySpecs(): string {
  const dir = tempDir("forge-qa-spec-");
  for (const { name, path } of resolveSpecFiles()) cpSync(path, join(dir, name));
  return dir;
}

interface Probe {
  resource: string;
  file: string;
}

/** Adds a new field to the first JSON request body schema in forge-qa-console.yaml. */
function addFieldToConsoleSpec(specDir: string): Probe {
  const file = join(specDir, "forge-qa-console.yaml");
  const doc = parse(readFileSync(file, "utf8")) as {
    paths: Record<string, Record<string, { requestBody?: { content?: Record<string, { schema?: { properties?: Record<string, unknown> } }> } }>>;
  };
  for (const [path, item] of Object.entries(doc.paths)) {
    for (const operation of Object.values(item)) {
      const schema = operation.requestBody?.content?.["application/json"]?.schema;
      if (schema?.properties === undefined) continue;
      schema.properties.driftProbe = { type: "string" };
      writeFileSync(file, stringify(doc));
      return { resource: resourceOf(path), file: `${resourceOf(path)}.ts` };
    }
  }
  throw new Error("forge-qa-console.yaml has no JSON request body schema to extend");
}

describe("drift check", () => {
  it("AC-3 the checked-in src/generated matches a fresh generation from the current spec", async () => {
    expect(await checkDrift()).toEqual([]);
  });

  it("AC-3 a copy of the spec files produces no drift (the harness itself is neutral)", async () => {
    expect(await checkDrift({ specDir: copySpecs() })).toEqual([]);
  });

  it("AC-3 a new field in forge-qa-console.yaml fails the drift check naming the changed file; regenerating passes", async () => {
    const specDir = copySpecs();
    const generatedDir = tempDir("forge-qa-generated-");
    cpSync(GENERATED_DIR, generatedDir, { recursive: true });

    const probe = addFieldToConsoleSpec(specDir);
    const drift = await checkDrift({ specDir, generatedDir });
    expect(drift.map((entry) => entry.file)).toEqual([probe.file]);
    expect(drift[0]?.reason).toContain("changed");
    expect(formatDrift(drift, generatedDir)).toContain(probe.file);

    await generateContracts({ specDir, outDir: generatedDir });
    expect(await checkDrift({ specDir, generatedDir })).toEqual([]);
    expect(readFileSync(join(generatedDir, probe.file), "utf8")).toContain("driftProbe");
  });

  it("AC-3 a generated file that is missing or stale is reported by name", async () => {
    const generatedDir = tempDir("forge-qa-generated-");
    cpSync(GENERATED_DIR, generatedDir, { recursive: true });
    rmSync(join(generatedDir, "runs.ts"));
    writeFileSync(join(generatedDir, "ghost.ts"), "export const ghost = 1;\n");
    const drift = await checkDrift({ generatedDir });
    expect(drift).toEqual([
      { file: "ghost.ts", reason: expect.stringContaining("stale") },
      { file: "runs.ts", reason: expect.stringContaining("missing") },
    ]);
  });

  it("AC-3 `gen.mjs --check` exits 1 and names the drifted file, then exits 0 once regenerated", () => {
    const specDir = copySpecs();
    const probe = addFieldToConsoleSpec(specDir);
    const run = (args: string[]) =>
      spawnSync(process.execPath, ["scripts/gen.mjs", ...args], { cwd: PACKAGE_DIR, encoding: "utf8" });

    const drifted = run(["--check", "--spec-dir", specDir]);
    expect(drifted.status).toBe(1);
    expect(drifted.stderr).toContain(probe.file);

    const out = tempDir("forge-qa-generated-");
    expect(run(["--spec-dir", specDir, "--out", out]).status).toBe(0);
    const clean = run(["--check", "--spec-dir", specDir, "--out", out]);
    expect(clean.status).toBe(0);
    expect(clean.stdout).toContain("no drift");
  });
});
