import { EmptyState } from "@forge-qa/ui/patterns/empty-state";
import { ErrorState } from "@forge-qa/ui/patterns/error-state";
import { Forbidden } from "@forge-qa/ui/patterns/forbidden";
import { NotFoundInProject } from "@forge-qa/ui/patterns/not-found-in-project";
import { isApiError } from "../lib/api-error";

export interface ErrorViewProps {
  error: unknown;
  onRetry: () => void;
}

/**
 * The page state for a failed request: 403 Forbidden, a cross-project 404 as "not found in this project",
 * 401 as a sign-in prompt (the session has already ended and the shell is moving to the login route),
 * anything else as the API's own message with Retry. Pages render this instead of building their own.
 */
export function ErrorView({ error, onRetry }: ErrorViewProps) {
  const api = isApiError(error) ? error : undefined;
  if (api?.kind === "Unauthorized") {
    return (
      <EmptyState
        data-state="unauthorized"
        title="Sign in required"
        description="Your session ended. Sign in again to continue."
        action={<a href="/qa/login">Sign in</a>}
      />
    );
  }
  if (api?.kind === "Forbidden") {
    return <Forbidden title="Forbidden" description="Your role cannot do this." />;
  }
  if (api?.kind === "NotFound") {
    return (
      <NotFoundInProject
        title="Not found in this project"
        description="It is not in the selected project. It may belong to another project, or not exist."
      />
    );
  }
  return (
    <ErrorState
      title="Something went wrong"
      message={api?.message ?? "The page could not be shown."}
      {...(api?.code === undefined ? {} : { code: api.code })}
      retryLabel="Retry"
      onRetry={onRetry}
    />
  );
}
