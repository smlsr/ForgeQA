import { existsSync } from "node:fs";
import { dirname, join } from "node:path";

/** Walks up from `start` to the directory that holds pnpm-workspace.yaml. */
export function findWorkspaceRoot(start: string): string {
  let dir = start;
  for (;;) {
    if (existsSync(join(dir, "pnpm-workspace.yaml"))) return dir;
    const parent = dirname(dir);
    if (parent === dir) {
      throw new Error(`no pnpm-workspace.yaml found above ${start}`);
    }
    dir = parent;
  }
}
