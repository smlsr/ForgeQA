import { describe, expect, it, vi } from "vitest";
import {
  createAuth,
  extensionStorageAdapter,
  webSessionAdapter,
  type ExtensionStorageArea,
  type SessionStorageAdapter,
  type StoredSession,
} from "../../src/auth";
import { createHttpClient } from "../../src/http";
import { err, ok } from "../../src/result";
import { fakeFetch, jsonResponse } from "../helpers";

class MemoryStorage {
  readonly map = new Map<string, string>();
  getItem = (key: string) => this.map.get(key) ?? null;
  setItem = (key: string, value: string) => void this.map.set(key, value);
  removeItem = (key: string) => void this.map.delete(key);
}

const SESSION: StoredSession = { token: "tok-t1-qa", projectId: "p-hos", expiresAt: null };

function setup(extra: Partial<Parameters<typeof createAuth>[0]> = {}) {
  const storage = new MemoryStorage();
  const adapter = webSessionAdapter({ storage });
  const onSignOut = vi.fn();
  const onProjectChange = vi.fn();
  const auth = createAuth({
    storage: adapter,
    onSignOut,
    onProjectChange,
    exchangeApiKey: (key) =>
      Promise.resolve(key === "good-key" ? ok({ token: "tok-from-key", expiresAt: 10_000 }) : err({ kind: "Unauthorized", message: "bad key", method: "POST", path: "/x" } as const)),
    now: () => 1000,
    ...extra,
  });
  return { auth, storage, adapter, onSignOut, onProjectChange };
}

