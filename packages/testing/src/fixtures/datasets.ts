import { at, type Row } from "./common";

export type DatasetRow = Row & { name: string; seed: number; version: number };

export function buildDataset(overrides: Partial<DatasetRow> = {}): DatasetRow {
  return { id: "ds-1", projectId: "p-hos", name: "retention-users", seed: 42, version: 1, rows: 120, createdAt: at(1), ...overrides };
}

export function seedDatasets(): DatasetRow[] {
  return [buildDataset(), buildDataset({ id: "ds-loom", projectId: "p-loom", name: "boards" })];
}
