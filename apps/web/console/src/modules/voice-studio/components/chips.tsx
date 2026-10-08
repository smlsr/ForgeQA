import { Badge } from "@forge-qa/ui/primitives/badge";
import { StatusChip } from "@forge-qa/ui/patterns/status-chip";
import type { Status } from "@forge-qa/ui/tokens";

const STATUS_TONE: Record<string, { tone: Status; label: string }> = {
  draft: { tone: "untested", label: "Draft" },
  compiled: { tone: "awaiting", label: "Compiled" },
  run: { tone: "pass", label: "Run" },
  promoted: { tone: "pass", label: "Promoted" },
  needs_route: { tone: "risk", label: "Needs route" },
};

export function ScenarioStatusChip({ status }: { status: string }) {
  const entry = STATUS_TONE[status] ?? { tone: "untested" as const, label: status };
  return <StatusChip status={entry.tone} label={entry.label} data-scenario-status={status} {...(status === "promoted" ? { variant: "solid" as const } : {})} />;
}

export function CostBadge({ costClass }: { costClass: string }) {
  return (
    <Badge variant={costClass === "high" ? "destructive" : "muted"} data-cost-class={costClass}>
      {costClass} cost
    </Badge>
  );
}

export function RouteChip({ dest, costClass }: { dest: string; costClass?: string | undefined }) {
  return (
    <span className="rounded-md border border-border bg-muted px-2 py-0.5 font-mono text-[12px]" data-route={dest}>
      route {dest}
      {costClass === undefined ? "" : ` · ${costClass}`}
    </span>
  );
}
