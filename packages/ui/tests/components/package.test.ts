import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { createCatalog } from "../../src/fixtures/catalog";

const root = resolve(import.meta.dirname, "../..");
const src = join(root, "src");
const manifest = JSON.parse(readFileSync(join(root, "package.json"), "utf8")) as {
  exports: Record<string, string>;
  dependencies: Record<string, string>;
  peerDependencies: Record<string, string>;
};

function walk(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? walk(path) : [path];
  });
}

const sources = walk(src).filter((file) => /\.(ts|tsx)$/.test(file));
const rel = (file: string) => file.slice(src.length + 1);
const modules = (dir: string) => readdirSync(join(src, dir)).filter((name) => name.endsWith(".tsx")).map((name) => name.replace(/\.tsx$/, ""));

const REQUIRED_PRIMITIVES = [
  "button", "input", "select", "checkbox", "radio", "switch", "dialog", "drawer", "popover", "tooltip",
  "menu", "tabs", "toast", "badge", "card", "table", "skeleton", "separator", "scroll-area",
];
const REQUIRED_PATTERNS = [
  "app-shell", "side-nav", "project-switcher", "page-header", "data-table", "status-chip", "stage-timeline", "ac-matrix",
  "evidence-viewer", "json-view", "markdown", "code-editor", "diff-editor", "chart", "cost-bar", "countdown",
  "empty-state", "error-state", "forbidden", "loading",
];

describe("package surface", () => {
  it("every primitive named by the ticket exists", () => {
    expect(modules("primitives")).toEqual(expect.arrayContaining(REQUIRED_PRIMITIVES));
  });

  it("every pattern named by the ticket exists", () => {
    expect(modules("patterns")).toEqual(expect.arrayContaining(REQUIRED_PATTERNS));
  });

  it("the ticket's form bindings exist: text, select, multi, yaml, secret write-only", () => {
    expect(modules("forms")).toEqual(expect.arrayContaining(["text-field", "select-field", "multi-field", "yaml-field", "secret-field"]));
  });

  it("every subpath export points at a file that exists, with no barrel", () => {
    for (const [subpath, target] of Object.entries(manifest.exports)) {
      if (subpath.includes("*")) {
        const dir = target.replace(/^\.\/src\//, "").replace(/\/\*\.tsx$/, "");
        expect(modules(dir).length, subpath).toBeGreaterThan(0);
      } else {
        expect(() => statSync(join(root, target)), `${subpath} -> ${target}`).not.toThrow();
      }
    }
    expect(Object.keys(manifest.exports)).not.toContain(".");
    expect(sources.filter((file) => /\/index\.tsx?$/.test(file))).toEqual([]);
    for (const file of sources.filter((name) => !name.endsWith(".d.ts"))) expect(readFileSync(file, "utf8"), rel(file)).not.toMatch(/export \* from/);
  });

  it("every primitive and pattern module has a gallery fixture", () => {
    const covered = new Set(createCatalog().map((entry) => entry.module));
    const exempt = new Set(["portal-container", "field"]);
    const missing = [...modules("primitives"), ...modules("patterns"), ...modules("forms")]
      .filter((name) => !exempt.has(name) && !name.endsWith("-field") && name !== "validators")
      .filter((name) => !covered.has(name));
    expect(missing).toEqual([]);
    expect(covered.has("form-fields")).toBe(true);
  });

  it("vendored primitives carry the upstream shadcn version header", () => {
    for (const name of modules("primitives").filter((module) => module !== "portal-container")) {
      expect(readFileSync(join(src, "primitives", `${name}.tsx`), "utf8"), name).toMatch(/Vendored from shadcn\/ui \d+\.\d+\.\d+/);
    }
  });

  it("AC-5 src imports only declared third-party packages, relative files and @forge-qa/platform", () => {
    const declared = new Set([...Object.keys(manifest.dependencies), ...Object.keys(manifest.peerDependencies)]);
    const offenders: string[] = [];
    for (const file of sources) {
      const text = readFileSync(file, "utf8");
      for (const match of text.matchAll(/(?:from|import)\s*\(?\s*["']([^"']+)["']/g)) {
        const specifier = match[1] as string;
        if (specifier.startsWith(".")) continue;
        const bare = specifier.startsWith("@") ? specifier.split("/").slice(0, 2).join("/") : specifier.split("/")[0]!;
        if (bare.startsWith("@forge-qa/") && bare !== "@forge-qa/platform") offenders.push(`${rel(file)} imports ${specifier}`);
        else if (!bare.startsWith("@forge-qa/") && !declared.has(bare)) offenders.push(`${rel(file)} imports undeclared ${specifier}`);
      }
    }
    expect(offenders).toEqual([]);
  });

  it("AC-5 the manifest depends on no internal package other than @forge-qa/platform", () => {
    const internal = [...Object.keys(manifest.dependencies), ...Object.keys(manifest.peerDependencies)].filter((name) => name.startsWith("@forge-qa/"));
    expect(internal.filter((name) => name !== "@forge-qa/platform")).toEqual([]);
  });
});
