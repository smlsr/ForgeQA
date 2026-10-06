// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  areasKeys,
  useAreas,
  useCreateArea,
  useDeleteArea,
  useUpdateArea,
} from "./areas";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("areas api", () => {
  it("AC-4 every areas key starts with the project id and the resource name", () => {
    expectProjectScoped(areasKeys, "areas");
  });

  it("AC-5 useAreas parses /v1/areas and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/areas", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useAreas({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/areas");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateArea calls POST /v1/areas with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/areas", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"slug": "checkout"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateArea(), {"slug": "checkout", "name": "Checkout"});
    expect(done.result).toEqual({"slug": "checkout"});
    expect(seen?.body).toEqual({"slug": "checkout", "name": "Checkout"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      areasKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useUpdateArea calls PUT /v1/areas/checkout and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/areas/checkout", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"slug": "checkout"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateArea(), { slug: "checkout", body: {"name": "Checkout and payment"} });
    expect(done.result).toEqual({"slug": "checkout"});
    expect(seen?.body).toEqual({"name": "Checkout and payment"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      areasKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useDeleteArea calls DELETE /v1/areas/checkout and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/areas/checkout", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteArea(), { slug: "checkout" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      areasKeys.list(PROJECT),
    ]);
  });

});
