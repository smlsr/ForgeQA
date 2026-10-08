import type { HttpClient } from "@forge-qa/platform/http";
import { useHttp } from "@forge-qa/platform/react";
import { useQuery } from "@tanstack/react-query";
import { voiceKeys } from "../../../api/voice";
import { useScope } from "../../../api/dashboard";
import type { Failure } from "../../../api/dashboard";
import type { ReplayDocument } from "./types";

/**
 * The replay page is HTML (docs/technical/api/voice-api.md), which the JSON helpers of `src/api` cannot
 * read, so the module asks the shared client for the stream and reads the text. Its key extends
 * `voiceKeys.replay`, so every update and run that invalidates the replay refreshes the page too.
 */
export async function fetchReplayHtml(http: HttpClient, id: string, signal?: AbortSignal): Promise<string> {
  const path = `/v1/voice/scenarios/${encodeURIComponent(id)}/replay`;
  const sent = await http.stream(path, { headers: { Accept: "text/html" }, ...(signal === undefined ? {} : { signal }) });
  if (!sent.ok) throw sent.error;
  return sent.value.text();
}

export function useReplayHtml(id: string, enabled: boolean) {
  const scope = useScope();
  const http = useHttp();
  return useQuery<string, Failure>({
    queryKey: [...voiceKeys.replay(scope.project, id), "html"],
    queryFn: ({ signal }) => fetchReplayHtml(http, id, signal),
    enabled: enabled && scope.ready,
    retry: false,
  });
}

export interface AcResults {
  acId: string;
  status: string | undefined;
  native: ReplayDocument["native"];
  agent: ReplayDocument["agent"];
}

/** Native twoway results and agent assertions grouped by acceptance criterion, as the JSON viewer shows them. */
export function resultsByAc(doc: ReplayDocument): AcResults[] {
  const ids = new Set<string>();
  for (const verdict of doc.verdicts) ids.add(verdict.acId);
  for (const result of doc.native) ids.add(result.acId ?? "unassigned");
  for (const result of doc.agent) ids.add(result.acId ?? "unassigned");
  return [...ids].sort().map((acId) => ({
    acId,
    status: doc.verdicts.find((verdict) => verdict.acId === acId)?.status,
    native: doc.native.filter((result) => (result.acId ?? "unassigned") === acId),
    agent: doc.agent.filter((result) => (result.acId ?? "unassigned") === acId),
  }));
}
