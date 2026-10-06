import { getSkillsResponse } from "@forge-qa/contracts/skills";
import { collectItems } from "@forge-qa/platform/http";
import { useHttp } from "@forge-qa/platform/react";
import { useQuery } from "@tanstack/react-query";
import { z } from "zod";

const SkillsPage = getSkillsResponse.extend({ nextCursor: z.string().nullish() });

export type ProjectSkillRow = z.infer<typeof getSkillsResponse>["items"][number];

export const skillKeys = {
  all: (projectId: string) => [projectId, "skills"] as const,
  list: (projectId: string) => [...skillKeys.all(projectId), "list"] as const,
};

/** Skills of the project the HTTP client is scoped to. Idle until a project is selected. */
export function useSkills(projectId: string | null) {
  const http = useHttp();
  return useQuery({
    queryKey: skillKeys.list(projectId ?? ""),
    enabled: projectId !== null,
    queryFn: async ({ signal }) => {
      const result = await collectItems(http, "/v1/skills", SkillsPage, { signal });
      if (!result.ok) throw result.error;
      return result.value;
    },
  });
}

export function isSkillEnabled(skills: readonly ProjectSkillRow[] | undefined, skillKey: string): boolean {
  return skills?.some((skill) => skill.skillKey === skillKey && skill.enabled) ?? false;
}
