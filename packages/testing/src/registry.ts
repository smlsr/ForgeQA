import { ErrorBodySchema } from "@forge-qa/contracts/errors";
import { ProjectSchema, listProjectsResponse } from "@forge-qa/contracts/projects";
import { RunDetailSchema, getRunsResponse } from "@forge-qa/contracts/runs";
import { z, type ZodType } from "zod";
import { runSummary } from "./fixtures/runs";
import { runFailRow, runPassRow } from "./fixtures/runs";
import type { MockState } from "./state";

/** One fixture and the contract schema it must satisfy. */
export interface FixtureEntry {
  /** What a failure names: a seed file (`run-pass.json`) or `collection/id` (`runs/run-1`). */
  name: string;
  schema: ZodType;
  value: unknown;
}

export interface FixtureIssue {
  fixture: string;
  path: string;
  message: string;
}

/** Fields every project-scoped row of an untyped (`any` in OpenAPI) resource must carry. */
function rowSchema(projectIds: readonly string[]): ZodType {
  return z.object({
    id: z.string().min(1),
    projectId: z.string().refine((id) => projectIds.includes(id), "projectId is not a seeded project"),
  });
}

/** Every seed file the ticket names and every row of the seeded store, paired with its contract schema. */
export function fixtureEntries(state: MockState): FixtureEntry[] {
  const { seed, store } = state;
  const projectIds = store.projects.map((project) => project.id);
  const untyped = rowSchema(projectIds);

  const typed: FixtureEntry[] = [
    { name: "run-pass.json", schema: RunDetailSchema, value: runPassRow(seed) },
    { name: "run-fail-not-queued.json", schema: RunDetailSchema, value: runFailRow(seed) },
    { name: "seed-projects.json", schema: listProjectsResponse, value: { items: seed.projects } },
    { name: "idor-run.json", schema: ErrorBodySchema, value: seed.idor.expect.body },
    { name: "GET /v1/runs", schema: getRunsResponse, value: { items: store.runs.map(runSummary) } },
    ...store.runs.map((run) => ({ name: `runs/${run.id}`, schema: RunDetailSchema as ZodType, value: run })),
    ...store.projects.map((project) => ({ name: `projects/${project.id}`, schema: ProjectSchema as ZodType, value: project })),
  ];

  const collections: Record<string, readonly unknown[]> = {
    tickets: store.tickets,
    stepSets: store.stepSets,
    stepComments: store.stepComments,
    manualItems: store.manualItems,
    evidence: store.evidence,
    workItems: store.workItems,
    approvals: store.approvals,
    clarifications: store.clarifications,
    skills: store.skills,
    strategies: store.strategies,
    proposals: store.proposals,
    selections: store.selections,
    memoryEntries: store.memoryEntries,
    inventory: store.inventory,
    library: store.library,
    datasets: store.datasets,
    voiceScenarios: store.voiceScenarios,
    voiceRoutes: store.voiceRoutes,
    repoTree: store.repoTree,
    ledger: store.ledger,
    configs: store.configs,
    configRevisions: store.configRevisions,
  };
  const rows = Object.entries(collections).flatMap(([collection, items]) =>
    items.map((item) => ({ name: `${collection}/${(item as { id: string }).id}`, schema: untyped, value: item })),
  );
  return [...typed, ...rows];
}

/** Parses every entry; each failure names the fixture and the path inside it. */
export function validateFixtures(entries: readonly FixtureEntry[]): FixtureIssue[] {
  return entries.flatMap((entry) => {
    const parsed = entry.schema.safeParse(entry.value);
    if (parsed.success) return [];
    return parsed.error.issues.map((issue) => ({
      fixture: entry.name,
      path: issue.path.length === 0 ? "(root)" : issue.path.join("."),
      message: issue.message,
    }));
  });
}

export function formatFixtureIssues(issues: readonly FixtureIssue[]): string {
  return issues.map((issue) => `${issue.fixture}: ${issue.path}: ${issue.message}`).join("\n");
}

/** Throws one error that lists every fixture that does not satisfy its contract. */
export function assertFixturesValid(entries: readonly FixtureEntry[]): void {
  const issues = validateFixtures(entries);
  if (issues.length > 0) {
    throw new Error(`${issues.length} fixture issue(s) against @forge-qa/contracts:\n${formatFixtureIssues(issues)}`);
  }
}
