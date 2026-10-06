export interface SseEvent {
  /** Monotonic per stream; a reconnect sends the last one it saw as `Last-Event-ID`. */
  id: number;
  /** Bus type, for example `com.forgeqa.stage.completed`. */
  event: string;
  data: unknown;
}

export interface SseOptions {
  /** Value of the `Last-Event-ID` request header: only later events are sent. */
  lastEventId?: string | null;
  /** Keep the stream open after the last event (a run that is still going) and send heartbeats. */
  keepOpen?: boolean;
  heartbeatMs?: number;
  /** Closes a kept-open stream when the request is aborted. */
  signal?: AbortSignal;
}

const encoder = new TextEncoder();

export function formatSseEvent(event: SseEvent): string {
  return `id: ${event.id}\nevent: ${event.event}\ndata: ${JSON.stringify(event.data)}\n\n`;
}

/** Events newer than `lastEventId`; an id that is not a number replays everything. */
export function eventsAfter(events: readonly SseEvent[], lastEventId: string | null | undefined): SseEvent[] {
  const last = lastEventId === null || lastEventId === undefined || lastEventId === "" ? Number.NaN : Number(lastEventId);
  return Number.isNaN(last) ? [...events] : events.filter((event) => event.id > last);
}

/** A `text/event-stream` response for a run: replays events, then ends or holds open with heartbeats. */
export function sseResponse(events: readonly SseEvent[], options: SseOptions = {}): Response {
  const pending = eventsAfter(events, options.lastEventId);
  const heartbeatMs = options.heartbeatMs ?? 15_000;
  let timer: ReturnType<typeof setInterval> | undefined;
  let closed = false;

  const stream = new ReadableStream<Uint8Array>({
    start(controller) {
      for (const event of pending) controller.enqueue(encoder.encode(formatSseEvent(event)));
      if (options.keepOpen !== true) {
        controller.close();
        return;
      }
      timer = setInterval(() => {
        controller.enqueue(encoder.encode(": heartbeat\n\n"));
      }, heartbeatMs);
      timer.unref();
      options.signal?.addEventListener(
        "abort",
        () => {
          clearInterval(timer);
          if (!closed) controller.close();
          closed = true;
        },
        { once: true },
      );
    },
    cancel() {
      closed = true;
      clearInterval(timer);
    },
  });

  return new Response(stream, {
    status: 200,
    headers: { "Content-Type": "text/event-stream", "Cache-Control": "no-cache", Connection: "keep-alive" },
  });
}
