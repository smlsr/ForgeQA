import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { GENERATED_DIR, MANIFEST_FILE, type ManifestOperation } from "../scripts/gen.mjs";
import { isConsoleFacing, listOperations, loadSpec } from "../scripts/spec.mjs";
import { ErrorBodySchema } from "../src/errors";
import { PACKAGE_DIR } from "./helpers";

const manifest = JSON.parse(readFileSync(join(GENERATED_DIR, MANIFEST_FILE), "utf8")) as ManifestOperation[];
const { document } = loadSpec();
const operations = listOperations(document);
const consoleOperations = manifest.filter((operation) => isConsoleFacing(operation.path));

describe("path coverage", () => {
  it("AC-4 the manifest lists exactly the operations of the merged spec", () => {
    const key = (operation: { method: string; path: string }) => `${operation.method} ${operation.path}`;
    expect(manifest.map(key).sort()).toEqual(operations.map(key).sort());
    expect(consoleOperations.length).toBeGreaterThan(100);
  });

  it("AC-4 every console-facing operation exports at least one request or response schema", () => {
    const bare = consoleOperations.filter((operation) => operation.exports.length === 0);
    expect(bare.map((operation) => `${operation.method} ${operation.path}`)).toEqual([]);
  });

  it("AC-4 every console-facing path has a schema export on at least one of its operations", () => {
    const paths = new Set(consoleOperations.map((operation) => operation.path));
    for (const path of paths) {
      const exported = consoleOperations.filter((operation) => operation.path === path).some((o) => o.exports.length > 0);
      expect(exported, path).toBe(true);
    }
  });

  it("AC-4 every JSON success response and every JSON request body schema has its schema export", () => {
    const missing: string[] = [];
    for (const operation of consoleOperations) {
      const spec = document.paths[operation.path]?.[operation.method.toLowerCase()] as
        | { requestBody?: { content?: Record<string, { schema?: unknown }> }; responses: Record<string, unknown> }
        | undefined;
      if (spec === undefined) continue;
      if (spec.requestBody?.content?.["application/json"]?.schema !== undefined && !operation.exports.includes(`${operation.operationId}Body`)) {
        missing.push(`${operation.method} ${operation.path} body`);
      }
      if (!operation.nonJson && operation.successStatus !== null && !operation.exports.includes(`${operation.operationId}Response`)) {
        missing.push(`${operation.method} ${operation.path} response`);
      }
    }
    expect(missing).toEqual([]);
  });

  it("AC-4 every manifest export is a real export of its generated module", async () => {
    const modules = new Map<string, Record<string, unknown>>();
    for (const operation of manifest) {
      if (!modules.has(operation.resource)) {
        modules.set(operation.resource, (await import(`../src/generated/${operation.resource}.ts`)) as Record<string, unknown>);
      }
      for (const name of operation.exports) {
        expect(modules.get(operation.resource)?.[name], `${operation.resource}.${name}`).toBeDefined();
      }
    }
  });

  it("AC-4 every resource is importable through the package exports map", () => {
    const pkg = JSON.parse(readFileSync(join(PACKAGE_DIR, "package.json"), "utf8")) as { exports: Record<string, string> };
    for (const resource of new Set(manifest.map((operation) => operation.resource))) {
      const target = pkg.exports[`./${resource}`] ?? pkg.exports["./*"]?.replace("*", resource);
      expect(target, resource).toBeDefined();
      expect(existsSync(join(PACKAGE_DIR, target ?? "missing")), `${resource} -> ${target}`).toBe(true);
    }
    for (const subpath of ["./parse", "./errors", "./pagination", "./runs", "./projects", "./manual", "./skills", "./library"]) {
      expect(existsSync(join(PACKAGE_DIR, pkg.exports[subpath] ?? "missing")), subpath).toBe(true);
    }
  });

  it("AC-4 the hand-written error body matches components.schemas.Error in the merged spec", () => {
    const spec = document.components.schemas?.Error as { required: string[]; properties: Record<string, { type: string }> };
    expect(Object.keys(ErrorBodySchema.shape).sort()).toEqual(Object.keys(spec.properties).sort());
    expect([...spec.required].sort()).toEqual(Object.keys(ErrorBodySchema.shape).sort());
    expect(Object.values(spec.properties).every((property) => property.type === "string")).toBe(true);
  });
});
