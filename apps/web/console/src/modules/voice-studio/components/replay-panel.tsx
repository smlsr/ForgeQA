import { EmptyState } from "@forge-qa/ui/patterns/empty-state";
import { JsonView } from "@forge-qa/ui/patterns/json-view";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { StatusChip } from "@forge-qa/ui/patterns/status-chip";
import { useVoiceReplay } from "../../../api/voice";
import { ErrorView } from "../../../app/error-view";
import { readAs } from "../model/data";
import { resultsByAc, useReplayHtml } from "../model/replay";
import { ReplayDocumentSchema } from "../model/types";

const RESULT_TONE = (status: string) => (status === "pass" || status === "ok" ? "pass" : status === "fail" ? "fail" : "risk");

/**
 * The replay page of the last call in a sandboxed iframe (no scripts, no same-origin access), and the native
 * twoway and agent-side results of each acceptance criterion in a JSON viewer.
 */
export function ReplayPanel({ scenarioId, scenarioName }: { scenarioId: string; scenarioName: string }) {
  const html = useReplayHtml(scenarioId, true);
  const json = useVoiceReplay(scenarioId);
  const doc = readAs(ReplayDocumentSchema, json.data);
  const grouped = doc === undefined ? [] : resultsByAc(doc);
  return (
    <section aria-label="Replay" className="flex flex-col gap-3">
      {html.isPending ? (
        <Loading label="Loading the replay" rows={3} />
      ) : html.isError ? (
        html.error.kind === "NotFound" ? (
          <EmptyState title="Nothing to replay yet" description="Run the scenario once; the replay page appears when the call has a result." />
        ) : (
          <ErrorView error={html.error} onRetry={() => void html.refetch()} />
        )
      ) : (
        <iframe title={`Replay of ${scenarioName}`} sandbox="" srcDoc={html.data} className="h-96 w-full rounded-md border border-border bg-white" />
      )}
      <div className="flex flex-col gap-2">
        <h3 className="text-[13px] font-semibold">Results per acceptance criterion</h3>
        {json.isPending ? (
          <Loading label="Loading the results" rows={2} />
        ) : doc === undefined ? (
          <p className="text-[13px] text-muted-foreground" data-state="no-results">
            The server did not send per-criterion results for this replay yet.
          </p>
        ) : (
          <>
            <ul aria-label="Verdicts" className="m-0 flex list-none flex-wrap gap-1.5 p-0">
              {grouped.map((entry) => (
                <li key={entry.acId}>
                  <StatusChip status={RESULT_TONE(entry.status ?? "")} label={`${entry.acId} ${entry.status ?? "no verdict"}`} />
                </li>
              ))}
            </ul>
            <JsonView label="Replay results" defaultDepth={3} value={Object.fromEntries(grouped.map((entry) => [entry.acId, { native: entry.native, agent: entry.agent }]))} />
          </>
        )}
      </div>
    </section>
  );
}
