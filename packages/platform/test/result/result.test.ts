import { describe, expect, it } from "vitest";
import {
  all,
  andThen,
  err,
  fromPromise,
  isErr,
  isOk,
  map,
  mapErr,
  match,
  ok,
  unwrapOr,
  type Result,
} from "../../src/result";

describe("result", () => {
  it("ok and err carry their payload and narrow on `ok`", () => {
    const good: Result<number, string> = ok(2);
    const bad: Result<number, string> = err("no");
    expect(good.ok && good.value).toBe(2);
    expect(!bad.ok && bad.error).toBe("no");
    expect(isOk(good)).toBe(true);
    expect(isErr(bad)).toBe(true);
  });

  it("map, mapErr and andThen only touch the matching side", () => {
    expect(map(ok(2), (n) => n * 2)).toEqual(ok(4));
    expect(map(err("x"), (n: number) => n * 2)).toEqual(err("x"));
    expect(mapErr(err("x"), (e) => e.toUpperCase())).toEqual(err("X"));
    expect(mapErr(ok(1), (e: string) => e.toUpperCase())).toEqual(ok(1));
    expect(andThen(ok(2), (n) => ok(n + 1))).toEqual(ok(3));
    expect(andThen(ok(2), () => err("stop"))).toEqual(err("stop"));
    expect(andThen(err("first"), () => ok(1))).toEqual(err("first"));
  });

  it("unwrapOr and match read both sides", () => {
    expect(unwrapOr(ok(1), 9)).toBe(1);
    expect(unwrapOr(err("x"), 9)).toBe(9);
    const render = (r: Result<number, string>) => match(r, { ok: (v) => `v${v}`, err: (e) => `e${e}` });
    expect(render(ok(1))).toBe("v1");
    expect(render(err("x"))).toBe("ex");
  });

  it("fromPromise turns a rejection into err and never throws", async () => {
    expect(await fromPromise(() => Promise.resolve(1), String)).toEqual(ok(1));
    expect(await fromPromise(() => Promise.reject(new Error("boom")), (e) => (e as Error).message)).toEqual(err("boom"));
  });

  it("all returns the first err or every value in order", () => {
    expect(all([ok(1), ok(2)])).toEqual(ok([1, 2]));
    expect(all([ok(1), err("a"), err("b")])).toEqual(err("a"));
  });
});
