import { z } from "zod";

/**
 * Money is integer micros of a US dollar (SCHEMA.md). JSON carries it as a number, so it must stay
 * inside the range a JavaScript number holds exactly; anything larger cannot be represented here.
 */
export const MicrosSchema = z
  .number()
  .int()
  .nonnegative()
  .refine((value) => Number.isSafeInteger(value), "micros must be a safe integer");
