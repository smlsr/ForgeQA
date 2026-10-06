import { createFileRoute, redirect } from "@tanstack/react-router";
import { ComingSoon } from "../app/coming-soon";
import { ConsoleLayout } from "../app/shell";

export const Route = createFileRoute("/qa")({
  beforeLoad: ({ context, location }) => {
    if (context.auth.getState().status !== "signed-in") {
      throw redirect({ to: "/qa/login", search: { redirect: location.href }, replace: true });
    }
  },
  component: ConsoleLayout,
  notFoundComponent: ComingSoon,
});
