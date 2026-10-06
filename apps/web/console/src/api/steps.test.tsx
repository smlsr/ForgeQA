// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import { runsKeys } from "./runs";
import {
  stepsKeys,
  useAcceptSteps,
  useAddStepComment,
  useRejectSteps,
  useReworkSteps,
  useSaveStepRevision,
  useStepComments,
  useStepSet,
  useStepSets,
} from "./steps";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("steps api", () => {
  it("AC-4 every steps key starts with the project id and the resource name", () => {
    expectProjectScoped(stepsKeys, "steps");
  });

  it("AC-5 useStepSets reads /v1/steps through the shared handlers", async () => {
    const data = await queryData(() => useStepSets());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useStepSet reads /v1/steps/ss-1 through the shared handlers", async () => {
    const data = await queryData(() => useStepSet("ss-1"));
    expect(data).toMatchObject({"id": "ss-1"});
  });

  it("AC-5 useStepComments reads /v1/steps/ss-1/comments through the shared handlers", async () => {
    const data = await queryData(() => useStepComments("ss-1"));
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useSaveStepRevision calls PUT /v1/steps/ss-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/steps/ss-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "ss-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useSaveStepRevision(), { id: "ss-1", body: {"steps": [{"id": "st-1", "acId": "AC-1", "order": 1, "action": "Open the login page", "expected": "The form shows", "kind": "manual"}]} });
    expect(done.result).toEqual({"id": "ss-1"});
    expect(seen?.body).toEqual({"steps": [{"id": "st-1", "acId": "AC-1", "order": 1, "action": "Open the login page", "expected": "The form shows", "kind": "manual"}]});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      stepsKeys.detail(PROJECT, "ss-1"),
      stepsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useAddStepComment calls POST /v1/steps/ss-1/comments with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/steps/ss-1/comments", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "sc-new"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useAddStepComment(), { id: "ss-1", body: {"stepId": "st-1", "body": "Expected text is vague"} });
    expect(done.result).toEqual({"id": "sc-new"});
    expect(seen?.body).toEqual({"stepId": "st-1", "body": "Expected text is vague"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      stepsKeys.comments(PROJECT, "ss-1"),
      stepsKeys.detail(PROJECT, "ss-1"),
    ]);
  });

  it("AC-5 useReworkSteps calls POST /v1/steps/ss-1/rework with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/steps/ss-1/rework", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "ss-1"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useReworkSteps(), { id: "ss-1", body: {"instruction": "Split step 2"} });
    expect(done.result).toEqual({"id": "ss-1"});
    expect(seen?.body).toEqual({"instruction": "Split step 2"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      stepsKeys.detail(PROJECT, "ss-1"),
      stepsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useAcceptSteps calls POST /v1/steps/ss-1/accept and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/steps/ss-1/accept", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "ss-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useAcceptSteps(), { id: "ss-1" });
    expect(done.result).toEqual({"id": "ss-1"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      stepsKeys.detail(PROJECT, "ss-1"),
      stepsKeys.list(PROJECT),
      runsKeys.all(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

  it("AC-5 useRejectSteps calls POST /v1/steps/ss-1/reject and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/steps/ss-1/reject", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "ss-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useRejectSteps(), { id: "ss-1", body: {"reason": "Does not cover AC-2"} });
    expect(done.result).toEqual({"id": "ss-1"});
    expect(seen?.body).toEqual({"reason": "Does not cover AC-2"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      stepsKeys.detail(PROJECT, "ss-1"),
      stepsKeys.list(PROJECT),
      runsKeys.all(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

});
