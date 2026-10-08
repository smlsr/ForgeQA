import type { Row } from "./common";

export type RepoEntryRow = Row & { path: string; type: "file" | "dir" };

export function seedRepoTree(): RepoEntryRow[] {
  const entry = (path: string, type: "file" | "dir", projectId = "p-hos"): RepoEntryRow => ({ id: `${projectId}:${path}`, projectId, path, type });
  return [
    entry(".forge", "dir"),
    entry(".forge/qa", "dir"),
    entry(".forge/qa/qa.yaml", "file"),
    entry(".forge/qa/areas.yaml", "file"),
    entry(".forge/qa/MEMORY.md", "file"),
    entry(".forge", "dir", "p-loom"),
    entry(".forge/qa/qa.yaml", "file", "p-loom"),
  ];
}
