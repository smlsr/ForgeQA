import { useEffect, useMemo, useSyncExternalStore } from "react";
import type { Parser, RequestOptions } from "../http";
import { IDLE_SNAPSHOT, createSseStore, type SseEvent, type SseSnapshot } from "../sse";
import type { SseBackoff } from "../sse";
import { useHttp } from "./http";

export interface UseSseOptions<T> {
  path: string;
  schema: Parser<T>;
  onEvent: (event: SseEvent<T>) => void;
  query?: RequestOptions["query"];
  /** Set to false to keep the stream closed, for example until an id is known. Default true. */
  enabled?: boolean;
  heartbeatTimeoutMs?: number;
  backoff?: SseBackoff;
}

const idleStore = {
  subscribe: () => () => undefined,
  getSnapshot: (): SseSnapshot => IDLE_SNAPSHOT,
};

/** Subscribes to a server-sent event stream for as long as the component is mounted. */
export function useSSE<T>(options: UseSseOptions<T>): SseSnapshot {
  const client = useHttp();
  const { path, schema, onEvent, enabled = true, heartbeatTimeoutMs, backoff } = options;
  const queryKey = options.query === undefined ? "" : JSON.stringify(options.query);

  const store = useMemo(() => {
    if (!enabled) return null;
    const query = queryKey === "" ? undefined : (JSON.parse(queryKey) as RequestOptions["query"]);
    return createSseStore<T>({
      source: client,
      path,
      schema,
      ...(query !== undefined ? { query } : {}),
      ...(heartbeatTimeoutMs !== undefined ? { heartbeatTimeoutMs } : {}),
      ...(backoff !== undefined ? { backoff } : {}),
    });
  }, [client, path, schema, enabled, queryKey, heartbeatTimeoutMs, backoff]);

  useEffect(() => {
    store?.setHandler(onEvent);
  }, [store, onEvent]);

  const active = store ?? idleStore;
  return useSyncExternalStore(active.subscribe, active.getSnapshot, active.getSnapshot);
}
