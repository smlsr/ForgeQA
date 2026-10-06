import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { listOperations, mergeSpecs, normaliseSpec, operationName, resolveSpecFiles, resourceOf, SPEC_FILES } from "../scripts/spec.mjs";

const scratch: string[] = [];
afterEach(() => {
  for (const dir of scratch.splice(0)) rmSync(dir, { recursive: true, force: true });
});

function specFile(name: string, yaml: string) {
  const dir = mkdtempSync(join(tmpdir(), "forge-qa-spec-"));
  scratch.push(dir);
  const path = join(dir, name);
  writeFileSync(path, yaml);
  return { name, path };
}

describe("spec merge and normalisation", () => {
  it("AC-3 reads the four files in the order A-024 merges them", () => {
    expect(SPEC_FILES).toEqual(["forge-qa.yaml", "forge-qa-console.yaml", "forge-qa-manual.yaml", "forge-qa-ext.yaml"]);
    expect(resolveSpecFiles().map((file) => file.name)).toEqual([...SPEC_FILES]);
  });

  it("AC-3 the earlier file wins when two files define the same operation", () => {
    const merged = mergeSpecs([
      specFile("a.yaml", "paths:\n  /v1/x:\n    get: { summary: first, responses: { '200': { description: ok } } }\n"),
      specFile("b.yaml", "paths:\n  /v1/x:\n    get: { summary: second, responses: { '200': { description: ok } } }\n    post: { responses: { '201': { description: ok } } }\n"),
    ]);
    expect(merged.paths["/v1/x"]?.get?.summary).toBe("first");
    expect(merged.paths["/v1/x"]?.post).toBeDefined();
  });

  it("AC-3 conflicting components are an error, not a silent override", () => {
    expect(() =>
      mergeSpecs([
        specFile("a.yaml", "paths: {}\ncomponents:\n  schemas:\n    T: { type: string }\n"),
        specFile("b.yaml", "paths: {}\ncomponents:\n  schemas:\n    T: { type: number }\n"),
      ]),
    ).toThrow(/components.schemas.T conflicts/);
  });

  it("AC-3 normalises what the generator cannot read, without touching the merged input", () => {
    const merged = mergeSpecs([
      specFile(
        "a.yaml",
        [
          "paths:",
          "  /v1/queue/manual/{id}/accept:",
          "    post:",
          "      stray key: null",
          "      responses:",
          "        '201': {}",
          "        '401': { description: 401 }",
          "  /v1/things:",
          "    get:",
          "      operationId: listThings",
          "      responses: { '200': { description: ok, content: { application/json: { schema: { type: array } } } } }",
          "",
        ].join("\n"),
      ),
    ]);
    const before = JSON.stringify(merged);
    const doc = normaliseSpec(merged);
    expect(JSON.stringify(merged)).toBe(before);

    const accept = doc.paths["/v1/queue/manual/{id}/accept"]?.post as unknown as Record<string, unknown> & {
      parameters: unknown[];
      responses: Record<string, { description: string; content?: unknown }>;
    };
    expect(accept.operationId).toBe("postQueueManualByIdAccept");
    expect(accept.tags).toEqual(["manual"]);
    expect("stray key" in accept).toBe(false);
    expect(accept.parameters).toEqual([{ name: "id", in: "path", required: true, schema: { type: "string" } }]);
    expect(Object.keys(accept.responses).sort()).toEqual(["200", "401"]);
    expect(accept.responses["200"]?.content).toEqual({ "application/json": { schema: {} } });
    expect(accept.responses["401"]?.description).toBe("401");
    expect(accept["x-success-status"]).toBe("201");

    const things = doc.paths["/v1/things"]?.get as unknown as { operationId: string; responses: Record<string, { content: { "application/json": { schema: { items: unknown } } } }> };
    expect(things.operationId).toBe("listThings");
    expect(things.responses["200"]?.content["application/json"].schema.items).toEqual({});
  });

  it("AC-3 operation ids are unique and resources follow the path", () => {
    expect(operationName("get", "/v1/runs/{id}/stages")).toBe("getRunsByIdStages");
    expect(operationName("post", "/intake/jira")).toBe("postIntakeJira");
    expect(resourceOf("/v1/queue/manual/{id}")).toBe("manual");
    expect(resourceOf("/v1/queue/work")).toBe("queue");
    expect(resourceOf("/healthz")).toBe("health");
    expect(resourceOf("/intake/github")).toBe("intake");
    const doc = normaliseSpec(mergeSpecs(resolveSpecFiles()));
    const ids = listOperations(doc).map((operation) => operation.operationId);
    expect(new Set(ids).size).toBe(ids.length);
  });
});
