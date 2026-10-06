import type { Seed, SeedProject, SeedTenant } from "../seed";

export function seedProjects(seed: Seed): SeedProject[] {
  return structuredClone(seed.projects);
}

export function seedTenants(seed: Seed): SeedTenant[] {
  return structuredClone(seed.tenants);
}

export function buildProject(overrides: Partial<SeedProject> = {}): SeedProject {
  return { id: "p-new", tenantId: "t1", key: "NEW", name: "New project", archived: false, ...overrides };
}

export function buildTenant(overrides: Partial<SeedTenant> = {}): SeedTenant {
  return { id: "t-new", name: "New tenant", ...overrides };
}
