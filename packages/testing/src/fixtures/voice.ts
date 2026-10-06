import type { Row } from "./common";

export type VoiceScenarioRow = Row & {
  name: string;
  route: string;
  turns: { party: "caller" | "agent"; lang: string; text: string }[];
};

export function buildVoiceScenario(overrides: Partial<VoiceScenarioRow> = {}): VoiceScenarioRow {
  return {
    id: "vs-1",
    projectId: "p-hos",
    name: "Caller asks for opening hours",
    acIds: ["AC-1"],
    route: "+15550100",
    languages: { caller: "en", agent: "en" },
    turns: [
      { party: "caller", lang: "en", text: "What are your opening hours?" },
      { party: "agent", lang: "en", text: "We are open nine to five." },
    ],
    state: "draft",
    ...overrides,
  };
}

export function seedVoiceScenarios(): VoiceScenarioRow[] {
  return [buildVoiceScenario(), buildVoiceScenario({ id: "vs-loom", projectId: "p-loom", name: "Loom greeting" })];
}

export function seedVoiceRoutes(): Row[] {
  return [{ id: "+15550100", projectId: "p-hos", dest: "+15550100", label: "HOS support line" }];
}
