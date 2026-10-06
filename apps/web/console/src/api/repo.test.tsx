// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { describe, expect, it } from "vitest";
import {
  repoKeys,
  useProposeRepoChange,
  useRepoTree,
} from "./repo";
import { PROJECT, expectProjectScoped, queryData, runMutation } from "./test/harness";

setupMsw();

describe("repo api", () => {
  it("AC-4 every repo key starts with the project id and the resource name", () => {
    expectProjectScoped(repoKeys, "repo");
  });

  it("AC-5 useRepoTree reads /v1/repo/tree through the shared handlers", async () => {
    const data = await queryData(() => useRepoTree());
    expect(data).toHaveProperty("items");
  });

  it("AC-5 useProposeRepoChange calls POST /v1/repo/propose on the shared handlers and invalidates its keys", async () => {
    const done = await runMutation(() => useProposeRepoChange(), {"paths": [".forge/qa/qa.yaml"], "message": "Raise the retry limit"});
    expect(done.result).toMatchObject({"state": "proposed"});
    expect(done.invalidated).toEqual([
      repoKeys.tree(PROJECT),
    ]);
  });

});
