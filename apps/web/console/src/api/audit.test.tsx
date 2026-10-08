// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { describe, expect, it } from "vitest";
import {
  auditKeys,
  useAudit,
} from "./audit";
import { expectProjectScoped, queryData } from "./test/harness";

setupMsw();

describe("audit api", () => {
  it("AC-4 every audit key starts with the project id and the resource name", () => {
    expectProjectScoped(auditKeys, "audit");
  });

  it("AC-5 useAudit reads /v1/audit through the shared handlers", async () => {
    const data = await queryData(() => useAudit());
    expect(data).toHaveProperty("items");
  });

});
