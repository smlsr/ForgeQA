// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { describe, expect, it } from "vitest";
import { queueKeys, useWorkQueue } from "./queue";
import { expectProjectScoped, queryData } from "./test/harness";

setupMsw();

describe("queue api", () => {
  it("AC-4 every queue key starts with the project id and the resource name", () => {
    expectProjectScoped(queueKeys, "queue");
  });

  it("AC-5 useWorkQueue reads /v1/queue/work through the shared handlers and forwards the filter", async () => {
    const all = (await queryData(() => useWorkQueue())) as { items: { id: string; state: string }[] };
    expect(all.items.length).toBeGreaterThan(1);
    const running = (await queryData(() => useWorkQueue({ state: "running" }))) as { items: { state: string }[] };
    expect(running.items.length).toBeGreaterThan(0);
    expect(running.items.every((item) => item.state === "running")).toBe(true);
  });
});
