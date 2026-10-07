import { z } from "zod";

/** URL state of each voice route (FRONTEND.md §6): filters, tabs, pagination, selection, open dialogs. */

export const listSearchSchema = z.object({
  status: z.enum(["draft", "compiled", "run", "promoted", "needs_route"]).optional(),
  q: z.string().optional(),
  cursor: z.string().optional(),
});
export type ListSearch = z.infer<typeof listSearchSchema>;

export const editorSearchSchema = z.object({
  /** Index of the selected turn. The router parses numbers and booleans out of the URL before this schema runs. */
  turn: z.number().int().min(0).optional(),
  /** Lower panel: the lint results, the live run, or the replay. */
  panel: z.enum(["lint", "run", "replay"]).optional(),
});
export type EditorSearch = z.infer<typeof editorSearchSchema>;

export const routesSearchSchema = z.object({
  q: z.string().optional(),
  /** Dest of the route open in the editor dialog. */
  edit: z.string().optional(),
  add: z.boolean().optional(),
});
export type RoutesSearch = z.infer<typeof routesSearchSchema>;

export const sourcesSearchSchema = z.object({
  add: z.boolean().optional(),
});
export type SourcesSearch = z.infer<typeof sourcesSearchSchema>;
