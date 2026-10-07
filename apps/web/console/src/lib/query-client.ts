import { QueryClient } from "@tanstack/react-query";
import { isClientRefusal } from "./api-error";

/** Query keys that outlive a project switch start with this scope (tenant-wide data such as the project list). */
export const TENANT_SCOPE = "tenant";

export function createQueryClient(): QueryClient {
  return new QueryClient({
    defaultOptions: {
      queries: {
        staleTime: 30_000,
        retry: (failureCount, error) => !isClientRefusal(error) && failureCount < 1,
      },
    },
  });
}

/**
 * A project switch drops every cache entry of another project and marks what is left stale, so no page can
 * show a row that belongs to the project the user just left. Entries of the new project are kept: the page
 * may already have started them.
 */
export async function resetForProjectSwitch(queryClient: QueryClient, projectId: string | null): Promise<void> {
  queryClient.removeQueries({
    predicate: (query) => query.queryKey[0] !== TENANT_SCOPE && query.queryKey[0] !== projectId,
  });
  await queryClient.invalidateQueries();
}
