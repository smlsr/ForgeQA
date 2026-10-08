import { z } from "zod";

/**
 * The voice answers of the generated contracts are `zod.any()`, so the module reads them with these loose
 * schemas. They follow docs/technical/api/voice-api.md and keep unknown keys, so a field the API adds later
 * is not lost on a save.
 */

export const PARTIES = ["caller", "agent"] as const;
export const SOURCES = ["APP", "TRANSCRIPT", "STATS", "QA", "SCORE"] as const;
export const VALUE_TYPES = ["int", "int32", "int64", "string", "bool"] as const;
export const ASSERTION_KINDS = ["wer", "chrf", "judge", "timing", "trend"] as const;
export const COST_CLASSES = ["low", "medium", "high"] as const;
export const ENVIRONMENTS = ["ci", "local", "staging"] as const;

export type Party = (typeof PARTIES)[number];
export type CostClass = (typeof COST_CLASSES)[number];

export const TurnSchema = z.looseObject({
  party: z.enum(PARTIES),
  lang: z.string(),
  text: z.string(),
  ssml: z.string().optional(),
  voice: z.string().optional(),
  startMs: z.number().optional(),
  gapMs: z.number().optional(),
  dtmf: z.string().optional(),
  overlap: z.boolean().optional(),
});
export type Turn = z.infer<typeof TurnSchema>;

export const ExpectationSchema = z.looseObject({
  source: z.string(),
  location: z.string(),
  op: z.string(),
  valueType: z.string().optional(),
  expected: z.unknown().optional(),
  acId: z.string().optional(),
  tolerance: z.number().optional(),
});
export type Expectation = z.infer<typeof ExpectationSchema>;

export const AssertionSchema = z.looseObject({
  kind: z.string(),
  target: z.string(),
  threshold: z.number(),
});
export type Assertion = z.infer<typeof AssertionSchema>;

export const TimelineSchema = z.looseObject({
  id: z.string().optional(),
  name: z.string().default(""),
  acIds: z.array(z.string()).default([]),
  route: z.string().default(""),
  languages: z.looseObject({ caller: z.string().optional(), agent: z.string().optional() }).optional(),
  turns: z.array(TurnSchema).default([]),
  expectations: z.array(ExpectationSchema).default([]),
  agentAssertions: z.array(AssertionSchema).default([]),
  audio: z.looseObject({}).optional(),
});
export type Timeline = z.infer<typeof TimelineSchema>;

const ScenarioWire = z.looseObject({
  id: z.string(),
  name: z.string().optional(),
  route: z.string().optional(),
  status: z.string().optional(),
  state: z.string().optional(),
  wavKey: z.string().optional(),
  templateKey: z.string().optional(),
  lastRunId: z.string().optional(),
  timeline: TimelineSchema.optional(),
});

export type ScenarioStatus = "draft" | "compiled" | "run" | "promoted" | "needs_route";

export interface Scenario {
  id: string;
  name: string;
  route: string;
  /** The stored status. `needs_route` is derived in `model/routes.ts`, never stored. */
  status: string;
  wavKey?: string;
  templateKey?: string;
  lastRunId?: string;
  timeline: Timeline;
}

/** Accepts the A-018 shape (`timeline` holds the body) and the flat shape of the shared mock (the body is the row). */
export const ScenarioSchema = ScenarioWire.transform((wire): Scenario => {
  const timeline = wire.timeline ?? TimelineSchema.parse(wire);
  const scenario: Scenario = {
    id: wire.id,
    name: wire.name ?? timeline.name,
    route: wire.route ?? timeline.route,
    status: wire.status ?? wire.state ?? "draft",
    timeline,
  };
  if (wire.wavKey !== undefined) scenario.wavKey = wire.wavKey;
  if (wire.templateKey !== undefined) scenario.templateKey = wire.templateKey;
  if (wire.lastRunId !== undefined) scenario.lastRunId = wire.lastRunId;
  return scenario;
});

export const ScenarioPageSchema = z.looseObject({
  items: z.array(ScenarioSchema).default([]),
  nextCursor: z.string().nullish(),
});

export const RouteSchema = z.looseObject({
  dest: z.string(),
  features: z.array(z.string()).default([]),
  languages: z.array(z.string()).default([]),
  vendors: z.array(z.string()).default([]),
  requiredSecrets: z.array(z.string()).default([]),
  enabledIn: z.array(z.string()).default([]),
  costClass: z.string().default("medium"),
  greetingLeadInMs: z.number().nullish(),
  notes: z.string().optional(),
});
export type VoiceRoute = z.infer<typeof RouteSchema>;

/** A route row of the shared mock only has `id` and `dest`; the rest defaults. */
export const RoutePageSchema = z.looseObject({
  items: z.array(RouteSchema).default([]),
  nextCursor: z.string().nullish(),
});

const WellKnownPathSchema = z.union([
  z.string().transform((path) => ({ path, valueType: undefined as string | undefined })),
  z.looseObject({ path: z.string(), valueType: z.string().optional() }),
]);

export const ArtifactSourceSchema = z.looseObject({
  source: z.string(),
  objectSuffix: z.string().default(""),
  required: z.boolean().default(false),
  wellKnownPaths: z.array(WellKnownPathSchema).default([]),
  sampleKey: z.string().optional(),
});
export type ArtifactSource = z.infer<typeof ArtifactSourceSchema>;

export const ArtifactSourcePageSchema = z.looseObject({
  items: z.array(ArtifactSourceSchema).default([]),
  nextCursor: z.string().nullish(),
});

export const LintFindingSchema = z.object({
  level: z.string(),
  rule: z.string(),
  message: z.string(),
});
export type LintFinding = z.infer<typeof LintFindingSchema>;

export const CompileResultSchema = z.looseObject({
  wavKey: z.string().optional(),
  templateKey: z.string().optional(),
  lint: z.array(LintFindingSchema).default([]),
  audioLength: z.number().optional(),
  audioPackets: z.number().optional(),
});
export type CompileResult = z.infer<typeof CompileResultSchema>;

export const RunStartSchema = z.looseObject({
  runId: z.string().optional(),
  id: z.string().optional(),
  status: z.string().optional(),
  scenarioId: z.string().optional(),
});

export const PromoteResultSchema = z.looseObject({ prUrl: z.string().optional() });

export const NativeResultSchema = z.looseObject({
  name: z.string().optional(),
  source: z.string().optional(),
  location: z.string().optional(),
  op: z.string().optional(),
  expected: z.string().optional(),
  have: z.string().optional(),
  status: z.string(),
  acId: z.string().optional(),
});
export const AgentResultSchema = z.looseObject({
  kind: z.string(),
  target: z.string().optional(),
  threshold: z.number().optional(),
  measured: z.number().optional(),
  status: z.string(),
  acId: z.string().optional(),
  rationale: z.string().optional(),
});

/** replay.json of `pkg/lib/voice/replay`: what the replay page shows, as data. */
export const ReplayDocumentSchema = z.looseObject({
  overall: z.string().optional(),
  verdicts: z.array(z.looseObject({ acId: z.string(), status: z.string() })).default([]),
  native: z.array(NativeResultSchema).default([]),
  agent: z.array(AgentResultSchema).default([]),
});
export type ReplayDocument = z.infer<typeof ReplayDocumentSchema>;
