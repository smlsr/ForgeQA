import { createRootRouteWithContext, Outlet, redirect } from "@tanstack/react-router";
import { ComingSoon } from "../app/coming-soon";
import type { RouterContext } from "../app/router-context";

export const Route = createRootRouteWithContext<RouterContext>()({
  beforeLoad: ({ location }) => {
    if (location.pathname === "/") throw redirect({ to: "/qa", replace: true });
  },
  component: Outlet,
  notFoundComponent: ComingSoon,
});
