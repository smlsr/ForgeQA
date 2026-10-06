// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { describe, expect, it } from "vitest";
import {
  datasetsKeys,
  useCreateDataset,
  useDataset,
  useDatasets,
} from "./datasets";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

setupMsw();

describe("datasets api", () => {
  it("AC-4 every datasets key starts with the project id and the resource name", () => {
    expectProjectScoped(datasetsKeys, "datasets");
  });

  it("AC-5 useDatasets reads /v1/datasets through the shared handlers", async () => {
    const data = await queryData(() => useDatasets());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useDataset reads /v1/datasets/ds-1 through the shared handlers", async () => {
    const data = await queryData(() => useDataset("ds-1"));
    expect(data).toMatchObject({"id": "ds-1"});
  });

  it("AC-5 useCreateDataset calls POST /v1/datasets on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useCreateDataset(), {"name": "seed-42", "seed": 42});
    expect(done.result).toMatchObject({"name": "seed-42"});
    expect(done.invalidated).toEqual([
      datasetsKeys.list(PROJECT),
    ]);
  });

});
