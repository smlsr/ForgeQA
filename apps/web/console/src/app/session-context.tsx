import { createContext, use } from "react";
import type { ConsoleConfig } from "../lib/config";
import type { ConsoleSession } from "../lib/session";

export interface ConsoleEnvironment {
  session: ConsoleSession;
  config: ConsoleConfig;
}

export const ConsoleEnvironmentContext = createContext<ConsoleEnvironment | null>(null);

/** The session and the config, for screens that sign in. Everything else reads `useSession()` and `useHttp()`. */
export function useConsoleEnvironment(): ConsoleEnvironment {
  const value = use(ConsoleEnvironmentContext);
  if (value === null) throw new Error("useConsoleEnvironment must be used inside AppProviders");
  return value;
}
