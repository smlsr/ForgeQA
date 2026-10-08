import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { REPO_ROOT } from "../scripts/spec.mjs";

export const PACKAGE_DIR = join(REPO_ROOT, "packages", "contracts");

/** Pipeline stages in declaration order (pkg/common/enums.go StageID). */
export const STAGE_IDS = [
  "S00",
  "S01",
  "S02",
  "S03",
  "S03b",
  "S04",
  "S05",
  "S06",
  "S07",
  "S08",
  "S09",
  "S10",
  "S11",
] as const;

function readJson(path: string): Record<string, unknown> {
  return JSON.parse(readFileSync(path, "utf8")) as Record<string, unknown>;
}

/**
 * The run-pass fixture: fixtures/data/run-pass.json when the live fixtures are seeded, else the
 * frozen copy in the spec pack. The pack copy predates stage rows, so they are added here when
 * the file has none: one `ok` StageResult per pipeline stage.
 */
export function runPassFixture(): Record<string, unknown> {
  const live = join(REPO_ROOT, "fixtures", "data", "run-pass.json");
  const frozen = join(REPO_ROOT, "FORGEQA", "spec", "fixtures", "run-pass.json");
  const run = readJson(existsSync(live) ? live : frozen);
  if (run.stages !== undefined) return run;
  return {
    ...run,
    stages: STAGE_IDS.map((stage, index) => ({
      id: `sr-${index + 1}`,
      runId: run.id,
      stage,
      status: "ok",
      output: { stage },
      costUsdMicros: 1000 * (index + 1),
      startedAt: "2026-10-06T10:00:00Z",
      endedAt: "2026-10-06T10:00:01Z",
    })),
  };
}

export function without(record: Record<string, unknown>, ...keys: string[]): Record<string, unknown> {
  return Object.fromEntries(Object.entries(record).filter(([key]) => !keys.includes(key)));
}
