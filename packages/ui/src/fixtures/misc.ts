import type { DataTableColumn } from "../patterns/data-table";

export interface RunRow {
  id: string;
  ticket: string;
  verdict: "pass" | "risk" | "fail";
  minutes: number;
  cost: number;
}

export const runRows: RunRow[] = [
  { id: "run-3", ticket: "HOS-77", verdict: "risk", minutes: 31, cost: 3.12 },
  { id: "run-2", ticket: "HOS-75", verdict: "pass", minutes: 18, cost: 1.9 },
  { id: "run-1", ticket: "LOOM-12", verdict: "fail", minutes: 44, cost: 4.4 },
];

export const runColumns: DataTableColumn<RunRow>[] = [
  { id: "ticket", header: "Ticket", accessor: (row) => row.ticket, sortable: true },
  { id: "verdict", header: "Verdict", accessor: (row) => row.verdict, sortable: true },
  { id: "minutes", header: "Minutes", accessor: (row) => row.minutes, sortable: true, align: "right" },
  { id: "cost", header: "Cost", accessor: (row) => row.cost, cell: (row) => `$${row.cost.toFixed(2)}`, sortable: true, align: "right" },
];

export const chartData = [
  { day: "Mon", pass: 12, risk: 3, fail: 1 },
  { day: "Tue", pass: 15, risk: 2, fail: 2 },
  { day: "Wed", pass: 11, risk: 4, fail: 0 },
  { day: "Thu", pass: 18, risk: 1, fail: 1 },
];

export const jsonSample = {
  run: "run-3",
  verdict: "risk",
  gates: { coverageChangedPct: 86, mutationScore: 65 },
  skills: ["gotest-unit", "redis-inject"],
  api_key: "fqa_live_do_not_show",
  retried: true,
  note: null,
};

export const markdownSample = `## Retention

Changed **retention** to \`31\` days. See [the run](https://example.test/run-3).

- AC-1 trims at 31 days
- AC-2 override respected

> Flaky: AC-3 passed on retry.

<script>alert("x")</script>
[bad](javascript:alert(1))
`;

export const yamlSample = "retention:\n  days: 31\n  scope: [runs, evidence]\n";
