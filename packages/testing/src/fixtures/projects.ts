import type { Seed, SeedProject, SeedTenant } from "../seed";
import { at } from "./common";

/** A tenant as GET /v1/tenants returns it: the seed row plus its creation time. */
export type TenantRow = SeedTenant & { createdAt: string };

export function seedProjects(seed: Seed): SeedProject[] {
  return structuredClone(seed.projects);
}

export function seedTenants(seed: Seed): TenantRow[] {
  return structuredClone(seed.tenants).map((tenant) => ({ ...tenant, createdAt: at(0) }));
}

export function buildProject(overrides: Partial<SeedProject> = {}): SeedProject {
  return { id: "p-new", tenantId: "t1", key: "NEW", name: "New project", archived: false, ...overrides };
}

export function buildTenant(overrides: Partial<TenantRow> = {}): TenantRow {
  return { id: "t-new", name: "New tenant", createdAt: at(0), ...overrides };
}
