import type { MaybePromise } from "../http";
import type { SessionStorageAdapter, StoredSession } from "./types";

const DEFAULT_KEY = "forge-qa.session";

export function isStoredSession(value: unknown): value is StoredSession {
  if (typeof value !== "object" || value === null) return false;
  const v = value as Record<string, unknown>;
  return (
    typeof v.token === "string" &&
    v.token.length > 0 &&
    (v.projectId === null || typeof v.projectId === "string") &&
    (v.expiresAt === null || typeof v.expiresAt === "number")
  );
}

type WebStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

function defaultWebStorage(): WebStorage | null {
  try {
    return globalThis.sessionStorage ?? null;
  } catch {
    // Access to sessionStorage throws when storage is blocked.
    return null;
  }
}

export interface WebSessionAdapterOptions {
  /** Defaults to `globalThis.sessionStorage`; `null` keeps the session in memory only. */
  storage?: WebStorage | null;
  key?: string;
}

/** Memory first, mirrored to sessionStorage so a reload keeps the session and closing the tab drops it. */
export function webSessionAdapter(options: WebSessionAdapterOptions = {}): SessionStorageAdapter {
  const storage = options.storage === undefined ? defaultWebStorage() : options.storage;
  const key = options.key ?? DEFAULT_KEY;
  let memory: StoredSession | null = null;

  return {
    read() {
      if (memory !== null) return memory;
      if (storage === null) return null;
      try {
        const raw = storage.getItem(key);
        if (raw === null) return null;
        const parsed: unknown = JSON.parse(raw);
        if (isStoredSession(parsed)) {
          memory = parsed;
          return memory;
        }
        storage.removeItem(key);
      } catch {
        try {
          storage.removeItem(key);
        } catch {
          // Blocked storage: nothing to clean.
        }
      }
      return null;
    },
    write(session) {
      memory = session;
      try {
        storage?.setItem(key, JSON.stringify(session));
      } catch {
        // Quota or blocked storage: the in-memory copy still serves this tab.
      }
    },
    clear() {
      memory = null;
      try {
        storage?.removeItem(key);
      } catch {
        // Blocked storage: nothing to clean.
      }
    },
  };
}

/** The subset of `chrome.storage.*` the extension adapter needs. */
export interface ExtensionStorageArea {
  get(key: string): Promise<Record<string, unknown>>;
  set(items: Record<string, unknown>): Promise<void>;
  remove(key: string): Promise<void>;
}

export interface ExtensionStorageAdapterOptions {
  key?: string;
}

/** Stub for a future browser extension: same contract, storage area supplied by the extension worker. */
export function extensionStorageAdapter(
  area: ExtensionStorageArea,
  options: ExtensionStorageAdapterOptions = {},
): SessionStorageAdapter {
  const key = options.key ?? DEFAULT_KEY;
  return {
    async read() {
      const items = await area.get(key);
      const value = items[key];
      return isStoredSession(value) ? value : null;
    },
    write: (session): MaybePromise<void> => area.set({ [key]: session }),
    clear: (): MaybePromise<void> => area.remove(key),
  };
}
