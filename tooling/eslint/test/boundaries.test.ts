import { describe, expect, it } from "vitest";
import { lintFixture } from "./helpers.js";

describe("import boundaries (ESLint)", () => {
  it("AC-2 a ui file importing @forge-qa/contracts fails naming the file and the rule ui → platform only", async () => {
    const findings = await lintFixture("lint-ui-imports-contracts", ["packages/ui/src/button.ts"]);

    expect(findings).toHaveLength(1);
    const [finding] = findings;
    expect(finding?.file).toBe("packages/ui/src/button.ts");
    expect(finding?.ruleId).toBe("boundaries/dependencies");
    expect(finding?.message).toContain("ui → platform only");
    expect(finding?.message).toContain("@forge-qa/contracts/run");
  });

  it("AC-2 the same edge through a relative path is caught as well", async () => {
    const findings = await lintFixture("lint-ui-relative-contracts", ["packages/ui/src/button.ts"]);

    expect(findings.map((f) => f.ruleId)).toEqual(["boundaries/dependencies"]);
    expect(findings[0]?.message).toContain("ui → platform only");
  });

  it("AC-2 platform importing ui fails: platform depends on nothing internal", async () => {
    const findings = await lintFixture("lint-platform-imports-ui", ["packages/platform/src/http.ts"]);

    expect(findings).toHaveLength(1);
    expect(findings[0]?.message).toContain("platform → nothing internal");
  });

  it("AC-4 an app may not import @forge-qa/testing from production code", async () => {
    const findings = await lintFixture("lint-app-imports-testing", ["apps/web/console/src/main.ts"]);

    expect(findings).toHaveLength(1);
    expect(findings[0]?.message).toContain("app → features, api, ui, contracts, platform only");
  });

  it("AC-4 the allowed graph lints clean, including a test file importing @forge-qa/testing", async () => {
    const findings = await lintFixture("lint-valid-graph", ["**/*.ts"]);

    expect(findings).toEqual([]);
  });
});

describe("no default-export barrels", () => {
  it("AC-4 index files may not re-export with export *, export default or export { default }", async () => {
    const findings = await lintFixture("lint-barrel", ["packages/ui/src/*.ts"]);
    const byFile = Object.groupBy(findings, (f) => f.file);

    expect(byFile["packages/ui/src/index.ts"]?.map((f) => f.ruleId)).toEqual([
      "no-restricted-syntax",
      "no-restricted-syntax",
      "no-restricted-syntax",
    ]);
    expect(byFile["packages/ui/src/named.ts"]).toBeUndefined();
    expect(byFile["packages/ui/src/button.ts"]).toBeUndefined();
  });
});
