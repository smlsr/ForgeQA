import { describe, expect, it } from "vitest";
import { createFlags, envName, readConfigFlags } from "../../src/flags";

describe("flags", () => {
  it("reads booleans, strings and numbers from the /v1/config payload", () => {
    const flags = createFlags({
      config: { flags: { newQueue: true, theme: "dark", pageSize: 50, legacy: "off" } },
    });
    expect(flags.bool("newQueue")).toBe(true);
    expect(flags.string("theme")).toBe("dark");
    expect(flags.number("pageSize")).toBe(50);
    expect(flags.bool("legacy", true)).toBe(false);
    expect(flags.has("newQueue")).toBe(true);
  });

  it("falls back to env, then to the default", () => {
    const flags = createFlags({
      env: { VITE_FLAG_NEW_QUEUE: "true", VITE_FLAG_PAGE_SIZE: "25", VITE_FLAG_THEME: "" },
    });
    expect(flags.bool("new-queue")).toBe(true);
    expect(flags.number("pageSize")).toBe(0);
    expect(flags.number("page_size", 10)).toBe(25);
    expect(flags.string("theme", "light")).toBe("light");
    expect(flags.has("missing")).toBe(false);
  });

  it("server config wins over env", () => {
    const flags = createFlags({
      config: { flags: { newQueue: false } },
      env: { VITE_FLAG_NEWQUEUE: "true" },
    });
    expect(flags.bool("newQueue", true)).toBe(false);
  });

  it("ignores values of the wrong type instead of guessing", () => {
    const flags = createFlags({ config: { flags: { a: "maybe", b: {}, c: "abc", d: 2 } } });
    expect(flags.bool("a", true)).toBe(true);
    expect(flags.string("b", "x")).toBe("x");
    expect(flags.number("c", 7)).toBe(7);
    expect(flags.bool("d", false)).toBe(false);
  });

  it("oneOf accepts only listed values", () => {
    const flags = createFlags({ config: { flags: { mode: "fast", bad: "slow" } } });
    expect(flags.oneOf("mode", ["fast", "safe"] as const, "safe")).toBe("fast");
    expect(flags.oneOf("bad", ["fast", "safe"] as const, "safe")).toBe("safe");
  });

  it("tolerates a missing or malformed payload", () => {
    expect(readConfigFlags(undefined)).toEqual({});
    expect(readConfigFlags({ flags: [1] })).toEqual({});
    expect(createFlags({ config: "nope" }).bool("x")).toBe(false);
    expect(envName("new-queue", "P_")).toBe("P_NEW_QUEUE");
  });
});
