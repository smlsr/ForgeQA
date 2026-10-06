import { z } from "zod";

/** Body of every non-2xx response (`components.schemas.Error` in api/openapi/forge-qa.yaml). */
export const ErrorBodySchema = z.object({
  code: z.string(),
  message: z.string(),
});

export type ErrorBody = z.infer<typeof ErrorBodySchema>;
