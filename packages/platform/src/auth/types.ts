import type { ApiError, MaybePromise } from "../http";
import type { Result } from "../result";

export interface StoredSession {
  token: string;
  projectId: string | null;
  /** Epoch milliseconds, or null when the token does not expire. */
  expiresAt: number | null;
}

/** Where a session survives between calls. Web keeps it in memory + sessionStorage; an extension would use its storage area. */
export interface SessionStorageAdapter {
  read(): MaybePromise<StoredSession | null>;
  write(session: StoredSession): MaybePromise<void>;
  clear(): MaybePromise<void>;
}

export type AuthStatus = "loading" | "signed-out" | "signed-in";

/** Public session state. The token itself never appears here. */
export interface AuthState {
  status: AuthStatus;
  projectId: string | null;
  expiresAt: number | null;
}

export interface TokenGrant {
  token: string;
  /** Epoch milliseconds or an ISO 8601 string. */
  expiresAt?: number | string | null;
}

export type SignOutReason = "user" | "unauthorized" | "expired";

export interface AuthOptions {
  storage: SessionStorageAdapter;
  /** Trades an API key for a bearer token. The endpoint lives with the caller, not here. */
  exchangeApiKey?: (apiKey: string, signal?: AbortSignal) => Promise<Result<TokenGrant, ApiError>>;
  /** Clears every cache that belongs to the user (TanStack Query, stores). Runs on each sign-out. */
  onSignOut?: (reason: SignOutReason) => MaybePromise<void>;
  /** Runs when the selected project changes while signed in. */
  onProjectChange?: (projectId: string | null) => void;
  now?: () => number;
}

export interface Auth {
  getState(): AuthState;
  subscribe(listener: () => void): () => void;
  /** Token provider for the HTTP client. Null when signed out or expired. */
  getToken(): string | null;
  getProjectId(): string | null;
  /** Loads a stored session. Expired sessions are dropped. */
  restore(): Promise<void>;
  signInWithApiKey(apiKey: string, signal?: AbortSignal): Promise<Result<void, ApiError>>;
  /** Signs in with a token obtained elsewhere. */
  setToken(grant: TokenGrant, projectId?: string | null): Promise<void>;
  selectProject(projectId: string | null): Promise<void>;
  signOut(reason?: SignOutReason): Promise<void>;
  /** For `createHttpClient({ onUnauthorized })`: drops the session without waiting. */
  handleUnauthorized(): void;
}
