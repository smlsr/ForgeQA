import { at, type Row } from "./common";

export type ClarificationRow = Row & {
  runId: string;
  status: "open" | "answered";
  questions: { n: number; text: string }[];
  answers: { n: number; text: string }[];
};

export function buildClarification(overrides: Partial<ClarificationRow> = {}): ClarificationRow {
  return {
    id: "cl-1",
    projectId: "p-hos",
    runId: "run-kicked-1",
    ticketRef: "HOS-6",
    status: "open",
    questions: [{ n: 1, text: "Which environment does AC-2 run against?" }],
    answers: [],
    createdAt: at(50),
    ...overrides,
  };
}

export function seedClarifications(): ClarificationRow[] {
  return [
    buildClarification(),
    buildClarification({ id: "cl-loom", projectId: "p-loom", runId: "run-loom-1", ticketRef: "LOOM-1" }),
  ];
}
