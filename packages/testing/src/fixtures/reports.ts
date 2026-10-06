import type { Json } from "../seed";
import type { Row } from "./common";

export type LedgerRow = Row & { kind: string; costUsdMicros: number; runId: string };

export function seedLedger(): LedgerRow[] {
  return [
    { id: "lg-1", projectId: "p-hos", kind: "llm", costUsdMicros: 120_000, runId: "run-1" },
    { id: "lg-2", projectId: "p-hos", kind: "sandbox", costUsdMicros: 30_000, runId: "run-1" },
    { id: "lg-3", projectId: "p-hos", kind: "llm", costUsdMicros: 80_000, runId: "run-fail-1" },
    { id: "lg-loom", projectId: "p-loom", kind: "llm", costUsdMicros: 10_000, runId: "run-loom-1" },
  ];
}

export function buildMonthly(projectId: string, month: string, ledger: LedgerRow[]): Json {
  const rows = ledger.filter((row) => row.projectId === projectId);
  return {
    projectId,
    month,
    runs: new Set(rows.map((row) => row.runId)).size,
    costUsdMicros: rows.reduce((sum, row) => sum + row.costUsdMicros, 0),
  };
}

export function buildChangelog(week: string, audience: string): Json {
  return {
    week,
    audience,
    entries: [{ ticketRef: "HOS-1", title: "Settings row defaults to 30 days", audience: "customer" }],
  };
}
