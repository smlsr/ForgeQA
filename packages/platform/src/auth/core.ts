import { err, ok, type Result } from "../result";
import type { ApiError } from "../http";
import type {
  Auth,
  AuthOptions,
  AuthState,
  SignOutReason,
  StoredSession,
  TokenGrant,
} from "./types";

function toEpochMs(value: TokenGrant["expiresAt"]): number | null {
  if (value === undefined || value === null) return null;
  const ms = typeof value === "number" ? value : Date.parse(value);
  return Number.isFinite(ms) ? ms : null;
}

/**
 * Token lifecycle: restore, API-key sign-in, project selection, sign-out and 401 handling.
 * The token stays inside this closure; consumers read it through `getToken()`.
 */
export function createAuth(options: AuthOptions): Auth {
  const now = options.now ?? (() => Date.now());
  const listeners = new Set<() => void>();
  let token: string | null = null;
  let state: AuthState = { status: "loading", projectId: null, expiresAt: null };

  function setState(next: AuthState): void {
    if (next.status === state.status && next.projectId === state.projectId && next.expiresAt === state.expiresAt) {
      return;
    }
    state = next;
    for (const listener of [...listeners]) listener();
  }

  function isExpired(expiresAt: number | null): boolean {
    return expiresAt !== null && now() >= expiresAt;
  }

  async function persist(): Promise<void> {
    if (token === null) return;
    const session: StoredSession = { token, projectId: state.projectId, expiresAt: state.expiresAt };
    try {
      await options.storage.write(session);
    } catch {
      // Storage can be full or blocked; the in-memory session still works.
    }
  }

  async function readStored(): Promise<StoredSession | null> {
    try {
      return await options.storage.read();
    } catch {
      return null;
    }
  }

  async function signOut(reason: SignOutReason = "user"): Promise<void> {
    const wasActive = token !== null || state.status === "signed-in";
    token = null;
    setState({ status: "signed-out", projectId: null, expiresAt: null });
    if (!wasActive) return;
    try {
      await options.storage.clear();
    } catch {
      // Nothing more to do: the token is already gone from memory.
    }
    try {
      await options.onSignOut?.(reason);
    } catch {
      // A failing cache hook must not leave the session half signed in.
    }
  }

  async function setToken(grant: TokenGrant, projectId: string | null = null): Promise<void> {
    token = grant.token;
    setState({ status: "signed-in", projectId, expiresAt: toEpochMs(grant.expiresAt) });
    await persist();
  }

  return {
    getState: () => state,

    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },

    getToken() {
      if (token === null) return null;
      if (isExpired(state.expiresAt)) {
        void signOut("expired");
        return null;
      }
      return token;
    },

    getProjectId: () => state.projectId,

    async restore() {
      const stored = await readStored();
      if (stored === null || isExpired(stored.expiresAt)) {
        if (stored !== null) {
          try {
            await options.storage.clear();
          } catch {
            // Best effort.
          }
        }
        token = null;
        setState({ status: "signed-out", projectId: null, expiresAt: null });
        return;
      }
      token = stored.token;
      setState({ status: "signed-in", projectId: stored.projectId, expiresAt: stored.expiresAt });
    },

    async signInWithApiKey(apiKey, signal) {
      const exchange = options.exchangeApiKey;
      if (exchange === undefined) {
        return err(notConfigured());
      }
      let result: Result<TokenGrant, ApiError>;
      try {
        result = await exchange(apiKey, signal);
      } catch (thrown) {
        return err({
          kind: "Network",
          message: thrown instanceof Error ? thrown.message : "API-key exchange failed",
          method: "POST",
          path: "api-key-exchange",
        });
      }
      if (!result.ok) return result;
      await setToken(result.value);
      return ok(undefined);
    },

    setToken,

    async selectProject(projectId) {
      if (state.status !== "signed-in" || state.projectId === projectId) return;
      setState({ ...state, projectId });
      await persist();
      options.onProjectChange?.(projectId);
    },

    signOut,

    handleUnauthorized() {
      void signOut("unauthorized");
    },
  };
}

function notConfigured(): ApiError {
  return {
    kind: "BadRequest",
    message: "API-key sign-in is not configured",
    method: "POST",
    path: "api-key-exchange",
  };
}
