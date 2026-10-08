import { type z } from "zod";
import { getRunsByIdResponse, startRunResponse } from "./generated/runs";
import { RunDetailRefinement } from "./refine/run-detail";

export * from "./generated/runs";
export { StageResultSchema } from "./refine/run-detail";

export const RunSchema = startRunResponse;
export const RunDetailSchema = getRunsByIdResponse.and(RunDetailRefinement);

export type Run = z.infer<typeof RunSchema>;
export type RunDetail = z.infer<typeof RunDetailSchema>;