describe("auth core", () => {
  it("starts loading and restores a stored session", async () => {
    const { auth, adapter } = setup();
    expect(auth.getState().status).toBe("loading");
    await adapter.write(SESSION);

    await auth.restore();

    expect(auth.getState()).toEqual({ status: "signed-in", projectId: "p-hos", expiresAt: null });
    expect(auth.getToken()).toBe("tok-t1-qa");
    expect(auth.getProjectId()).toBe("p-hos");
  });

  it("restores to signed-out when nothing is stored or the session expired", async () => {
    const empty = setup();
    await empty.auth.restore();
    expect(empty.auth.getState().status).toBe("signed-out");
    expect(empty.auth.getToken()).toBeNull();

    const expired = setup();
    await expired.adapter.write({ ...SESSION, expiresAt: 500 });
    await expired.auth.restore();
    expect(expired.auth.getState().status).toBe("signed-out");
    expect(await expired.adapter.read()).toBeNull();
  });

  it("signs in with an API key, persists the session and keeps the token out of the state", async () => {
    const { auth, storage } = setup();
    const result = await auth.signInWithApiKey("good-key");

    expect(result).toEqual(ok(undefined));
    expect(auth.getToken()).toBe("tok-from-key");
    expect(auth.getState()).toEqual({ status: "signed-in", projectId: null, expiresAt: 10_000 });
    expect(JSON.stringify(auth.getState())).not.toContain("tok-from-key");
    expect(JSON.parse(storage.map.get("forge-qa.session")!)).toMatchObject({ token: "tok-from-key" });
  });

  it("returns the exchange error and stays signed out for a bad API key", async () => {
    const { auth } = setup();
    await auth.restore();
    const result = await auth.signInWithApiKey("nope");
    expect(result.ok === false && result.error.kind).toBe("Unauthorized");
    expect(auth.getState().status).toBe("signed-out");
  });

  it("reports an error when API-key sign-in is not configured or the exchange throws", async () => {
    const unconfigured = createAuth({ storage: webSessionAdapter({ storage: null }) });
    const a = await unconfigured.signInWithApiKey("k");
    expect(a.ok === false && a.error.kind).toBe("BadRequest");

    const { auth } = setup({
      exchangeApiKey: () => {
        throw new Error("offline");
      },
    });
    const b = await auth.signInWithApiKey("k");
    expect(b.ok === false && b.error.kind).toBe("Network");
  });

  it("signOut clears memory and storage and runs the cache hook once, even when called twice", async () => {
    const { auth, storage, onSignOut } = setup();
    await auth.setToken({ token: "t" }, "p-hos");

    await Promise.all([auth.signOut(), auth.signOut()]);

    expect(auth.getToken()).toBeNull();
    expect(auth.getState()).toEqual({ status: "signed-out", projectId: null, expiresAt: null });
    expect(storage.map.size).toBe(0);
    expect(onSignOut).toHaveBeenCalledTimes(1);
    expect(onSignOut).toHaveBeenCalledWith("user");
  });

  it("a failing sign-out hook cannot keep the session alive", async () => {
    const { auth } = setup({
      onSignOut: () => {
        throw new Error("cache clear failed");
      },
    });
    await auth.setToken({ token: "t" });
    await auth.signOut();
    expect(auth.getState().status).toBe("signed-out");
  });

  it("handleUnauthorized drops the session at once and wired to the client it fires once per 401", async () => {
    const { auth, onSignOut } = setup();
    await auth.setToken({ token: "stale" }, "p-hos");
    const net = fakeFetch(() => jsonResponse({ code: "unauthorized", message: "expired" }, 401));
    const client = createHttpClient({
      fetch: net.fetch,
      baseUrl: "https://qa.test",
      getToken: () => auth.getToken(),
      onUnauthorized: () => auth.handleUnauthorized(),
    });

    const first = await client.get("/v1/runs/r1", { parse: (v: unknown) => v });
    const second = await client.get("/v1/runs/r1", { parse: (v: unknown) => v });

    expect(first.ok === false && first.error.kind).toBe("Unauthorized");
    expect(second.ok === false && second.error.kind).toBe("Unauthorized");
    expect(auth.getState().status).toBe("signed-out");
    expect(net.calls[1]!.headers.has("Authorization")).toBe(false);
    await Promise.resolve();
    expect(onSignOut).toHaveBeenCalledTimes(1);
    expect(onSignOut).toHaveBeenCalledWith("unauthorized");
  });

  it("treats an expired token as signed out on the next read", async () => {
    let now = 1000;
    const { auth, onSignOut } = setup({ now: () => now });
    await auth.setToken({ token: "t", expiresAt: 2000 });
    expect(auth.getToken()).toBe("t");
    now = 2000;
    expect(auth.getToken()).toBeNull();
    expect(auth.getState().status).toBe("signed-out");
    await Promise.resolve();
    expect(onSignOut).toHaveBeenCalledWith("expired");
  });

  it("selectProject persists the choice, notifies subscribers and calls the switch hook", async () => {
    const { auth, adapter, onProjectChange } = setup();
    await auth.setToken({ token: "t" }, "p-hos");
    const listener = vi.fn();
    const unsubscribe = auth.subscribe(listener);

    await auth.selectProject("p-loom");
    await auth.selectProject("p-loom");

    expect(auth.getProjectId()).toBe("p-loom");
    expect((await adapter.read())?.projectId).toBe("p-loom");
    expect(onProjectChange).toHaveBeenCalledTimes(1);
    expect(onProjectChange).toHaveBeenCalledWith("p-loom");
    expect(listener).toHaveBeenCalledTimes(1);

    unsubscribe();
    await auth.selectProject("p-hos");
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it("selectProject does nothing while signed out", async () => {
    const { auth, onProjectChange } = setup();
    await auth.restore();
    await auth.selectProject("p-hos");
    expect(auth.getProjectId()).toBeNull();
    expect(onProjectChange).not.toHaveBeenCalled();
  });

  it("keeps working when storage rejects reads and writes", async () => {
    const broken: SessionStorageAdapter = {
      read: () => Promise.reject(new Error("blocked")),
      write: () => Promise.reject(new Error("full")),
      clear: () => Promise.reject(new Error("blocked")),
    };
    const auth = createAuth({ storage: broken });
    await auth.restore();
    expect(auth.getState().status).toBe("signed-out");
    await auth.setToken({ token: "t" });
    expect(auth.getToken()).toBe("t");
    await auth.signOut();
    expect(auth.getToken()).toBeNull();
  });
});

describe("auth adapters", () => {
  it("webSessionAdapter mirrors memory into sessionStorage so a new adapter can resume", async () => {
    const storage = new MemoryStorage();
    const first = webSessionAdapter({ storage });
    await first.write(SESSION);
    expect(JSON.parse(storage.map.get("forge-qa.session")!)).toEqual(SESSION);

    const reloaded = webSessionAdapter({ storage });
    expect(await reloaded.read()).toEqual(SESSION);

    await reloaded.clear();
    expect(storage.map.size).toBe(0);
    expect(await reloaded.read()).toBeNull();
  });

  it("webSessionAdapter drops a corrupt stored value", async () => {
    const storage = new MemoryStorage();
    storage.setItem("forge-qa.session", "{not json");
    expect(await webSessionAdapter({ storage }).read()).toBeNull();
    expect(storage.map.size).toBe(0);

    storage.setItem("forge-qa.session", JSON.stringify({ token: 5 }));
    expect(await webSessionAdapter({ storage }).read()).toBeNull();
    expect(storage.map.size).toBe(0);
  });

  it("webSessionAdapter falls back to memory when storage is unavailable or throws", async () => {
    const memoryOnly = webSessionAdapter({ storage: null });
    await memoryOnly.write(SESSION);
    expect(await memoryOnly.read()).toEqual(SESSION);

    const throwing = webSessionAdapter({
      storage: {
        getItem: () => {
          throw new Error("denied");
        },
        setItem: () => {
          throw new Error("denied");
        },
        removeItem: () => {
          throw new Error("denied");
        },
      },
    });
    await throwing.write(SESSION);
    expect(await throwing.read()).toEqual(SESSION);
    await throwing.clear();
    expect(await throwing.read()).toBeNull();
  });

  it("extensionStorageAdapter speaks the same contract over an extension storage area", async () => {
    const data: Record<string, unknown> = {};
    const area: ExtensionStorageArea = {
      get: (key) => Promise.resolve(key in data ? { [key]: data[key] } : {}),
      set: (items) => {
        Object.assign(data, items);
        return Promise.resolve();
      },
      remove: (key) => {
        delete data[key];
        return Promise.resolve();
      },
    };
    const adapter = extensionStorageAdapter(area);
    expect(await adapter.read()).toBeNull();
    await adapter.write(SESSION);
    expect(await adapter.read()).toEqual(SESSION);
    await adapter.clear();
    expect(await adapter.read()).toBeNull();
  });
});
