import { AuthProvider, HttpClientProvider } from "@forge-qa/platform/react";
import { PortalContainerProvider } from "@forge-qa/ui/portal";
import { QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { ConsoleConfig } from "../lib/config";
import type { ConsoleSession } from "../lib/session";
import { ConsoleEnvironmentContext } from "./session-context";
import { ThemeProvider } from "./theme";

export interface AppProvidersProps {
  session: ConsoleSession;
  config: ConsoleConfig;
  /** Where dialogs, menus and toasts mount. `null` is document.body; the Forge mount passes its shadow root. */
  portalContainer?: HTMLElement | ShadowRoot | null;
  children: ReactNode;
}

export function AppProviders({ session, config, portalContainer = null, children }: AppProvidersProps) {
  return (
    <ThemeProvider>
      <PortalContainerProvider container={portalContainer}>
        <HttpClientProvider client={session.http}>
          <AuthProvider auth={session.auth}>
            <QueryClientProvider client={session.queryClient}>
              <ConsoleEnvironmentContext value={{ session, config }}>{children}</ConsoleEnvironmentContext>
            </QueryClientProvider>
          </AuthProvider>
        </HttpClientProvider>
      </PortalContainerProvider>
    </ThemeProvider>
  );
}
