import { z, type ZodType } from "zod";
import { CursorSchema } from "./refine/cursor";

export { CursorSchema };

/** List envelope of every paginated endpoint: `{ items[], nextCursor }`. */
export function pageSchema<Item extends ZodType>(item: Item) {
  return z.object({
    items: z.array(item),
    nextCursor: CursorSchema.nullish(),
  });
}

export interface Page<Item> {
  items: Item[];
  nextCursor?: string | null | undefined;
}
