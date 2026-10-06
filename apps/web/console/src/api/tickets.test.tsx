// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { dashboardKeys } from "./dashboard";
import {
  ticketsKeys,
  useCreateTicket,
  useLinkJira,
  useTicket,
  useTicketGate,
  useTickets,
  useUpdateTicket,
} from "./tickets";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("tickets api", () => {
  it("AC-4 every tickets key starts with the project id and the resource name", () => {
    expectProjectScoped(ticketsKeys, "tickets");
  });

  it("AC-5 useTickets reads /v1/tickets through the shared handlers", async () => {
    const data = await queryData(() => useTickets());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useTicket reads /v1/tickets/HOS-1 through the shared handlers", async () => {
    const data = await queryData(() => useTicket("HOS-1"));
    expect(data).toMatchObject({"ref": "HOS-1"});
  });

  it("AC-5 useTicketGate reads /v1/tickets/HOS-1/gate through the shared handlers", async () => {
    const data = await queryData(() => useTicketGate("HOS-1"));
    expect(data).toMatchObject({});
  });

  it("AC-5 useCreateTicket calls POST /v1/tickets with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/tickets", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ref": "HOS-9"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateTicket(), {"source": "pasted", "markdown": "# HOS-9\n\nAs a user I log in.\n\n- AC-1: it works"});
    expect(done.result).toEqual({"ref": "HOS-9"});
    expect(seen?.body).toEqual({"source": "pasted", "markdown": "# HOS-9\n\nAs a user I log in.\n\n- AC-1: it works"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      ticketsKeys.list(PROJECT),
      dashboardKeys.summary(PROJECT),
    ]);
  });

  it("AC-5 useUpdateTicket calls PUT /v1/tickets/HOS-1 on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useUpdateTicket(), { ref: "HOS-1", body: {"why": "Users must sign in"} });
    expect(done.result).toMatchObject({"ref": "HOS-1"});
    expect(done.invalidated).toEqual([
      ticketsKeys.detail(PROJECT, "HOS-1"),
      ticketsKeys.gate(PROJECT, "HOS-1"),
      ticketsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useLinkJira calls POST /v1/tickets/HOS-1/link-jira and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/tickets/HOS-1/link-jira", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"ref": "HOS-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useLinkJira(), { ref: "HOS-1", body: {"jiraKey": "FQA-1"} });
    expect(done.result).toEqual({"ref": "HOS-1"});
    expect(seen?.body).toEqual({"jiraKey": "FQA-1"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      ticketsKeys.detail(PROJECT, "HOS-1"),
      ticketsKeys.list(PROJECT),
    ]);
  });

});
