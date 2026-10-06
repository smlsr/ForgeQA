// Task runner for the console package scripts.
//
// `pnpm --filter @forge-qa/console test lint typecheck` appends its extra words to the last command of a
// script, so each script is `node e2e/tasks.mjs <step>` and this runner reads every word as a step name.
// Each step first makes sure src/app/routeTree.gen.ts exists: tsc, ESLint and Vitest need it before any
// Vite run has had the chance to generate it.
import { spawnSync } from "node:child_process";
import { dirname, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { Generator, getConfig } from "@tanstack/router-generator";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");

export async function generateRouteTree() {
  const config = getConfig(
    {
      target: "react",
      routesDirectory: "./src/routes",
      generatedRouteTree: "./src/app/routeTree.gen.ts",
      disableLogging: true,
    },
    root,
  );
  await new Generator({ config, root }).run();
}

const COMMANDS = {
  lint: [["eslint", "."]],
  typecheck: [["tsc", "--noEmit"], ["tsc", "--noEmit", "-p", "e2e/tsconfig.json"]],
  test: [["vitest", "run", "--config", "e2e/vitest.config.ts"]],
  e2e: [["playwright", "test", "--config", "e2e/playwright.config.ts"]],
};

function run(command) {
  console.log(`\n> ${command.join(" ")}`);
  const result = spawnSync("pnpm", ["exec", ...command], { cwd: root, stdio: "inherit" });
  if (result.status !== 0) process.exit(result.status ?? 1);
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const names = process.argv.slice(2).filter((name) => name !== "--");
  const known = ["gen", ...Object.keys(COMMANDS)];
  const unknown = names.filter((name) => !known.includes(name));
  if (names.length === 0 || unknown.length > 0) {
    console.error(`${unknown.length > 0 ? `unknown step: ${unknown.join(", ")}. ` : ""}Use: ${known.join(", ")}`);
    process.exit(2);
  }
  await generateRouteTree();
  for (const name of names) {
    for (const command of COMMANDS[name] ?? []) run(command);
  }
}
