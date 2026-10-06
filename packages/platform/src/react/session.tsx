import { createContext, use, useSyncExternalStore, type ReactNode } from "react";
import type { Auth, AuthState } from "../auth";

const AuthContext = createContext<Auth | null>(null);

export function AuthProvider({ auth, children }: { auth: Auth; children: ReactNode }) {
  return <AuthContext value={auth}>{children}</AuthContext>;
}

export interface Session extends AuthState {
  signInWithApiKey: Auth["signInWithApiKey"];
  selectProject: Auth["selectProject"];
  signOut: () => Promise<void>;
}

/** Session state and actions. The token is never exposed to components. */
export function useSession(): Session {
  const auth = use(AuthContext);
  if (auth === null) throw new Error("useSession must be used inside AuthProvider");
  const state = useSyncExternalStore(auth.subscribe, auth.getState, auth.getState);
  return {
    ...state,
    signInWithApiKey: auth.signInWithApiKey,
    selectProject: auth.selectProject,
    signOut: () => auth.signOut("user"),
  };
}
