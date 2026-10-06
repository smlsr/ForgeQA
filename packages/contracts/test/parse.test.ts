import { z } from "zod";
import { describe, expect, it } from "vitest";
import { ErrorBodySchema } from "../src/errors";
import { parse } from "../src/parse";

describe("parse", () => {
  it("AC-1 returns ok with the parsed value", () => {
    const result = parse(z.object({ n: z.number() }), { n: 1 });
    expect(result).toEqual({ ok: true, value: { n: 1 } });
  });

  it("AC-2 returns err with every offending path and never throws on any input", () => {
    const schema = z.object({ a: z.string(), b: z.object({ c: z.number() }) });
    for (const input of [undefined, null, 1, "x", [], {}, { a: 1, b: { c: "x" } }]) {
      let result: ReturnType<typeof parse> | undefined;
      expect(() => {
        result = parse(schema, input);
      }).not.toThrow();
      expect(result?.ok).toBe(false);
    }
    const nested = parse(schema, { a: 1, b: { c: "x" } });
    expect(nested.ok).toBe(false);
    if (!nested.ok) expect(nested.error.issues.map((issue) => issue.path)).toEqual(["a", "b.c"]);
  });

  it("AC-2 names the body itself as (root) when it is not an object", () => {
    const result = parse(z.object({ a: z.string() }), null);
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.issues[0]?.path).toBe("(root)");
  });

  it("AC-2 a schema that throws becomes an err instead of an exception", () => {
    const boom = z.string().transform(() => {
      throw new Error("boom");
    });
    const result = parse(boom, "x");
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.message).toContain("boom");
  });

  it("AC-2 the error never echoes the rejected value", () => {
    const result = parse(z.object({ token: z.number() }), { token: "Bearer secret-token" });
    expect(result.ok).toBe(false);
    if (!result.ok) expect(JSON.stringify(result.error)).not.toContain("secret-token");
  });
});

describe("errors", () => {
  it("AC-1 ErrorBodySchema parses the {code, message} body", () => {
    expect(parse(ErrorBodySchema, { code: "not_found", message: "no such run" }).ok).toBe(true);
  });

  it("AC-2 ErrorBodySchema rejects a body without a code", () => {
    const result = parse(ErrorBodySchema, { message: "no such run" });
    expect(result.ok).toBe(false);
    if (!result.ok) expect(result.error.issues.map((issue) => issue.path)).toContain("code");
  });
});
