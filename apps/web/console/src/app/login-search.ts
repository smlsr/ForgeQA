import { z } from "zod";

export const loginSearchSchema = z.object({
  redirect: z.string().optional(),
});

export type LoginSearch = z.infer<typeof loginSearchSchema>;

/** Only same-origin paths may be a post-login target, so a crafted link cannot send the user elsewhere. */
export function safeRedirect(value: string | undefined): string {
  if (value === undefined || !value.startsWith("/") || value.startsWith("//") || value.startsWith("/\\")) return "/qa";
  return value;
}
