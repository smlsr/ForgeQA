import { at, type Row } from "./common";

export type StrategyRow = Row & { key: string; title: string; status: "draft" | "active" | "retired" };
export type ProposalRow = Row & { text: string; state: "pending" | "approved" | "rejected" | "changes_requested" };

export function buildStrategy(overrides: Partial<StrategyRow> = {}): StrategyRow {
  const key = overrides.key ?? "balanced";
  return {
    id: key,
    projectId: "p-hos",
    key,
    title: "Balanced",
    status: "active",
    version: 1,
    appliesWhen: {},
    weights: { unit: 2, ui: 1 },
    minCasesPerAc: 1,
    costCeiling: "medium",
    updatedAt: at(3),
    ...overrides,
  };
}

export function seedStrategies(): StrategyRow[] {
  return [
    buildStrategy(),
    buildStrategy({ key: "voice-heavy", title: "Voice heavy", status: "draft", costCeiling: "high" }),
    buildStrategy({ key: "balanced", projectId: "p-loom", id: "balanced" }),
  ];
}

export function buildProposal(overrides: Partial<ProposalRow> = {}): ProposalRow {
  return { id: "sp-1", projectId: "p-hos", text: "Prefer unit proof when an AC names a function", state: "pending", createdAt: at(4), ...overrides };
}

export function seedProposals(): ProposalRow[] {
  return [buildProposal()];
}

export function seedSelections(): Row[] {
  return [{ id: "sel-1", projectId: "p-hos", runId: "run-1", strategyKey: "balanced", reason: "default for ui tickets" }];
}
