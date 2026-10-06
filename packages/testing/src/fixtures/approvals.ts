import { at, type Row } from "./common";

export type ApprovalRow = Row & { kind: string; state: "pending" | "approved" | "rejected"; runId: string };

export function buildApproval(overrides: Partial<ApprovalRow> = {}): ApprovalRow {
  return {
    id: "ap-1",
    projectId: "p-hos",
    kind: "plan",
    state: "pending",
    runId: "run-running-1",
    subject: "Test plan for HOS-5",
    requestedBy: "u-qa",
    requestedAt: at(40),
    ...overrides,
  };
}

export function seedApprovals(): ApprovalRow[] {
  return [
    buildApproval(),
    buildApproval({ id: "ap-2", kind: "costly_skill", subject: "twoway-voice-e2e on HOS-5" }),
    buildApproval({ id: "ap-loom", projectId: "p-loom", runId: "run-loom-1" }),
  ];
}
