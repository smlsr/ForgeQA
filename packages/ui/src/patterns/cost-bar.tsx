import { cn } from "../lib/cn";

export interface CostSegment {
  id: string;
  label: string;
  value: number;
}

export interface CostBarProps {
  /** Accessible name, for example "Cost this month". */
  label: string;
  segments: CostSegment[];
  budget: number;
  formatValue: (value: number) => string;
  /** Text next to the budget, for example "budget". */
  budgetLabel: string;
  /** Shown instead of nothing when spend exceeds the budget; the bar also turns the fail colour. */
  overBudgetLabel: string;
  className?: string;
}

const shades = ["bg-primary", "bg-info", "bg-awaiting", "bg-risk", "bg-untested"];

/** Spend against a budget. Every segment and the total are also written out as text. */
export function CostBar({ label, segments, budget, formatValue, budgetLabel, overBudgetLabel, className }: CostBarProps) {
  const spent = segments.reduce((sum, segment) => sum + segment.value, 0);
  const over = spent > budget;
  const scale = Math.max(spent, budget, Number.EPSILON);
  return (
    <div className={cn("flex flex-col gap-1.5", className)}>
      <div
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={budget}
        aria-valuenow={Math.min(spent, budget)}
        aria-valuetext={`${formatValue(spent)} / ${formatValue(budget)}${over ? ` (${overBudgetLabel})` : ""}`}
        className={cn("flex h-2 overflow-hidden rounded-sm bg-muted", over && "outline outline-1 outline-fail")}
      >
        {segments.map((segment, index) => (
          <i
            key={segment.id}
            className={cn("block h-full", over ? "bg-fail" : shades[index % shades.length])}
            style={{ width: `${(segment.value / scale) * 100}%` }}
          />
        ))}
      </div>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted-foreground">
        <span className={cn("font-semibold tabular-nums", over ? "text-fail" : "text-foreground")}>
          {formatValue(spent)} / {formatValue(budget)} {budgetLabel}
        </span>
        {over ? <span className="font-semibold text-fail">{overBudgetLabel}</span> : null}
        <ul className="flex list-none flex-wrap gap-x-3 p-0">
          {segments.map((segment) => (
            <li key={segment.id} className="tabular-nums">
              {segment.label} {formatValue(segment.value)}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
