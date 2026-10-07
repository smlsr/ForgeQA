import { StatusChip } from "@forge-qa/ui/patterns/status-chip";
import type { Status } from "@forge-qa/ui/tokens";
import { z } from "zod";
import { useRun, useRunEvents, useRunStages } from "../../../api/runs";
import { readAs } from "../model/data";

export const FINISHED = new Set(["pass", "fail", "risk", "kicked_back"]);

const StageRows = z.looseObject({ items: z.array(z.looseObject({ stage: z.string(), status: z.string() })).default([]) });
const Detail = z.looseObject({ overall: z.string().optional() });

const STAGE_TONE: Record<string, Status> = { ok: "pass", fail: "fail", skipped: "untested", kicked_back: "kicked_back", awaiting: "awaiting" };

export function isFinished(overall: string | undefined): boolean {
  return overall !== undefined && FINISHED.has(overall);
}

export interface RunPanelProps {
  runId: string;
}

/**
 * Live progress of one run: the stage list follows `com.forgeqa.stage.completed` over SSE, the overall result
 * follows `run.finished`. The summary is a live region, so the state change is announced.
 */
export function RunPanel({ runId }: RunPanelProps) {
  const events = useRunEvents(runId);
  const run = useRun(runId);
  const stages = useRunStages(runId);
  const overall = readAs(Detail, run.data)?.overall;
  const rows = readAs(StageRows, stages.data)?.items ?? [];
  const finished = isFinished(overall);
  const summary = finished ? `Run ${runId} finished: ${overall}.` : `Run ${runId} is running (${events.status === "open" ? "live" : events.status}).`;
  return (
    <section aria-label="Run progress" data-state={finished ? "run-finished" : "run-live"} className="flex flex-col gap-2">
      <p role="status" aria-live="polite" className="text-[13px] font-medium">
        {summary}
      </p>
      {rows.length === 0 ? (
        <p className="text-[13px] text-muted-foreground">Waiting for the first stage…</p>
      ) : (
        <ol aria-label="Stages" className="m-0 flex list-none flex-wrap gap-1.5 p-0">
          {rows.map((row) => (
            <li key={row.stage}>
              <StatusChip status={STAGE_TONE[row.status] ?? "untested"} label={`${row.stage} ${row.status}`} />
            </li>
          ))}
        </ol>
      )}
    </section>
  );
}
