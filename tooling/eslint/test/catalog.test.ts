import { join } from "node:path";
import { ESLint } from "eslint";
import { describe, expect, it } from "vitest";
import { base } from "../src/base.js";
import { FIXTURES, REPO_ROOT } from "./helpers.js";

async function lintManifest(cwd: string, file = "package.json") {
  const eslint = new ESLint({ cwd, overrideConfigFile: true, overrideConfig: [...base] });
  const [result] = await eslint.lintFiles([file]);
  return result?.messages ?? [];
}

describe("catalog-only dependency versions", () => {
  it('AC-3 "zod": "^3.22.0" declared directly fails with the catalog message', async () => {
    const messages = await lintManifest(join(FIXTURES, "catalog-direct-zod"));

    expect(messages).toHaveLength(1);
    expect(messages[0]?.ruleId).toBe("forge-qa/catalog-only");
    expect(messages[0]?.message).toContain("declare third-party versions in pnpm-workspace.yaml catalog");
    expect(messages[0]?.message).toContain('"zod": "^3.22.0"');
  });

  it("AC-3 devDependencies, peerDependencies and optionalDependencies are checked too", async () => {
    const messages = await lintManifest(join(FIXTURES, "catalog-dev-and-peer"));

    expect(messages.map((m) => m.message.match(/in (\w+) is not allowed/)?.[1])).toEqual([
      "devDependencies",
      "peerDependencies",
      "optionalDependencies",
    ]);
  });

  it("AC-3 catalog: and workspace: specs pass", async () => {
    expect(await lintManifest(join(FIXTURES, "catalog-clean"))).toEqual([]);
  });

  it("AC-3 every manifest in the real workspace uses catalog: or workspace:", async () => {
    const eslint = new ESLint({ cwd: REPO_ROOT, overrideConfigFile: true, overrideConfig: [...base] });
    const results = await eslint.lintFiles(["package.json", "{apps/web,packages,services,tooling}/*/package.json"]);

    expect(results.length).toBeGreaterThan(1);
    expect(results.flatMap((r) => r.messages.map((m) => `${r.filePath}: ${m.message}`))).toEqual([]);
  });
});
