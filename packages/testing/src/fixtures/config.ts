import { at, type Row } from "./common";

export type ConfigRow = Row & { kind: string; revision: number; value: Record<string, unknown> };
export type ConfigRevisionRow = Row & { kind: string; revision: number; actor: string; createdAt: string };

export const CONFIG_KINDS = ["thresholds", "areas", "environments"] as const;

export function buildConfig(overrides: Partial<ConfigRow> = {}): ConfigRow {
  const kind = overrides.kind ?? "thresholds";
  const projectId = overrides.projectId ?? "p-hos";
  return { id: `${projectId}:${kind}`, projectId, kind, revision: 2, value: { minPassRate: 0.9 }, ...overrides };
}

export function seedConfigs(): ConfigRow[] {
  return ["p-hos", "p-loom", "p-other"].flatMap((projectId) =>
    CONFIG_KINDS.map((kind) => buildConfig({ projectId, kind, id: `${projectId}:${kind}`, value: kind === "thresholds" ? { minPassRate: 0.9 } : {} })),
  );
}

export function seedConfigRevisions(): ConfigRevisionRow[] {
  return [
    { id: "cr-1", projectId: "p-hos", kind: "thresholds", revision: 1, actor: "u-admin", createdAt: at(10) },
    { id: "cr-2", projectId: "p-hos", kind: "thresholds", revision: 2, actor: "u-admin", createdAt: at(20) },
  ];
}
