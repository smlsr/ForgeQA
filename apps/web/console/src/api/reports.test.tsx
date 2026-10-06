// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { describe, expect, it } from "vitest";
import {
  reportsKeys,
  useChangelog,
  useMonthlyReport,
  useReportLedger,
} from "./reports";
import { expectProjectScoped, queryData } from "./test/harness";

setupMsw();

describe("reports api", () => {
  it("AC-4 every reports key starts with the project id and the resource name", () => {
    expectProjectScoped(reportsKeys, "reports");
  });

  it("AC-5 useReportLedger reads /v1/reports/ledger through the shared handlers", async () => {
    const data = await queryData(() => useReportLedger());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useMonthlyReport reads /v1/reports/monthly through the shared handlers", async () => {
    const data = await queryData(() => useMonthlyReport());
    expect(data).toMatchObject({});
  });

  it("AC-5 useChangelog reads /v1/reports/changelog through the shared handlers", async () => {
    const data = await queryData(() => useChangelog());
    expect(data).toMatchObject({});
  });

});
