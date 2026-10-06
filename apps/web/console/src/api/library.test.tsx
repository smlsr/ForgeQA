// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  libraryKeys,
  useApproveLibraryAsset,
  useApproveVerifier,
  useCreateVerifier,
  useLibrary,
  useLibraryAsset,
  useLibraryVersions,
  useSearchLibrary,
  useVerifiers,
} from "./library";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("library api", () => {
  it("AC-4 every library key starts with the project id and the resource name", () => {
    expectProjectScoped(libraryKeys, "library");
  });

  it("AC-5 useLibrary reads /v1/library through the shared handlers", async () => {
    const data = await queryData(() => useLibrary());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useLibraryAsset reads /v1/library/lib-1 through the shared handlers", async () => {
    const data = await queryData(() => useLibraryAsset("lib-1"));
    expect(data).toMatchObject({"id": "lib-1"});
  });

  it("AC-5 useLibraryVersions reads /v1/library/lib-1/versions through the shared handlers", async () => {
    const data = await queryData(() => useLibraryVersions("lib-1"));
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useVerifiers parses /v1/verifiers and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/verifiers", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useVerifiers({ q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/verifiers");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

  it("AC-5 useApproveLibraryAsset calls POST /v1/library/lib-1/approve on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useApproveLibraryAsset(), { id: "lib-1", body: {"approval": "approved"} });
    expect(done.result).toMatchObject({"id": "lib-1"});
    expect(done.invalidated).toEqual([
      libraryKeys.detail(PROJECT, "lib-1"),
      libraryKeys.versions(PROJECT, "lib-1"),
      libraryKeys.list(PROJECT),
    ]);
  });

  it("AC-5 useSearchLibrary calls POST /v1/library/search on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useSearchLibrary(), {"acText": "login"});
    expect(done.result).toBeTruthy();
    expect(done.invalidated).toEqual([]);
  });

  it("AC-5 useCreateVerifier calls POST /v1/verifiers with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/verifiers", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "v-1"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useCreateVerifier(), {"name": "total-matches"});
    expect(done.result).toEqual({"id": "v-1"});
    expect(seen?.body).toEqual({"name": "total-matches"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      libraryKeys.verifiers(PROJECT),
    ]);
  });

  it("AC-5 useApproveVerifier calls POST /v1/verifiers/v-1/approve and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/verifiers/v-1/approve", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "v-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useApproveVerifier(), { id: "v-1" });
    expect(done.result).toEqual({"id": "v-1"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      libraryKeys.verifiers(PROJECT),
    ]);
  });

});
