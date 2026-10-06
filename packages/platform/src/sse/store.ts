import { openSse, type SseConnection, type SseEvent, type SseOptions, type SseStatus } from "./connection";

export interface SseSnapshot {
  status: SseStatus;
  lastEventId: string | undefined;
}

export interface SseStore<T> {
  /** The connection opens with the first subscriber and closes with the last. */
  subscribe(listener: () => void): () => void;
  getSnapshot(): SseSnapshot;
  /** Replaces the event handler without reconnecting. */
  setHandler(handler: ((event: SseEvent<T>) => void) | undefined): void;
}

export const IDLE_SNAPSHOT: SseSnapshot = { status: "closed", lastEventId: undefined };

export interface SseStoreOptions<T> extends Omit<SseOptions<T>, "onEvent" | "onStatus"> {
  onEvent?: (event: SseEvent<T>) => void;
}

/** A subscribable view of one SSE connection, shaped for `useSyncExternalStore`. */
export function createSseStore<T>(options: SseStoreOptions<T>): SseStore<T> {
  const listeners = new Set<() => void>();
  let connection: SseConnection | undefined;
  let handler = options.onEvent;
  let snapshot: SseSnapshot = { status: "connecting", lastEventId: options.lastEventId };

  function update(next: Partial<SseSnapshot>): void {
    const merged = { ...snapshot, ...next };
    if (merged.status === snapshot.status && merged.lastEventId === snapshot.lastEventId) return;
    snapshot = merged;
    for (const listener of [...listeners]) listener();
  }

  function open(): void {
    connection = openSse<T>({
      ...options,
      ...(snapshot.lastEventId !== undefined ? { lastEventId: snapshot.lastEventId } : {}),
      onStatus: (status) => update({ status }),
      onEvent: (event) => {
        update({ lastEventId: event.id });
        handler?.(event);
      },
    });
  }

  return {
    subscribe(listener) {
      listeners.add(listener);
      if (connection === undefined) open();
      return () => {
        listeners.delete(listener);
        if (listeners.size === 0) {
          connection?.close();
          connection = undefined;
          snapshot = { ...snapshot, status: "connecting" };
        }
      };
    },
    getSnapshot: () => snapshot,
    setHandler(next) {
      handler = next;
    },
  };
}
