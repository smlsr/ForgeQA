import { createRouter, type RouterHistory } from "@tanstack/react-router";
import { ComingSoon } from "./coming-soon";
import { RootError } from "./root-error";
import { routeTree } from "./routeTree.gen";
import type { RouterContext } from "./router-context";
import { trackPageView } from "./telemetry";

export interface AppRouterOptions {
  context: RouterContext;
  history?: RouterHistory;
}

export function createAppRouter({ context, history }: AppRouterOptions) {
  const router = createRouter({
    routeTree,
    context,
    ...(history === undefined ? {} : { history }),
    defaultPreload: "intent",
    defaultErrorComponent: RootError,
    defaultNotFoundComponent: ComingSoon,
  });
  router.subscribe("onResolved", () => {
    const leaf = router.state.matches.at(-1);
    if (leaf !== undefined) trackPageView(leaf.routeId);
  });
  return router;
}

export type AppRouter = ReturnType<typeof createAppRouter>;

declare module "@tanstack/react-router" {
  interface Register {
    router: AppRouter;
  }
}
