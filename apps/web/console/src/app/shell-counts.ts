import { useHttp } from "@forge-qa/platform/react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

/**
 * Counters in the header and nav. GET /v1/dashboard is untyped in OpenAPI until U-002 defines it, so this
 * reads only the two numbers the shell shows and ignores the rest. A failure shows no badge.
 * U-017 owns src/api/dashboard.ts; the dashboard screen reads the full body from there.
 */
const ShellCountsSchema = z.object({
  approvalsPending: z.number().int().nonnegative().optional(),
  manualPending: z.number().int().nonnegative().optional(),
});

export type ShellCountsBody = z.infer<typeof ShellCountsSchema>;

export const shellCountKeys = {
  list: (projectId: string) => [projectId, "dashboard", "shell-counts"] as const,
};

export function useShellCounts(projectId: string | null) {
  const http = useHttp();
  return useQuery({
    queryKey: shellCountKeys.list(projectId ?? ""),
    enabled: projectId !== null,
    retry: false,
    queryFn: async ({ signal }) => {
      const result = await http.get("/v1/dashboard", ShellCountsSchema, { signal });
      if (!result.ok) throw result.error;
      return result.value;
    },
  });
}
