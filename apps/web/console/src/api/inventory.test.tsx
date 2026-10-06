// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  inventoryKeys,
  useInventory,
  useRebuildInventory,
  useSaveAcMap,
} from "./inventory";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("inventory api", () => {
  it("AC-4 every inventory key starts with the project id and the resource name", () => {
    expectProjectScoped(inventoryKeys, "inventory");
  });

  it("AC-5 useInventory reads /v1/inventory through the shared handlers", async () => {
    const data = await queryData(() => useInventory());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useRebuildInventory calls POST /v1/inventory/rebuild with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/inventory/rebuild", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "job-1"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useRebuildInventory(), undefined);
    expect(done.result).toEqual({"id": "job-1"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      inventoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useSaveAcMap calls PUT /v1/inventory/f-1/acmap and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/inventory/f-1/acmap", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "f-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useSaveAcMap(), { fileId: "f-1", body: {"acId": "AC-1", "ticketRef": "HOS-1"} });
    expect(done.result).toEqual({"id": "f-1"});
    expect(seen?.body).toEqual({"acId": "AC-1", "ticketRef": "HOS-1"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      inventoryKeys.list(PROJECT),
    ]);
  });

});
