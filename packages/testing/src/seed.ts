import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { z } from "zod";

const here = dirname(fileURLToPath(import.meta.url));

export const REPO_ROOT = resolve(here, "..", "..", "..");

/** Live seeds win; the frozen design baseline in the spec pack (read-only) covers files not seeded yet. */
const SEED_DIRS = [join(REPO_ROOT, "fixtures", "data"), join(REPO_ROOT, "FORGEQA", "spec", "fixtures")];

export const SeedTokenSchema = z.object({
  token: z.string(),
  tenantId: z.string(),
  subTenantId: z.string(),
  subject: z.string(),
  roles: z.array(z.string()),
  projectIds: z.array(z.string()),
  expired: z.boolean().optional(),
});

const TokensFileSchema = z.object({ tokens: z.array(SeedTokenSchema) });

export const SeedProjectSchema = z.object({
  id: z.string(),
  tenantId: z.string(),
  key: z.string(),
  name: z.string(),
  archived: z.boolean(),
});

export const SeedTenantSchema = z.object({ id: z.string(), name: z.string() });

const ProjectsFileSchema = z.object({
  tenants: z.array(SeedTenantSchema),
  projects: z.array(SeedProjectSchema),
});

export const IdorFixtureSchema = z.object({
  request: z.object({ method: z.string(), path: z.string(), authorization: z.string() }),
  expect: z.object({
    status: z.number(),
    body: z.object({ code: z.string(), message: z.string() }),
    mustNotContain: z.array(z.string()),
  }),
});

export type SeedToken = z.infer<typeof SeedTokenSchema>;
export type SeedProject = z.infer<typeof SeedProjectSchema>;
export type SeedTenant = z.infer<typeof SeedTenantSchema>;
export type IdorFixture = z.infer<typeof IdorFixtureSchema>;
export type Json = Record<string, unknown>;

export interface Seed {
  /** Directory that overrides the live and frozen seeds, file by file. */
  dir: string | undefined;
  tokens: SeedToken[];
  tenants: SeedTenant[];
  projects: SeedProject[];
  /** `run-pass.json` exactly as read. It is validated by the contract registry, not here. */
  runPass: Json;
  /** `run-fail-not-queued.json` exactly as read. */
  runFail: Json;
  idor: IdorFixture;
}

export interface SeedOptions {
  dir?: string;
}

/** Path of a seed file: the override directory, then fixtures/data, then the frozen pack copy. */
export function seedPath(file: string, dir?: string): string {
  const candidates = dir === undefined ? SEED_DIRS : [dir, ...SEED_DIRS];
  const found = candidates.map((base) => join(base, file)).find((path) => existsSync(path));
  if (found === undefined) throw new Error(`seed file ${file} not found in ${candidates.join(" or ")}`);
  return found;
}

export function readSeedJson(file: string, dir?: string): unknown {
  const path = seedPath(file, dir);
  try {
    return JSON.parse(readFileSync(path, "utf8")) as unknown;
  } catch (thrown) {
    const reason = thrown instanceof Error ? thrown.message : "unreadable";
    throw new Error(`seed file ${file} is not valid JSON: ${reason}`, { cause: thrown });
  }
}

function readStructured<S extends z.ZodType>(file: string, schema: S, dir?: string): z.output<S> {
  const parsed = schema.safeParse(readSeedJson(file, dir));
  if (parsed.success) return parsed.data;
  const issues = parsed.error.issues.map((issue) => `${issue.path.join(".") || "(root)"}: ${issue.message}`);
  throw new Error(`seed file ${file} does not match its shape: ${issues.join("; ")}`);
}

function readRecord(file: string, dir?: string): Json {
  const value = readSeedJson(file, dir);
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new Error(`seed file ${file} must hold a JSON object`);
  }
  return value as Json;
}

/** Reads the fixtures the ticket names: tokens, projects, run-pass, run-fail-not-queued and idor-run. */
export function loadSeed(options: SeedOptions = {}): Seed {
  const { dir } = options;
  const projects = readStructured("seed-projects.json", ProjectsFileSchema, dir);
  return {
    dir,
    tokens: readStructured("tokens.json", TokensFileSchema, dir).tokens,
    tenants: projects.tenants,
    projects: projects.projects,
    runPass: readRecord("run-pass.json", dir),
    runFail: readRecord("run-fail-not-queued.json", dir),
    idor: readStructured("idor-run.json", IdorFixtureSchema, dir),
  };
}
