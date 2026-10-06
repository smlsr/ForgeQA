// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  strategiesKeys,
  useCreateStrategy,
  useCreateStrategyProposal,
  useDecideStrategyProposal,
  useDeleteStrategy,
  useSaveStrategy,
  useStrategies,
  useStrategy,
  useStrategyProposal,
  useStrategyProposals,
  useStrategyVersions,
} from "./strategies";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("strategies api", () => {
  it("AC-4 every strategies key starts with the project id and the resource name", () => {
    expectProjectScoped(strategiesKeys, "strategies");
  });

  it("AC-5 useStrategies reads /v1/strategies through the shared handlers", async () => {
    const data = await queryData(() => useStrategies());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useStrategy reads /v1/strategies/balanced through the shared handlers", async () => {
    const data = await queryData(() => useStrategy("balanced"));
    expect(data).toMatchObject({"key": "balanced"});
  });

  it("AC-5 useStrategyVersions parses /v1/strategies/balanced/versions and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/strategies/balanced/versions", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useStrategyVersions("balanced", { q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/strategies/balanced/versions");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useStrategyProposals reads /v1/strategies/proposals through the shared handlers", async () => {
    const data = await queryData(() => useStrategyProposals());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useStrategyProposal reads /v1/strategies/proposals/sp-1 through the shared handlers", async () => {
    const data = await queryData(() => useStrategyProposal("sp-1"));
    expect(data).toMatchObject({"id": "sp-1"});
  });

  it("AC-5 useCreateStrategy calls POST /v1/strategies with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/strategies", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"key": "fast"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateStrategy(), {"key": "fast", "title": "Fast"});
    expect(done.result).toEqual({"key": "fast"});
    expect(seen?.body).toEqual({"key": "fast", "title": "Fast"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      strategiesKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useSaveStrategy calls PUT /v1/strategies/balanced on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useSaveStrategy(), { key: "balanced", body: {"key": "balanced", "title": "Balanced", "status": "active", "minCasesPerAc": 2} });
    expect(done.result).toMatchObject({"key": "balanced"});
    expect(done.invalidated).toEqual([
      strategiesKeys.detail(PROJECT, "balanced"),
      strategiesKeys.versions(PROJECT, "balanced"),
      strategiesKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useDeleteStrategy calls DELETE /v1/strategies/fast and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/strategies/fast", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteStrategy(), { key: "fast" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      strategiesKeys.list(PROJECT),
      strategiesKeys.detail(PROJECT, "fast"),
    ]);
  });

  it("AC-5 useCreateStrategyProposal calls POST /v1/strategies/proposals on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useCreateStrategyProposal(), {"text": "Prefer API tests for the payments area"});
    expect(done.result).toBeTruthy();
    expect(done.invalidated).toEqual([
      strategiesKeys.proposals(PROJECT),
    ]);
  });

  it("AC-5 useDecideStrategyProposal calls POST /v1/strategies/proposals/sp-1 on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useDecideStrategyProposal(), { id: "sp-1", body: {"decision": "approve"} });
    expect(done.result).toMatchObject({"id": "sp-1"});
    expect(done.invalidated).toEqual([
      strategiesKeys.proposal(PROJECT, "sp-1"),
      strategiesKeys.proposals(PROJECT),
      strategiesKeys.list(PROJECT),
    ]);
  });

});
