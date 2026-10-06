import { describe, expect, it } from "vitest";
import { z } from "zod";
import { collectItems, createHttpClient, getPage, iteratePages } from "../../src/http";
import { fakeFetch, jsonResponse } from "../helpers";

const PageSchema = z.object({
  items: z.array(z.object({ id: z.string() })),
  nextCursor: z.string().nullable().optional(),
});

function pagedClient(pages: Record<string, unknown>, failOn?: string) {
  const net = fakeFetch((call) => {
    const cursor = new URL(call.url).searchParams.get("cursor") ?? "";
    if (cursor === failOn) return jsonResponse({ code: "x", message: "boom" }, 500);
    return jsonResponse(pages[cursor]);
  });
  const client = createHttpClient({ fetch: net.fetch, baseUrl: "https://x.test", getToken: () => "t" });
  return { client, calls: net.calls };
}

const PAGES = {
  "": { items: [{ id: "a" }, { id: "b" }], nextCursor: "c1" },
  c1: { items: [{ id: "c" }], nextCursor: "c2" },
  c2: { items: [{ id: "d" }], nextCursor: null },
};

describe("pagination", () => {
  it("getPage sends limit and cursor and parses the envelope", async () => {
    const { client, calls } = pagedClient(PAGES);
    const result = await getPage(client, "/v1/runs", PageSchema, { limit: 2, cursor: "c1", query: { state: "open" } });
    expect(result.ok && result.value.items).toEqual([{ id: "c" }]);
    expect(calls[0]!.url).toBe("https://x.test/v1/runs?state=open&limit=2&cursor=c1");
  });

  it("collectItems follows nextCursor until it is empty", async () => {
    const { client, calls } = pagedClient(PAGES);
    const result = await collectItems(client, "/v1/runs", PageSchema, { limit: 2 });
    expect(result.ok && result.value.map((i) => i.id)).toEqual(["a", "b", "c", "d"]);
    expect(calls).toHaveLength(3);
  });

  it("stops at the first failing page and reports its error", async () => {
    const { client } = pagedClient(PAGES, "c1");
    const result = await collectItems(client, "/v1/runs", PageSchema);
    expect(result.ok === false && result.error.kind).toBe("Server");
  });

  it("iteratePages yields one result per page and stops on a repeated cursor", async () => {
    const { client } = pagedClient({ "": { items: [{ id: "a" }], nextCursor: "" } });
    const seen: number[] = [];
    for await (const page of iteratePages(client, "/v1/runs", PageSchema)) seen.push(page.ok ? page.value.items.length : -1);
    expect(seen).toEqual([1]);

    const loop = pagedClient({ "": { items: [{ id: "a" }], nextCursor: "x" }, x: { items: [{ id: "b" }], nextCursor: "x" } });
    const items = await collectItems(loop.client, "/v1/runs", PageSchema);
    expect(items.ok && items.value).toHaveLength(2);
  });

  it("collectItems honours maxPages", async () => {
    const { client, calls } = pagedClient(PAGES);
    const result = await collectItems(client, "/v1/runs", PageSchema, { maxPages: 1 });
    expect(result.ok && result.value).toHaveLength(2);
    expect(calls).toHaveLength(1);
  });
});
