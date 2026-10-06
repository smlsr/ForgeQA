import { z } from "zod";
import { describe, expect, it } from "vitest";
import { CursorSchema, pageSchema } from "../src/pagination";
import { parse } from "../src/parse";

describe("pagination", () => {
  const schema = pageSchema(z.object({ id: z.string() }));

  it("AC-1 parses a page with and without a next cursor", () => {
    expect(parse(schema, { items: [{ id: "a" }], nextCursor: "eyJvIjoyfQ" }).ok).toBe(true);
    expect(parse(schema, { items: [{ id: "a" }], nextCursor: null }).ok).toBe(true);
    expect(parse(schema, { items: [] }).ok).toBe(true);
  });

  it("AC-2 rejects a malformed cursor and names the path", () => {
    for (const nextCursor of ["", "has space", "a/b?c", 5]) {
      const result = parse(schema, { items: [], nextCursor });
      expect(result.ok, String(nextCursor)).toBe(false);
      if (!result.ok) expect(result.error.issues[0]?.path).toBe("nextCursor");
    }
  });

  it("AC-2 rejects an item that breaks the item schema at its index", () => {
    const result = parse(schema, { items: [{ id: "a" }, { id: 2 }] });
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.issues[0]?.path).toBe("items.1.id");
  });

  it("AC-1 CursorSchema accepts opaque URL-safe tokens", () => {
    expect(parse(CursorSchema, "abc_DEF-123.~=").ok).toBe(true);
  });
});
