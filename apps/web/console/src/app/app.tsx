import { RouterProvider } from "@tanstack/react-router";
import type { ConsoleConfig } from "../lib/config";
import type { ConsoleSession } from "../lib/session";
import { AppProviders } from "./providers";
import { createAppRouter } from "./router";
import type { RouterHistory } from "@tanstack/react-router";

export interface CreateAppOptions {
  session: ConsoleSession;
  config: ConsoleConfig;
  history?: RouterHistory;
  portalContainer?: HTMLElement | ShadowRoot | null;
}

/**
 * The whole console: providers around the router. Restores the stored session first, so the first route
 * decision (login or shell) is made on a settled session instead of a flash of the wrong screen.
 */
export async function createApp({ session, config, history, portalContainer }: CreateAppOptions) {
  await session.auth.restore();
  const router = createAppRouter({ context: { auth: session.auth }, ...(history === undefined ? {} : { history }) });
  const element = (
    <AppProviders session={session} config={config} {...(portalContainer === undefined ? {} : { portalContainer })}>
      <RouterProvider router={router} />
    </AppProviders>
  );
  return { router, element };
}
