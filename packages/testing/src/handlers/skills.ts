import {
  getSkillsResponse,
  patchSkillsBySkillKeyBody,
  ProjectSkillSchema,
} from "@forge-qa/contracts/skills";
import { notFound } from "../failure";
import { defineRoutes, type Ctx } from "../kit";
import type { MockState } from "../state";
import { pageOf, param } from "./scope";

function skillRow(ctx: Ctx) {
  const row = ctx.state.store.skills.find((s) => s.skillKey === param(ctx, "skillKey") && s.projectId === ctx.projectId);
  if (row === undefined) throw notFound("skill not found");
  return row;
}

function publicSkill(row: ReturnType<typeof skillRow>) {
  return { skillKey: row.skillKey, version: row.version, enabled: row.enabled, origin: row.origin };
}

export function skillsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/skills",
      op: "getSkills",
      access: "project",
      list: true,
      schema: getSkillsResponse,
      handle(ctx) {
        const page = pageOf(ctx, ctx.state.store.skills);
        return { body: { ...page, items: page.items.map(publicSkill) } };
      },
    },
    {
      method: "patch",
      path: "/v1/skills/{skillKey}",
      op: "patchSkillsBySkillKey",
      access: "project",
      schema: ProjectSkillSchema,
      async handle(ctx) {
        const row = skillRow(ctx);
        const body = await ctx.input(patchSkillsBySkillKeyBody);
        if (body.enabled !== undefined) row.enabled = body.enabled;
        if (body.version !== undefined) row.version = body.version;
        return { body: publicSkill(row) };
      },
    },
    {
      method: "delete",
      path: "/v1/skills/{skillKey}",
      op: "deleteSkillsBySkillKey",
      access: "project",
      status: 204,
      handle(ctx) {
        const row = skillRow(ctx);
        ctx.state.store.skills.splice(ctx.state.store.skills.indexOf(row), 1);
        return { status: 204 };
      },
    },
  ]);
}
