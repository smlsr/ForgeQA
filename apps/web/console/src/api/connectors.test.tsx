// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  connectorsKeys,
  useConnectors,
  useCreateConnector,
  useDeleteConnector,
  useProbeConnector,
  useUpdateConnector,
} from "./connectors";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("connectors api", () => {
  it("AC-4 every connectors key starts with the project id and the resource name", () => {
    expectProjectScoped(connectorsKeys, "connectors");
  });

  it("AC-5 useConnectors parses /v1/connectors and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/connectors", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useConnectors({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/connectors");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateConnector calls POST /v1/connectors with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/connectors", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "cn-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateConnector(), {"kind": "jira", "name": "Jira"});
    expect(done.result).toEqual({"id": "cn-1"});
    expect(seen?.body).toEqual({"kind": "jira", "name": "Jira"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      connectorsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useUpdateConnector calls PUT /v1/connectors/cn-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/connectors/cn-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "cn-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateConnector(), { id: "cn-1", body: {"name": "Jira Cloud"} });
    expect(done.result).toEqual({"id": "cn-1"});
    expect(seen?.body).toEqual({"name": "Jira Cloud"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      connectorsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useDeleteConnector calls DELETE /v1/connectors/cn-1 and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/connectors/cn-1", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteConnector(), { id: "cn-1" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      connectorsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useProbeConnector calls POST /v1/connectors/cn-1/probe and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/connectors/cn-1/probe", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ok": true}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useProbeConnector(), { id: "cn-1" });
    expect(done.result).toEqual({"ok": true});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      connectorsKeys.list(PROJECT),
    ]);
  });

});
