// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import {
  manualKeys,
  useAcceptManualItem,
  useDeleteEvidence,
  useManualEvidence,
  useManualEvidenceItem,
  useManualInbox,
  useManualReview,
  useRejectManualItem,
  useSaveMarks,
  useStartManualReview,
  useSubmitReview,
} from "./manual";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

interface Inbox {
  items: { id: string; runId: string }[];
}

async function firstItem(): Promise<string> {
  const inbox = (await queryData(() => useManualInbox())) as Inbox;
  const first = inbox.items[0];
  if (first === undefined) throw new Error("seed has no manual items");
  return first.id;
}

describe("manual api", () => {
  it("AC-2 submit-review invalidates the inbox, the review and the dashboard summary", async () => {
    const id = await firstItem();
    const done = await runMutation(() => useSubmitReview(), { id, body: { overall: "pass", comment: "all ACs hold" } });
    expect(done.result).toMatchObject({ id, overall: "pass" });
    expect(done.invalidated).toContainEqual(manualKeys.inbox(PROJECT));
    expect(done.invalidated).toContainEqual(manualKeys.review(PROJECT, id));
    expect(done.invalidated).toContainEqual(dashboardKeys.summary(PROJECT));
  });

  it("AC-2 accept and reject refresh the same three keys", async () => {
    const id = await firstItem();
    const accepted = await runMutation(() => useAcceptManualItem(), { id, body: { reason: "ok" } });
    const rejected = await runMutation(() => useRejectManualItem(), { id, body: { reason: "wrong total" } });
    for (const done of [accepted, rejected]) {
      expect(done.invalidated).toContainEqual(manualKeys.inbox(PROJECT));
      expect(done.invalidated).toContainEqual(manualKeys.review(PROJECT, id));
      expect(done.invalidated).toContainEqual(dashboardKeys.summary(PROJECT));
    }
  });

  it("AC-4 every manual key starts with the project id and the resource name", () => {
    expectProjectScoped(manualKeys, "manual");
  });

  it("AC-5 queries: inbox, review, evidence list and evidence item", async () => {
    const id = await firstItem();
    const review = (await queryData(() => useManualReview(id))) as { id: string };
    expect(review.id).toBe(id);
    const evidence = (await queryData(() => useManualEvidence(id))) as { items: { id: string }[] };
    const evidenceId = evidence.items[0]?.id;
    if (evidenceId === undefined) throw new Error("seed has no evidence");
    const item = (await queryData(() => useManualEvidenceItem(id, evidenceId))) as { id: string };
    expect(item.id).toBe(evidenceId);
    const pending = (await queryData(() => useManualInbox({ state: "pending" }))) as Inbox;
    expect(pending.items.length).toBeGreaterThan(0);
  });

  it("AC-5 save marks puts the results and refreshes only that review", async () => {
    const id = await firstItem();
    const done = await runMutation(() => useSaveMarks(), {
      id,
      body: { results: [{ acId: "AC-1", status: "pass", comment: "checked" }] },
    });
    expect(done.result).toBeTruthy();
    expect(done.invalidated).toEqual([manualKeys.review(PROJECT, id)]);
  });

  it("AC-5 start review sends an Idempotency-Key and refreshes the inbox", async () => {
    let key: string | null = null;
    msw.server.use(
      http.post("*/v1/queue/manual/start", ({ request }) => {
        key = request.headers.get("Idempotency-Key");
        return HttpResponse.json({ id: "mq-new-1" }, { status: 201 });
      }),
    );
    const done = await runMutation(() => useStartManualReview(), { ticketRef: "HOS-1" });
    expect(done.result).toEqual({ id: "mq-new-1" });
    expect(key).toBeTruthy();
    expect(done.invalidated).toContainEqual(manualKeys.inbox(PROJECT));
    expect(done.invalidated).toContainEqual(dashboardKeys.summary(PROJECT));
  });

  it("AC-5 deleting evidence refreshes the evidence list and the review", async () => {
    const id = await firstItem();
    const evidence = (await queryData(() => useManualEvidence(id))) as { items: { id: string }[] };
    const evidenceId = evidence.items[0]?.id ?? "";
    const done = await runMutation(() => useDeleteEvidence(), { id, evidenceId });
    expect(done.invalidated).toEqual([manualKeys.evidence(PROJECT, id), manualKeys.review(PROJECT, id)]);
  });
});
