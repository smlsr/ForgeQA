import { at, type Row } from "./common";

export type MemoryEntryRow = Row & { kind: string; text: string; status: "proposed" | "confirmed" | "rejected" };

export function buildMemoryEntry(overrides: Partial<MemoryEntryRow> = {}): MemoryEntryRow {
  return {
    id: "me-1",
    projectId: "p-hos",
    kind: "fact",
    text: "Staging resets nightly at 02:00 UTC.",
    status: "confirmed",
    source: "run-1",
    createdAt: at(2),
    ...overrides,
  };
}

export function seedMemoryEntries(): MemoryEntryRow[] {
  return [
    buildMemoryEntry(),
    buildMemoryEntry({ id: "me-2", text: "The settings page is behind the admin flag.", status: "proposed" }),
    buildMemoryEntry({ id: "me-loom", projectId: "p-loom", text: "Loom uses a seeded board." }),
  ];
}

/** MEMORY.md as the API renders it: confirmed entries only. */
export function renderMemory(entries: MemoryEntryRow[], projectId: string): string {
  const lines = entries.filter((e) => e.projectId === projectId && e.status === "confirmed").map((e) => `- ${e.text}`);
  return ["# Project memory", "", ...lines, ""].join("\n");
}
