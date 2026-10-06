import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import ts from "typescript";
import { afterAll, describe, expect, it } from "vitest";

const presets = join(dirname(fileURLToPath(import.meta.url)), "..");
const scratch = mkdtempSync(join(tmpdir(), "forge-qa-tsconfig-"));

afterAll(() => {
  rmSync(scratch, { recursive: true, force: true });
});

/** Type-checks `source` under a preset and returns the diagnostic codes. */
function diagnose(preset: string, source: string): number[] {
  const name = `${preset.replace(".json", "")}-${Math.random().toString(36).slice(2)}`;
  const configPath = join(scratch, `${name}.tsconfig.json`);
  const sourcePath = join(scratch, `${name}.ts`);
  writeFileSync(configPath, JSON.stringify({ extends: join(presets, preset), files: [sourcePath] }));
  writeFileSync(sourcePath, source);

  const read = ts.readConfigFile(configPath, ts.sys.readFile);
  const parsed = ts.parseJsonConfigFileContent(read.config, ts.sys, scratch);
  const program = ts.createProgram(parsed.fileNames, { ...parsed.options, types: [] });
  return ts.getPreEmitDiagnostics(program).map((diagnostic) => diagnostic.code);
}

const INDEXED_ACCESS = `
const items: string[] = ["a"];
export const first: string = items[0];
`;

describe("tsconfig presets", () => {
  it("AC-4 base is strict: a number assigned a string fails", () => {
    expect(diagnose("base.json", 'export const n: number = "a";')).toContain(2322);
  });

  it("AC-4 base checks indexed access: items[0] is string | undefined", () => {
    expect(diagnose("base.json", INDEXED_ACCESS)).toContain(2322);
  });

  it("AC-4 base reports unused locals", () => {
    expect(diagnose("base.json", "const unused = 1;\nexport {};")).toContain(6133);
  });

  it("AC-4 base has no DOM types, react-library and vite-app do", () => {
    const dom = "export const el = document.createElement('div');";

    expect(diagnose("base.json", dom)).toContain(2584);
    expect(diagnose("react-library.json", dom)).toEqual([]);
    expect(diagnose("vite-app.json", dom)).toEqual([]);
  });

  it("AC-4 react-library and vite-app inherit the base strictness", () => {
    expect(diagnose("react-library.json", INDEXED_ACCESS)).toContain(2322);
    expect(diagnose("vite-app.json", INDEXED_ACCESS)).toContain(2322);
  });

  it("AC-4 a clean module passes under every preset", () => {
    const clean = "export const answer: number = 42;";

    for (const preset of ["base.json", "react-library.json", "vite-app.json"]) {
      expect(diagnose(preset, clean)).toEqual([]);
    }
  });
});
