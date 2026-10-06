import { z } from "zod";

/** Pagination cursors are opaque, URL-safe tokens issued by the server (`nextCursor`). */
export const CursorSchema = z
  .string()
  .min(1)
  .max(1024)
  .regex(/^[A-Za-z0-9_\-=.~]+$/, "cursor must be an opaque URL-safe token");
