import { z } from "zod";
import { MicrosSchema } from "./micros";

/** `qa_stage_results` row as `pkg/common.StageResult` serialises it. */
export const StageResultSchema = z.object({
  id: z.string(),
  runId: z.string(),
  stage: z.string(),
  status: z.enum(["ok", "fail", "skipped", "kicked_back", "awaiting"]),
  output: z.unknown(),
  costUsdMicros: MicrosSchema,
  startedAt: z.iso.datetime().nullish(),
  endedAt: z.iso.datetime().nullish(),
});

/**
 * What the spec leaves open on a run detail: `overall` is always present once a run is read, and
 * the stage rows travel with it. Intersected with the generated schema, never merged into it.
 */
export const RunDetailRefinement = z.object({
  overall: z.string(),
  stages: z.array(StageResultSchema).optional(),
});
