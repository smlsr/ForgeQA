import { listProjectsResponse } from "@forge-qa/contracts/projects";
import { collectItems } from "@forge-qa/platform/http";
import { useHttp } from "@forge-qa/platform/react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

export type { Project } from "@forge-qa/contracts/projects";

const ProjectsPage = listProjectsResponse.extend({ nextCursor: z.string().nullish() });

/** The project list is tenant-wide, so its keys start with `tenant` and survive a project switch. */
export const projectKeys = {
  all: ["tenant", "projects"] as const,
  list: () => [...projectKeys.all, "list"] as const,
};

/** Projects the signed-in user may open. */
export function useProjects() {
  const http = useHttp();
  return useQuery({
    queryKey: projectKeys.list(),
    queryFn: async ({ signal }) => {
      const result = await collectItems(http, "/v1/projects", ProjectsPage, { signal });
      if (!result.ok) throw result.error;
      return result.value;
    },
  });
}
