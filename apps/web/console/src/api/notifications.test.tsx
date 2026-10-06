// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  notificationsKeys,
  useCreateNotification,
  useDeleteNotification,
  useNotifications,
  useTestNotification,
  useUpdateNotification,
} from "./notifications";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("notifications api", () => {
  it("AC-4 every notifications key starts with the project id and the resource name", () => {
    expectProjectScoped(notificationsKeys, "notifications");
  });

  it("AC-5 useNotifications parses /v1/notifications and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/notifications", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useNotifications({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/notifications");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateNotification calls POST /v1/notifications with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/notifications", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "nt-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateNotification(), {"channel": "slack", "target": "#qa"});
    expect(done.result).toEqual({"id": "nt-1"});
    expect(seen?.body).toEqual({"channel": "slack", "target": "#qa"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      notificationsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useUpdateNotification calls PUT /v1/notifications/nt-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/notifications/nt-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "nt-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateNotification(), { id: "nt-1", body: {"target": "#qa-alerts"} });
    expect(done.result).toEqual({"id": "nt-1"});
    expect(seen?.body).toEqual({"target": "#qa-alerts"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      notificationsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useDeleteNotification calls DELETE /v1/notifications/nt-1 and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/notifications/nt-1", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteNotification(), { id: "nt-1" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      notificationsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useTestNotification calls POST /v1/notifications/nt-1/test and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/notifications/nt-1/test", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ok": true}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useTestNotification(), { id: "nt-1" });
    expect(done.result).toEqual({"ok": true});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([]);
  });

});
