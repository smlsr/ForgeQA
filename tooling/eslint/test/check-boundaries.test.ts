import { describe, expect, it } from "vitest";
import { runCheckBoundaries } from "./helpers.js";

describe("scripts/check-boundaries.mjs", () => {
  it("AC-2 a ui package.json that depends on @forge-qa/contracts fails naming the file and the rule", () => {
    const run = runCheckBoundaries("manifest-ui-contracts");

    expect(run.status).toBe(1);
    expect(run.stderr).toContain("packages/ui/package.json");
    expect(run.stderr).toContain("ui → platform only");
    expect(run.stderr).toContain("@forge-qa/contracts");
  });

  it("AC-4 an allowed graph passes, including testing and tooling as devDependencies", () => {
    const run = runCheckBoundaries("manifest-valid");

    expect(run.status).toBe(0);
    expect(run.stdout).toContain("no boundary violations");
  });

  it("AC-4 an app may not depend on a service, even as a devDependency", () => {
    const run = runCheckBoundaries("manifest-app-imports-service");

    expect(run.status).toBe(1);
    expect(run.stderr).toContain("apps/web/console/package.json");
    expect(run.stderr).toContain("@forge-qa/mock-api (service)");
  });

  it("AC-4 a package in a folder that is no known element fails", () => {
    const run = runCheckBoundaries("manifest-unknown-folder");

    expect(run.status).toBe(1);
    expect(run.stderr).toContain("packages/widgets/package.json");
    expect(run.stderr).toContain("no known element folder");
  });

  it("AC-1 the real workspace graph is clean", () => {
    const run = runCheckBoundaries();

    expect(run.stderr).toBe("");
    expect(run.status).toBe(0);
  });
});
