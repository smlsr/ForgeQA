import { at, type Row } from "./common";

export type StepSetRow = Row & { ticketRef: string; steps: Record<string, unknown>[] };
export type StepCommentRow = Row & { stepSetId: string };

export function buildStep(overrides: Record<string, unknown> = {}): Record<string, unknown> {
  return {
    id: "st-1",
    acId: "AC-1",
    order: 1,
    preconditions: ["A project with default settings exists"],
    action: "Open Settings",
    expected: "Retention shows 30 days",
    kind: "manual",
    ...overrides,
  };
}

export function buildStepSet(overrides: Partial<StepSetRow> = {}): StepSetRow {
  return {
    id: "ss-1",
    projectId: "p-hos",
    ticketRef: "HOS-1",
    revision: 1,
    source: "ai",
    status: "in_review",
    steps: [buildStep(), buildStep({ id: "st-2", acId: "AC-3", order: 2, action: "Enter 400 and save", expected: "An error appears" })],
    updatedAt: at(7),
    ...overrides,
  };
}

export function seedStepSets(): StepSetRow[] {
  return [buildStepSet(), buildStepSet({ id: "ss-loom", projectId: "p-loom", ticketRef: "LOOM-1" })];
}

export function buildStepComment(overrides: Partial<StepCommentRow> = {}): StepCommentRow {
  return {
    id: "sc-1",
    projectId: "p-hos",
    stepSetId: "ss-1",
    stepId: "st-1",
    body: "Say which settings page.",
    author: "u-qa",
    createdAt: at(8),
    ...overrides,
  };
}

export function seedStepComments(): StepCommentRow[] {
  return [buildStepComment()];
}
