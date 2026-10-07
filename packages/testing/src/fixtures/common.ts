import type { Json } from "../seed";

/** A row every project-scoped collection holds. */
export type Row = { id: string; projectId: string } & Json;

/** Pipeline stages in declaration order (pkg/common/enums.go StageID). */
export const STAGE_IDS = [
  "S00",
  "S01",
  "S02",
  "S03",
  "S03b",
  "S04",
  "S05",
  "S06",
  "S07",
  "S08",
  "S09",
  "S10",
  "S11",
] as const;

export type StageId = (typeof STAGE_IDS)[number];

const T0 = Date.parse("2026-10-06T09:00:00Z");

/** Deterministic timestamp, `minutes` after the fixed fixture epoch. */
export function at(minutes: number): string {
  return new Date(T0 + minutes * 60_000).toISOString().replace(".000Z", "Z");
}

export function clone<T>(value: T): T {
  return structuredClone(value);
}
