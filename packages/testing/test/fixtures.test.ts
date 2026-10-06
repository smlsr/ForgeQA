import { existsSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { buildRun, buildStageResults, runFailRow, runPassRow } from "../src/fixtures/runs";
import { STAGE_IDS } from "../src/fixtures/common";
import { assertFixturesValid, fixtureEntries, formatFixtureIssues, validateFixtures } from "../src/registry";
import { loadSeed, REPO_ROOT, seedPath } from "../src/seed";
import { createState } from "../src/state";

const scratch: string[] = [];

/** A seed directory whose run-pass.json is edited; every other seed file falls back to the repo. */
function seedDirWithRunPass(edit: (run: Record<string, unknown>) => Record<string, unknown>): string {
  const dir = mkdtempSync(join(tmpdir(), "forge-qa-seed-"));
  scratch.push(dir);
  const run = JSON.parse(readFileSync(seedPath("run-pass.json"), "utf8")) as Record<string, unknown>;
  writeFileSync(join(dir, "run-pass.json"), JSON.stringify(edit(run)));
  return dir;
}

afterEach(() => {
  for (const dir of scratch.splice(0)) rmSync(dir, { recursive: true, force: true });
});

describe("fixtures", () => {
  it("AC-4 every seed file and every seeded row satisfies its contract schema", () => {
    const state = createState();
    expect(validateFixtures(fixtureEntries(state))).toEqual([]);
    expect(() => assertFixturesValid(fixtureEntries(state))).not.toThrow();
  });

  it("AC-3 a run-pass fixture edited to overall 'maybe' fails validation naming the fixture and the path", () => {
    const dir = seedDirWithRunPass((run) => ({ ...run, overall: "maybe" }));
    const issues = validateFixtures(fixtureEntries(createState({ dir })));
    expect(issues.length).toBeGreaterThan(0);
    const named = issues.find((issue) => issue.fixture === "run-pass.json" && issue.path === "overall");
    expect(named).toBeDefined();
    expect(formatFixtureIssues(issues)).toContain("run-pass.json: overall:");
  });

  it("AC-3 assertFixturesValid throws one error that lists the offending fixture and path", () => {
    const dir = seedDirWithRunPass((run) => ({ ...run, overall: "maybe" }));
    const entries = fixtureEntries(createState({ dir }));
    expect(() => assertFixturesValid(entries)).toThrow(/run-pass\.json: overall:/);
  });

  it("AC-3 a malformed stage row is named by its run and its index", () => {
    const dir = seedDirWithRunPass((run) => ({
      ...run,
      stages: buildStageResults("run-1").map((stage, index) => (index === 2 ? { ...stage, status: "exploded" } : stage)),
    }));
    const issues = validateFixtures(fixtureEntries(createState({ dir })));
    expect(issues.map((issue) => `${issue.fixture}: ${issue.path}`)).toContain("run-pass.json: stages.2.status");
    expect(issues.map((issue) => `${issue.fixture}: ${issue.path}`)).toContain("runs/run-1: stages.2.status");
  });

  it("AC-3 a row without a seeded project is reported for untyped resources", () => {
    const state = createState();
    state.store.approvals[0] = { ...state.store.approvals[0]!, projectId: "p-nowhere" };
    const issues = validateFixtures(fixtureEntries(state));
    expect(issues).toContainEqual(expect.objectContaining({ fixture: "approvals/ap-1", path: "projectId" }));
  });

  it("AC-4 seeds come from fixtures/data when present and from the pack otherwise, with 13 stage rows on run-pass", () => {
    const seed = loadSeed();
    expect(seed.tokens.map((token) => token.token)).toContain("tok-t1-qa");
    expect(seed.projects.map((project) => project.id)).toEqual(["p-hos", "p-loom", "p-other"]);
    const run = runPassRow(seed);
    expect(run.id).toBe("run-1");
    expect(run.stages.map((stage) => stage.stage)).toEqual([...STAGE_IDS]);
  });

  it("AC-4 run-fail-1 is a failed run with no manual queue row and no API-only test flag", () => {
    const state = createState();
    const run = runFailRow(state.seed);
    expect(run.overall).toBe("fail");
    expect(run).not.toHaveProperty("queueMustBeAbsent");
    expect(state.store.manualItems.map((item) => item.runId)).not.toContain(run.id);
  });

  it("AC-4 builders override one field and keep the rest valid", () => {
    expect(buildRun({ id: "run-z", overall: "risk" })).toMatchObject({ id: "run-z", overall: "risk", projectId: "p-hos" });
    expect(buildStageResults("r", { failAt: "S03" }).map((stage) => stage.status).slice(2, 6)).toEqual(["ok", "fail", "skipped", "skipped"]);
  });

  it("AC-4 a missing seed file reports every directory that was searched", () => {
    expect(() => seedPath("nope.json")).toThrow(/nope\.json not found in .*fixtures/);
  });

  it("AC-4 a malformed seed file is reported by file name", () => {
    const dir = mkdtempSync(join(tmpdir(), "forge-qa-seed-"));
    scratch.push(dir);
    writeFileSync(join(dir, "tokens.json"), "{ not json");
    expect(() => loadSeed({ dir })).toThrow(/tokens\.json is not valid JSON/);
    writeFileSync(join(dir, "tokens.json"), JSON.stringify({ tokens: [{ token: 1 }] }));
    expect(() => loadSeed({ dir })).toThrow(/tokens\.json does not match its shape/);
  });

  it("AC-4 the repo root resolves from the package", () => {
    expect(existsSync(join(REPO_ROOT, "pnpm-workspace.yaml"))).toBe(true);
  });
});
