import { CursorSchema } from "@forge-qa/contracts/pagination";
import { describe, expect, it } from "vitest";
import { paginate } from "../src/pagination";
import { setupMsw } from "../src/msw";
import { get, QA } from "./helpers";

setupMsw();

const numbers = Array.from({ length: 7 }, (_, index) => index);
const url = (query: string) => new URL(`http://mock.test/v1/x${query}`);

describe("cursor pagination", () => {
  it("AC-4 pages through every item exactly once and ends with a null cursor", () => {
    const seen: number[] = [];
    let cursor: string | null = null;
    do {
      const page: { items: number[]; nextCursor: string | null } = paginate(url(`?limit=3${cursor === null ? "" : `&cursor=${cursor}`}`), numbers);
      seen.push(...page.items);
      cursor = page.nextCursor;
    } while (cursor !== null);
    expect(seen).toEqual(numbers);
  });

  it("AC-4 cursors are opaque URL-safe tokens the contract accepts", () => {
    const { nextCursor } = paginate(url("?limit=2"), numbers);
    expect(CursorSchema.safeParse(nextCursor).success).toBe(true);
  });

  it("AC-4 defaults to 50 items and rejects a limit outside 1..500 or a forged cursor", () => {
    expect(paginate(url(""), Array.from({ length: 80 }, (_, i) => i)).items).toHaveLength(50);
    for (const query of ["?limit=0", "?limit=501", "?limit=abc", "?cursor=@@@", "?cursor=bm9wZQ"]) {
      expect(() => paginate(url(query), numbers)).toThrow();
    }
  });

  it("AC-4 the handlers page with ?limit= and ?cursor= and reject bad input with 400", async () => {
    const first = await get("/v1/runs?limit=2", QA);
    const body = first.body as { items: { id: string }[]; nextCursor: string };
    expect(body.items).toHaveLength(2);
    expect(body.nextCursor).toBeTruthy();
    const second = await get(`/v1/runs?limit=2&cursor=${body.nextCursor}`, QA);
    const secondBody = second.body as { items: { id: string }[] };
    expect(secondBody.items.map((r) => r.id)).not.toEqual(body.items.map((r) => r.id));
    expect((await get("/v1/runs?limit=9999", QA)).status).toBe(400);
  });
});
