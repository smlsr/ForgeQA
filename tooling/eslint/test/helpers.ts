import { execFileSync } from "node:child_process";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { ESLint, type Linter } from "eslint";
import { base } from "../src/base.js";
import { boundaries } from "../src/boundaries.js";
import { react } from "../src/react.js";

const here = dirname(fileURLToPath(import.meta.url));

export const FIXTURES = join(here, "fixtures");
export const REPO_ROOT = resolve(here, "..", "..", "..");
export const CHECK_SCRIPT = join(REPO_ROOT, "scripts", "check-boundaries.mjs");

export interface Finding {
  file: string;
  ruleId: string | null;
  message: string;
}

/** Lints one fixture tree the way a package lints itself: base + react + boundaries. */
export async function lintFixture(name: string, patterns: string[]): Promise<Finding[]> {
  const root = join(FIXTURES, name);
  const config: Linter.Config[] = [...base, ...react, ...boundaries({ rootPath: root })];
  const eslint = new ESLint({ cwd: root, overrideConfigFile: true, overrideConfig: config });
  const results = await eslint.lintFiles(patterns);
  return results.flatMap((result) =>
    result.messages.map((message) => ({
      file: relative(root, result.filePath),
      ruleId: message.ruleId,
      message: message.message,
    })),
  );
}

export interface ScriptRun {
  status: number;
  stdout: string;
  stderr: string;
}

/** Runs scripts/check-boundaries.mjs against a fixture workspace (or the real one). */
export function runCheckBoundaries(fixture?: string): ScriptRun {
  const args = fixture ? [CHECK_SCRIPT, "--root", join(FIXTURES, fixture)] : [CHECK_SCRIPT];
  try {
    const stdout = execFileSync("node", args, { encoding: "utf8", stdio: "pipe" });
    return { status: 0, stdout, stderr: "" };
  } catch (error) {
    const failure = error as { status: number; stdout: string; stderr: string };
    return { status: failure.status, stdout: failure.stdout, stderr: failure.stderr };
  }
}
