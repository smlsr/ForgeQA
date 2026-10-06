// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  schedulesKeys,
  useCreateSchedule,
  useDeleteSchedule,
  useSchedules,
  useUpdateSchedule,
} from "./schedules";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("schedules api", () => {
  it("AC-4 every schedules key starts with the project id and the resource name", () => {
    expectProjectScoped(schedulesKeys, "schedules");
  });

  it("AC-5 useSchedules parses /v1/schedules and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/schedules", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useSchedules({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/schedules");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateSchedule calls POST /v1/schedules with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/schedules", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "sch-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateSchedule(), {"kind": "regression", "cron": "0 6 * * *"});
    expect(done.result).toEqual({"id": "sch-1"});
    expect(seen?.body).toEqual({"kind": "regression", "cron": "0 6 * * *"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      schedulesKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useUpdateSchedule calls PUT /v1/schedules/sch-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/schedules/sch-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "sch-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateSchedule(), { id: "sch-1", body: {"cron": "0 7 * * *"} });
    expect(done.result).toEqual({"id": "sch-1"});
    expect(seen?.body).toEqual({"cron": "0 7 * * *"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      schedulesKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useDeleteSchedule calls DELETE /v1/schedules/sch-1 and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/schedules/sch-1", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteSchedule(), { id: "sch-1" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      schedulesKeys.list(PROJECT),
    ]);
  });

});
