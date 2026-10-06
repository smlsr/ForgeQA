// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import { runsKeys } from "./runs";
import {
  clarificationsKeys,
  useAnswerClarification,
  useClarifications,
} from "./clarifications";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("clarifications api", () => {
  it("AC-4 every clarifications key starts with the project id and the resource name", () => {
    expectProjectScoped(clarificationsKeys, "clarifications");
  });

  it("AC-5 useClarifications reads /v1/clarifications through the shared handlers", async () => {
    const data = await queryData(() => useClarifications());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useAnswerClarification calls POST /v1/clarifications/cl-1/answers with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/clarifications/cl-1/answers", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "cl-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useAnswerClarification(), { id: "cl-1", body: {"n": 1, "text": "Yes, the SSO login is in scope"} });
    expect(done.result).toEqual({"id": "cl-1"});
    expect(seen?.body).toEqual({"n": 1, "text": "Yes, the SSO login is in scope"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      clarificationsKeys.list(PROJECT),
      runsKeys.all(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

});
