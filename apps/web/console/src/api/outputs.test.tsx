// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  outputsKeys,
  useRunOutput,
} from "./outputs";
import { expectProjectScoped, queryData } from "./test/harness";

const msw = setupMsw();

describe("outputs api", () => {
  it("AC-4 every outputs key starts with the project id and the resource name", () => {
    expectProjectScoped(outputsKeys, "outputs");
  });

  it("AC-5 useRunOutput parses /v1/outputs/run-1/verdict", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/outputs/run-1/verdict", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"kind": "verdict"});
      }),
    );
    const data = await queryData(() => useRunOutput("run-1", "verdict"));
    expect(data).toMatchObject({"kind": "verdict"});
    expect(seen?.pathname).toBe("/v1/outputs/run-1/verdict");
  });

});
