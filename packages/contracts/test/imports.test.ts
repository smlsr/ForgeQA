import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";
import {
  contractsImportRestrictions,
  GENERATOR_IMPORT_MESSAGE,
  PLATFORM_IMPORT_MESSAGE,
} from "../eslint.restrictions.mjs";
import { PACKAGE_DIR } from "./helpers";

const eslint = new ESLint({
  cwd: PACKAGE_DIR,
  overrideConfigFile: true,
  overrideConfig: [
    { files: ["**/*.{ts,mjs}"], languageOptions: { parser: tseslint.parser } },
    ...contractsImportRestrictions,
  ],
});

async function lint(filePath: string, code: string): Promise<string[]> {
  const [result] = await eslint.lintText(code, { filePath });
  return (result?.messages ?? []).map((message) => message.message);
}

function expectRestricted(messages: string[], message: string, label?: string): void {
  expect(messages, label).toHaveLength(1);
  expect(messages[0], label).toContain(message);
}

function sourceFiles(dir: string): string[] {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return sourceFiles(path);
    return path.endsWith(".ts") ? [path] : [];
  });
}

describe("package imports", () => {
  it("AC-4 lint accepts @forge-qa/platform/result and /utils", async () => {
    const code = 'import { ok } from "@forge-qa/platform/result";\nimport { x } from "@forge-qa/platform/utils";\nexport const a = [ok, x];\n';
    expect(await lint("src/ok.ts", code)).toEqual([]);
  });

  it("AC-4 lint rejects every other @forge-qa import, including other platform subpaths", async () => {
    for (const source of [
      "@forge-qa/platform/http",
      "@forge-qa/platform/react",
      "@forge-qa/platform",
      "@forge-qa/ui/primitives",
      "@forge-qa/testing",
      "@forge-qa/console",
    ]) {
      const messages = await lint("src/leak.ts", `import { x } from "${source}";\nexport const a = x;\n`);
      expectRestricted(messages, PLATFORM_IMPORT_MESSAGE, source);
    }
  });

  it("AC-4 lint also covers tests and scripts, but lets scripts use the generator", async () => {
    expectRestricted(await lint("test/leak.test.ts", 'import { x } from "@forge-qa/ui/primitives";\nexport const a = x;\n'), PLATFORM_IMPORT_MESSAGE);
    expectRestricted(await lint("scripts/leak.mjs", 'import { x } from "@forge-qa/testing";\nexport const a = x;\n'), PLATFORM_IMPORT_MESSAGE);
    expect(await lint("scripts/gen.mjs", 'import { generate } from "orval";\nexport const a = generate;\n')).toEqual([]);
  });

  it("AC-4 runtime code under src/ never imports the generator", async () => {
    for (const source of ["orval", "yaml", "yaml/util"]) {
      expectRestricted(await lint("src/leak.ts", `import { x } from "${source}";\nexport const a = x;\n`), GENERATOR_IMPORT_MESSAGE, source);
    }
  });

  it("AC-4 package.json depends on no @forge-qa package except platform", () => {
    const pkg = JSON.parse(readFileSync(join(PACKAGE_DIR, "package.json"), "utf8")) as Record<string, Record<string, string>>;
    const internal = ["dependencies", "peerDependencies", "optionalDependencies"].flatMap((section) =>
      Object.keys(pkg[section] ?? {}).filter((name) => name.startsWith("@forge-qa/")),
    );
    expect(internal).toEqual(["@forge-qa/platform"]);
  });

  it("AC-4 every import under src/ is relative, zod, or @forge-qa/platform/result|utils", () => {
    const allowed = /^(\.{1,2}\/|zod$|@forge-qa\/platform\/(result|utils)$)/;
    const offenders: string[] = [];
    for (const file of sourceFiles(join(PACKAGE_DIR, "src"))) {
      const text = readFileSync(file, "utf8");
      for (const match of text.matchAll(/(?:\bfrom\s+|\bimport\s*\(?\s*)["']([^"']+)["']/g)) {
        const source = match[1] ?? "";
        if (!allowed.test(source)) offenders.push(`${relative(PACKAGE_DIR, file)}: ${source}`);
      }
    }
    expect(offenders).toEqual([]);
  });
});
