import { z } from "zod";
import { buildTenant } from "../fixtures/projects";
import { ApiFailure, forbidden } from "../failure";
import { paginate } from "../pagination";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";

const NewTenantBody = z.object({ name: z.string().min(1) });

export function tenantsHandlers(state: MockState) {
  return defineRoutes(state, [
    {
      method: "get",
      path: "/v1/tenants",
      op: "getTenants",
      access: "admin",
      list: true,
      handle: (ctx) => ({
        body: paginate(
          ctx.url,
          ctx.state.store.tenants.filter((tenant) => ctx.token?.roles.includes("platform_admin") === true || tenant.id === ctx.token?.tenantId),
        ),
      }),
    },
    {
      method: "post",
      path: "/v1/tenants",
      op: "postTenants",
      access: "admin",
      status: 201,
      async handle(ctx) {
        if (ctx.token?.roles.includes("platform_admin") !== true) throw forbidden("platform_admin only");
        const { name } = await ctx.input(NewTenantBody);
        if (ctx.state.store.tenants.some((tenant) => tenant.name === name)) {
          throw new ApiFailure(409, "conflict", `tenant ${name} already exists`);
        }
        const tenant = buildTenant({ id: ctx.state.nextId("t"), name });
        ctx.state.store.tenants.push(tenant);
        return { status: 201, body: tenant };
      },
    },
  ]);
}
