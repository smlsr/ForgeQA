import type { Json } from "../seed";
import { at, type Row } from "./common";

export type TicketRow = Row & { ref: string };

export function buildTicket(overrides: Partial<TicketRow> = {}): TicketRow {
  const ref = overrides.ref ?? "HOS-1";
  return {
    id: ref,
    ref,
    projectId: "p-hos",
    source: "jira",
    summary: "Settings row defaults to 30 days",
    issueType: "Story",
    priority: "High",
    labels: ["layer:ui"],
    why: "Admins need a retention default they can rely on.",
    what: "Show a retention row on the settings page that defaults to 30 days.",
    acceptanceCriteria: [
      { id: "AC-1", kind: "happy", text: "Given a new project, when settings open, then retention shows 30 days." },
      { id: "AC-3", kind: "negative", text: "Given a value above 365, when saved, then the form shows an error." },
    ],
    jiraKey: ref,
    updatedAt: at(5),
    ...overrides,
  };
}

export function seedTickets(): TicketRow[] {
  return [
    buildTicket(),
    buildTicket({ ref: "HOS-2", id: "HOS-2", summary: "Export button hides on empty reports" }),
    buildTicket({ ref: "HOS-4", id: "HOS-4", summary: "Manual review for the retention row" }),
    buildTicket({ ref: "LOOM-1", id: "LOOM-1", projectId: "p-loom", summary: "Loom board loads in two seconds" }),
    buildTicket({ ref: "OTH-1", id: "OTH-1", projectId: "p-other", summary: "Other tenant ticket" }),
  ];
}

export function buildGate(ticket: TicketRow): Json {
  return {
    ticketRef: ticket.ref,
    completeness: { status: "pass", missing: [] },
    acAssessment: {
      status: "pass",
      items: (ticket.acceptanceCriteria as Json[]).map((ac) => ({ acId: ac.id, verdict: "testable" })),
    },
    assessedAt: at(6),
  };
}
