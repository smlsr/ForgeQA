import { useRouter, type ErrorComponentProps } from "@tanstack/react-router";
import { useEffect } from "react";
import { ErrorView } from "./error-view";
import { reportError } from "./telemetry";

/** Router-level error boundary: a thrown API error becomes a page state, never a blank page. */
export function RootError({ error, reset }: ErrorComponentProps) {
  const router = useRouter();
  useEffect(() => {
    reportError(error);
  }, [error]);
  return (
    <ErrorView
      error={error}
      onRetry={() => {
        reset();
        void router.invalidate();
      }}
    />
  );
}
