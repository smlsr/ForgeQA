// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import { runsKeys } from "./runs";
import {
  approvalsKeys,
  useApprovals,
  useDecideApproval,
} from "./approvals";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("approvals api", () => {
  it("AC-4 every approvals key starts with the project id and the resource name", () => {
    expectProjectScoped(approvalsKeys, "approvals");
  });

  it("AC-5 useApprovals reads /v1/approvals through the shared handlers", async () => {
    const data = await queryData(() => useApprovals());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useDecideApproval calls POST /v1/approvals/ap-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/approvals/ap-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "ap-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useDecideApproval(), { id: "ap-1", body: {"decision": "approve"} });
    expect(done.result).toEqual({"id": "ap-1"});
    expect(seen?.body).toEqual({"decision": "approve"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      approvalsKeys.list(PROJECT),
      runsKeys.all(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

});
