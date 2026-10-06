// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  memoryKeys,
  useConfirmMemoryEntry,
  useCreateMemoryEntry,
  useDeleteMemoryEntry,
  useImportMemory,
  useMemory,
  useMemoryEntries,
  useMemoryRender,
  useSyncMemory,
  useUpdateMemoryEntry,
  useWriteMemory,
} from "./memory";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

const msw = setupMsw();

describe("memory api", () => {
  it("AC-4 every memory key starts with the project id and the resource name", () => {
    expectProjectScoped(memoryKeys, "memory");
  });

  it("AC-5 useMemory reads /v1/memory through the shared handlers", async () => {
    const data = await queryData(() => useMemory());
    expect(data).toMatchObject({});
  });

  it("AC-5 useMemoryEntries reads /v1/memory/entries through the shared handlers", async () => {
    const data = await queryData(() => useMemoryEntries());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useMemoryRender reads /v1/memory/render through the shared handlers", async () => {
    const data = await queryData(() => useMemoryRender());
    expect(data).toMatchObject({});
  });

  it("AC-5 useWriteMemory calls POST /v1/memory with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/memory", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "me-9"}, { status: 201 });
      }),
    );
    const done = await runMutation(() => useWriteMemory(), {"text": "Checkout uses SSO"});
    expect(done.result).toEqual({"id": "me-9"});
    expect(seen?.body).toEqual({"text": "Checkout uses SSO"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useCreateMemoryEntry calls POST /v1/memory/entries on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useCreateMemoryEntry(), {"text": "Staging resets nightly", "kind": "fact"});
    expect(done.result).toMatchObject({"text": "Staging resets nightly"});
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useUpdateMemoryEntry calls PUT /v1/memory/entries/me-1 and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.put("*/v1/memory/entries/me-1", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "me-1"}, { status: 200 });
      }),
    );
    const done = await runMutation(() => useUpdateMemoryEntry(), { id: "me-1", body: {"text": "Staging resets at 02:00"} });
    expect(done.result).toEqual({"id": "me-1"});
    expect(seen?.body).toEqual({"text": "Staging resets at 02:00"});
    expect(seen?.key).toBeNull();
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useDeleteMemoryEntry calls DELETE /v1/memory/entries/me-1 on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useDeleteMemoryEntry(), { id: "me-1" });
    expect(done.result).toBeUndefined();
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useConfirmMemoryEntry calls POST /v1/memory/entries/me-2/confirm on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useConfirmMemoryEntry(), { id: "me-2", body: {"decision": "confirm"} });
    expect(done.result).toBeTruthy();
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useImportMemory calls POST /v1/memory/import with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/memory/import", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "job-1"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useImportMemory(), undefined);
    expect(done.result).toEqual({"id": "job-1"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

  it("AC-5 useSyncMemory calls POST /v1/memory/sync with an Idempotency-Key and invalidates its keys", async () => {
    let seen: { key: string | null; body: unknown } | undefined;
    msw.server.use(
      http.post("*/v1/memory/sync", async ({ request }) => {
        const text = await request.text();
        seen = { key: request.headers.get("Idempotency-Key"), body: text === "" ? undefined : (JSON.parse(text) as unknown) };
        return HttpResponse.json({"id": "job-2"}, { status: 202 });
      }),
    );
    const done = await runMutation(() => useSyncMemory(), {"direction": "push"});
    expect(done.result).toEqual({"id": "job-2"});
    expect(seen?.body).toEqual({"direction": "push"});
    expect(seen?.key).toMatch(/^[0-9a-f-]{36}$/);
    expect(done.invalidated).toEqual([
      memoryKeys.all(PROJECT),
    ]);
  });

});
