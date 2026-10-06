// `pnpm --filter @forge-qa/ui test lint typecheck` appends its extra words to the last command of a
// script, so a plain "vitest run && playwright test" would treat them as test filters. This runner reads
// them as step names instead: test (Vitest, then Playwright), lint, typecheck. No name means test.
import { spawnSync } from "node:child_process";

const STEPS = {
  test: [
    ["vitest", "run"],
    ["playwright", "test"],
  ],
  lint: [["eslint", "."]],
  typecheck: [["tsc", "--noEmit"]],
};

const requested = process.argv.slice(2);
const names = requested.length > 0 ? requested : ["test"];
const unknown = names.filter((name) => !(name in STEPS));
if (unknown.length > 0) {
  console.error(`unknown step: ${unknown.join(", ")}. Use: ${Object.keys(STEPS).join(", ")}`);
  process.exit(2);
}

for (const name of names) {
  for (const command of STEPS[name]) {
    console.log(`\n> ${name}: ${command.join(" ")}`);
    const result = spawnSync("pnpm", ["exec", ...command], { stdio: "inherit" });
    if (result.status !== 0) process.exit(result.status ?? 1);
  }
}
