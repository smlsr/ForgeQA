import {
  createProjectBody,
  createProjectResponse,
  getProjectsByIdResponse,
  listProjectsResponse,
} from "@forge-qa/contracts/projects";
import { ApiFailure, notFound } from "../failure";
import { paginate } from "../pagination";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";
import { param } from "./scope";

export function projectsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/projects",
      op: "listProjects",
      access: "tenant",
      list: true,
      schema: listProjectsResponse,
      handle: (ctx) => ({
        body: paginate(
          ctx.url,
          ctx.state.store.projects.filter((project) => ctx.scopeIds.includes(project.id)),
        ),
      }),
    },
    {
      method: "post",
      path: "/v1/projects",
      op: "createProject",
      access: "admin",
      status: 201,
      schema: createProjectResponse,
      async handle(ctx) {
        const body = await ctx.input(createProjectBody);
        const tenantId = ctx.token?.tenantId ?? "";
        const { projects } = ctx.state.store;
        if (projects.some((project) => project.tenantId === tenantId && project.key === body.key)) {
          throw new ApiFailure(409, "conflict", `project key ${body.key} is already used`);
        }
        const project = { id: ctx.state.nextId("p"), tenantId, key: body.key, name: body.name, archived: false };
        projects.push(project);
        return { status: 201, body: project };
      },
    },
    {
      method: "get",
      path: "/v1/projects/{id}",
      op: "getProjectsById",
      access: "tenant",
      schema: getProjectsByIdResponse,
      handle(ctx) {
        const project = ctx.state.store.projects.find((p) => p.id === param(ctx, "id") && ctx.scopeIds.includes(p.id));
        if (project === undefined) throw notFound("project not found");
        return { body: project };
      },
    },
    {
      method: "post",
      path: "/v1/projects/{id}/archive",
      op: "postProjectsByIdArchive",
      access: "admin",
      handle(ctx) {
        const project = ctx.state.store.projects.find((p) => p.id === param(ctx, "id") && ctx.scopeIds.includes(p.id));
        if (project === undefined) throw notFound("project not found");
        project.archived = true;
        return { body: project };
      },
    },
  ]);
}
