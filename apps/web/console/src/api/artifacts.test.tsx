// @vitest-environment jsdom
import { setupMsw } from "@forge-qa/testing/msw";
import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import {
  artifactsKeys,
  useRunArtifacts,
} from "./artifacts";
import { expectProjectScoped, queryData } from "./test/harness";

const msw = setupMsw();

describe("artifacts api", () => {
  it("AC-4 every artifacts key starts with the project id and the resource name", () => {
    expectProjectScoped(artifactsKeys, "artifacts");
  });

  it("AC-5 useRunArtifacts parses /v1/runs/run-1/artifacts and forwards the filter", async () => {
    let seen: URL | undefined;
    msw.server.use(
      http.get("*/v1/runs/run-1/artifacts", ({ request }) => {
        seen = new URL(request.url);
        return HttpResponse.json({"items": [{"id": "x-1"}], "nextCursor": null});
      }),
    );
    const data = await queryData(() => useRunArtifacts("run-1", { q: "1" }));
    expect(data).toMatchObject({"items": [{"id": "x-1"}], "nextCursor": null});
    expect(seen?.pathname).toBe("/v1/runs/run-1/artifacts");
    expect(seen?.searchParams.get("q")).toBe("1");
  });

});
