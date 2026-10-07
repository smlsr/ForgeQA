// Task runner for the console package scripts.
//
// `pnpm --filter @forge-qa/console test lint typecheck` appends its extra words to the last command of a
// script, so each script is `node e2e/tasks.mjs <step>` and this runner reads the leading words that name a
// step as steps. The first word that is not a step starts the pass-through arguments of the last step, so
// `test -- VoiceStudio` runs `vitest run VoiceStudio`.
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
  test: [["vitest", "run"]],
  e2e: [["playwright", "test", "--config", "e2e/playwright.config.ts"]],
};

function run(command) {
  console.log(`\n> ${command.join(" ")}`);
  const result = spawnSync("pnpm", ["exec", ...command], { cwd: root, stdio: "inherit" });
  if (result.status !== 0) process.exit(result.status ?? 1);
}

export function parseArgs(argv, known) {
  const names = [];
  let index = 0;
  while (index < argv.length && known.includes(argv[index])) names.push(argv[index++]);
  const rest = argv.slice(index).filter((word, at) => !(word === "--" && at === 0));
  return { names, rest };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const known = ["gen", ...Object.keys(COMMANDS)];
  const { names, rest } = parseArgs(process.argv.slice(2), known);
  if (names.length === 0 || (rest.length > 0 && COMMANDS[names[names.length - 1]] === undefined)) {
    console.error(`unknown step: ${(names.length === 0 ? rest : rest.slice(0, 1)).join(", ")}. Use: ${known.join(", ")}`);
    process.exit(2);
  }
  await generateRouteTree();
  names.forEach((name, at) => {
    const extra = at === names.length - 1 ? rest : [];
    const commands = COMMANDS[name] ?? [];
    commands.forEach((command, i) => run(i === commands.length - 1 ? [...command, ...extra] : command));
  });
}
