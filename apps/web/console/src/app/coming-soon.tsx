import { EmptyState } from "@forge-qa/ui/patterns/empty-state";
import { useLocation } from "@tanstack/react-router";

/** Root not-found screen: a screen no ticket has built yet. The nav can list every route from day one. */
export function ComingSoon() {
  const pathname = useLocation({ select: (location) => location.pathname });
  return (
    <EmptyState
      data-state="coming-soon"
      title={`Coming soon · ${pathname}`}
      description="This screen is built by its own ticket and is not available yet."
    />
  );
}
