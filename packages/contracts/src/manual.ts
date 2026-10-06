import { type z } from "zod";
import { postQueueManualByIdAcceptResponse } from "./generated/manual";

export * from "./generated/manual";

export const ManualItemSchema = postQueueManualByIdAcceptResponse;

export type ManualItem = z.infer<typeof ManualItemSchema>;
