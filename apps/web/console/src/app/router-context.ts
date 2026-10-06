import type { Auth } from "@forge-qa/platform/auth";

/** What route `beforeLoad` hooks may read. Server data stays in the QueryClient, not here. */
export interface RouterContext {
  auth: Auth;
}
