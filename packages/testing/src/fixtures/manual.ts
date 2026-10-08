import { at, type Row } from "./common";

export type ManualItemRow = Row & {
  runId: string;
  state: "pending" | "in_review" | "accepted" | "rejected" | "test_fix";
  slaDueAt: string;
  ticketRef: string;
  acs: { acId: string; status: string; comment?: string }[];
};

export type EvidenceRow = Row & { queueId: string };

export function buildManualItem(overrides: Partial<ManualItemRow> = {}): ManualItemRow {
  return {
    id: "mq-1",
    projectId: "p-hos",
    runId: "run-risk-1",
    state: "pending",
    slaDueAt: at(24 * 60),
    ticketRef: "HOS-4",
    acs: [
      { acId: "AC-1", status: "untested" },
      { acId: "AC-3", status: "untested" },
    ],
    ...overrides,
  };
}

/** Manual queue seeds. `run-fail-1` is never queued: a FAIL does not reach a person (acceptance query Q6). */
export function seedManualItems(): ManualItemRow[] {
  return [
    buildManualItem(),
    buildManualItem({ id: "mq-2", runId: "run-risk-2", ticketRef: "HOS-1", state: "in_review" }),
    buildManualItem({ id: "mq-loom", projectId: "p-loom", runId: "run-loom-1", ticketRef: "LOOM-1" }),
  ];
}

export function buildEvidence(overrides: Partial<EvidenceRow> = {}): EvidenceRow {
  return {
    id: "ev-1",
    projectId: "p-hos",
    queueId: "mq-1",
    kind: "screenshot",
    acId: "AC-1",
    filename: "ac1.png",
    contentType: "image/png",
    bytes: 1024,
    caption: "settings row default 30",
    createdAt: at(30),
    ...overrides,
  };
}

export function seedEvidence(): EvidenceRow[] {
  return [buildEvidence()];
}

export type WorkItemRow = Row & { kind: string; runId: string; ticketRef: string; state: string; updatedAt: string };

export function seedWorkItems(): WorkItemRow[] {
  return [
    { id: "wk-1", projectId: "p-hos", kind: "run", runId: "run-running-1", ticketRef: "HOS-5", state: "running", stage: "S04", pass: 1, updatedAt: at(-5) },
    { id: "wk-2", projectId: "p-hos", kind: "run", runId: "run-kicked-1", ticketRef: "HOS-6", state: "kicked-back", stage: "S01", pass: 1, updatedAt: at(-30) },
    { id: "wk-loom", projectId: "p-loom", kind: "run", runId: "run-loom-1", ticketRef: "LOOM-1", state: "done", pass: 1, updatedAt: at(-60) },
  ];
}
