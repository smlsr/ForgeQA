// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  tenantsKeys,
  useCreateTenant,
  useTenants,
} from "./tenants";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("tenants api", () => {
  it("AC-4 every tenants key starts with the project id and the resource name", () => {
    expectProjectScoped(tenantsKeys, "tenants");
  });

  it("AC-5 useTenants reads /v1/tenants through the shared handlers", async () => {
    const data = await queryData(() => useTenants());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useCreateTenant calls POST /v1/tenants with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    const created = { id: "t-acme", name: "Acme", createdAt: "2026-10-06T09:00:00Z" };
    msw.server.use(
      http.post("*/v1/tenants", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json(created, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateTenant(), {name: "Acme"});
    expect(done.result).toEqual(created);
    expect(seen?.body).toEqual({name: "Acme"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      tenantsKeys.list(PROJECT),
    ]);
  });


  it("AC-5 a tenant administrator is refused by the shared handlers with a Forbidden error", async () => {
    await expect(runMutation(() => useCreateTenant(), { name: "Acme" })).rejects.toMatchObject({ kind: "Forbidden", status: 403 });
  });
});
