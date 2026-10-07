import type { Row } from "./common";

export type SkillRow = Row & { skillKey: string; version: string; enabled: boolean; origin: string };

export function buildSkill(overrides: Partial<SkillRow> = {}): SkillRow {
  const skillKey = overrides.skillKey ?? "gotest-unit";
  return { id: `p-hos:${skillKey}`, projectId: "p-hos", skillKey, version: "1.0.0", enabled: true, origin: "builtin", ...overrides };
}

export const SKILL_KEYS = ["gotest-unit", "playwright-ui", "python-api-pytest", "twoway-voice-e2e"] as const;

/** Each project gets the same catalog; `twoway-voice-e2e` stays off so the voice path needs an explicit enable. */
export function seedSkills(): SkillRow[] {
  return ["p-hos", "p-loom", "p-other"].flatMap((projectId) =>
    SKILL_KEYS.map((skillKey) =>
      buildSkill({ id: `${projectId}:${skillKey}`, projectId, skillKey, enabled: skillKey !== "twoway-voice-e2e" }),
    ),
  );
}
