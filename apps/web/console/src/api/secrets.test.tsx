// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  secretsKeys,
  useCreateSecret,
  useDeleteSecret,
  useSecrets,
} from "./secrets";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("secrets api", () => {
  it("AC-4 every secrets key starts with the project id and the resource name", () => {
    expectProjectScoped(secretsKeys, "secrets");
  });

  it("AC-5 useSecrets parses /v1/secrets and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/secrets", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useSecrets({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/secrets");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useCreateSecret calls POST /v1/secrets with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/secrets", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"name": "JIRA_TOKEN"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateSecret(), {"name": "JIRA_TOKEN", "value": "not-a-real-token"});
    expect(done.result).toEqual({"name": "JIRA_TOKEN"});
    expect(seen?.body).toEqual({"name": "JIRA_TOKEN", "value": "not-a-real-token"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      secretsKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useDeleteSecret calls DELETE /v1/secrets/JIRA_TOKEN and invalidates its keys", async () => {
    let called = false;
    msw.server.use(
      http.delete("*/v1/secrets/JIRA_TOKEN", () => {
        called = true;
        return new HttpResponse(null, { status: 204 });
      }),
    );
    const done = await runMutation(() => useDeleteSecret(), { name: "JIRA_TOKEN" });
    expect(called).toBe(true);
    expect(done.invalidated).toEqual([
      secretsKeys.list(PROJECT),
    ]);
  });

});
