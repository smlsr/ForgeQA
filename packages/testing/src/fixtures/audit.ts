import { at, type Row } from "./common";

export type AuditRow = Row & { tenantId: string; actor: string; action: string; payload: Record<string, unknown>; createdAt: string };

export function buildAudit(overrides: Partial<AuditRow> = {}): AuditRow {
  return {
    id: "au-1",
    tenantId: "t1",
    projectId: "p-hos",
    actor: "u-admin",
    action: "skill.disable",
    payload: { target: "twoway-voice-e2e" },
    createdAt: at(90),
    ...overrides,
  };
}

export function seedAudit(): AuditRow[] {
  return [
    buildAudit(),
    buildAudit({ id: "au-2", actor: "u-qa", action: "run.start", payload: { target: "run-1" }, createdAt: at(100) }),
    buildAudit({ id: "au-t2", tenantId: "t2", projectId: "p-other", actor: "u-t2", action: "run.start", payload: { target: "run-other-1" } }),
  ];
}
