export interface RawSseMessage {
  /** Value of `event:`; "message" when the field is absent. */
  type: string;
  data: string;
  /** Last event id after this message was dispatched. */
  id: string | undefined;
}

export interface SseParserCallbacks {
  onMessage(message: RawSseMessage): void;
  /** Server asked for a reconnect delay with `retry:` (milliseconds). */
  onRetry?(ms: number): void;
}

/** Incremental text/event-stream parser (WHATWG HTML section 9.2). Feed it decoded text in any chunking. */
export function createSseParser(callbacks: SseParserCallbacks): { push(text: string): void } {
  let buffer = "";
  let started = false;
  let data: string[] = [];
  let type = "";
  let lastId: string | undefined;

  function dispatch(): void {
    if (data.length > 0) {
      callbacks.onMessage({ type: type === "" ? "message" : type, data: data.join("\n"), id: lastId });
    }
    data = [];
    type = "";
  }

  function processLine(line: string): void {
    if (line === "") {
      dispatch();
      return;
    }
    if (line.startsWith(":")) return;
    const colon = line.indexOf(":");
    const field = colon === -1 ? line : line.slice(0, colon);
    let value = colon === -1 ? "" : line.slice(colon + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    if (field === "data") data.push(value);
    else if (field === "event") type = value;
    else if (field === "id") {
      if (!value.includes("\0")) lastId = value;
    } else if (field === "retry" && /^\d+$/.test(value)) callbacks.onRetry?.(Number(value));
  }

  return {
    push(text) {
      buffer += text;
      if (!started && buffer.length > 0) {
        started = true;
        if (buffer.startsWith("\uFEFF")) buffer = buffer.slice(1);
      }
      for (;;) {
        const match = /\r\n|\n|\r/.exec(buffer);
        if (match === null) return;
        // A trailing "\r" may be the first half of "\r\n"; wait for the next chunk.
        if (match[0] === "\r" && match.index === buffer.length - 1) return;
        const line = buffer.slice(0, match.index);
        buffer = buffer.slice(match.index + match[0].length);
        processLine(line);
      }
    },
  };
}
