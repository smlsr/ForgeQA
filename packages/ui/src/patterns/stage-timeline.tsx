import { cn } from "../lib/cn";

export type StageState = "done" | "running" | "awaiting" | "kicked_back" | "skipped" | "pending";

export interface Stage {
  id: string;
  label: string;
  state: StageState;
  /** Visible and announced name of the state, for example "done". */
  stateLabel: string;
}

export interface StageTimelineProps {
  ariaLabel: string;
  stages: Stage[];
  className?: string;
}

const tone: Record<StageState, string> = {
  done: "border-t-pass bg-muted",
  running: "border-t-info bg-info/10",
  awaiting: "border-t-awaiting bg-awaiting/10",
  kicked_back: "border-t-kicked-back bg-kicked-back/10",
  skipped: "border-t-border border-dashed bg-muted opacity-70",
  pending: "border-t-border bg-transparent",
};

/** The pipeline stages S00 to S11 of a run, in order, each with a visible state word. */
export function StageTimeline({ ariaLabel, stages, className }: StageTimelineProps) {
  return (
    <ol
      aria-label={ariaLabel}
      className={cn("grid list-none gap-1 p-0", className)}
      style={{ gridTemplateColumns: `repeat(${Math.max(stages.length, 1)}, minmax(0, 1fr))` }}
    >
      {stages.map((stage) => (
        <li
          key={stage.id}
          data-state={stage.state}
          className={cn("flex flex-col items-center gap-px rounded-md border-t-[3px] px-0.5 py-1.5 text-center", tone[stage.state])}
        >
          <span className="text-[10.5px] font-medium">{stage.label}</span>
          <span className="text-[10px] text-muted-foreground">{stage.stateLabel}</span>
        </li>
      ))}
    </ol>
  );
}
