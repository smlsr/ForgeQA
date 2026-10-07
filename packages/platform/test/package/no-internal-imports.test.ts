import { existsSync, readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const root = fileURLToPath(new URL("../..", import.meta.url));

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

const manifest = JSON.parse(readFileSync(join(root, "package.json"), "utf8")) as {
  exports: Record<string, string>;
  dependencies?: Record<string, string>;
  peerDependencies?: Record<string, string>;
};

describe("package shape", () => {
  it("AC-5 platform depends on nothing internal: no @forge-qa import in src and no @forge-qa runtime dependency", () => {
    const offenders = walk(join(root, "src"))
      .filter((file) => /\.(ts|tsx)$/.test(file))
      .filter((file) => /(?:from|import\()\s*["']@forge-qa\//.test(readFileSync(file, "utf8")))
      .map((file) => relative(root, file));
    expect(offenders).toEqual([]);

    const runtime = { ...manifest.dependencies, ...manifest.peerDependencies };
    expect(Object.keys(runtime).filter((name) => name.startsWith("@forge-qa/"))).toEqual([]);
  });

  it("AC-5 relative imports never leave the package", () => {
    const escaping = walk(join(root, "src"))
      .filter((file) => /\.(ts|tsx)$/.test(file))
      .flatMap((file) => {
        const text = readFileSync(file, "utf8");
        return [...text.matchAll(/from\s+["'](\.[^"']*)["']/g)]
          .map((m) => m[1] as string)
          .filter((spec) => {
            const target = join(file, "..", spec);
            return relative(join(root, "src"), target).startsWith("..");
          })
          .map((spec) => `${relative(root, file)} -> ${spec}`);
      });
    expect(escaping).toEqual([]);
  });

  it("AC-5 every subpath export exists and the areas the ticket names are all exported", () => {
    expect(Object.keys(manifest.exports).sort()).toEqual(
      ["./auth", "./flags", "./http", "./react", "./result", "./sse", "./telemetry", "./utils"],
    );
    for (const target of Object.values(manifest.exports)) {
      expect(existsSync(join(root, target)), target).toBe(true);
    }
  });

  it("AC-5 modules other than react and telemetry load without React or OpenTelemetry", () => {
    const importsOf = (dir: string) =>
      walk(join(root, "src", dir))
        .filter((file) => /\.(ts|tsx)$/.test(file))
        .map((file) => readFileSync(file, "utf8"))
        .join("\n");
    for (const area of ["result", "utils", "http", "auth", "sse", "flags"]) {
      expect(importsOf(area), area).not.toMatch(/from\s+["'](react|react-dom|@opentelemetry\/)/);
    }
  });
});
