import type { Row } from "./common";

export type InventoryRow = Row & { fileId: string; path: string; kind: string; acMap: { acId: string; ticketRef: string }[] };

export function buildInventoryFile(overrides: Partial<InventoryRow> = {}): InventoryRow {
  const fileId = overrides.fileId ?? "f-1";
  return {
    id: fileId,
    fileId,
    projectId: "p-hos",
    path: "pkg/settings/retention_test.go",
    kind: "unit",
    acMap: [{ acId: "AC-1", ticketRef: "HOS-1" }],
    ...overrides,
  };
}

export function seedInventory(): InventoryRow[] {
  return [
    buildInventoryFile(),
    buildInventoryFile({ fileId: "f-2", path: "web/settings.spec.ts", kind: "ui", acMap: [{ acId: "AC-3", ticketRef: "HOS-1" }] }),
    buildInventoryFile({ fileId: "f-loom", projectId: "p-loom", path: "board_test.go", acMap: [] }),
  ];
}
