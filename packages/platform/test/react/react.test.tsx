import { createElement } from "react";
import { renderToString } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { z } from "zod";
import { createAuth, webSessionAdapter } from "../../src/auth";
import { createHttpClient, type HttpClient } from "../../src/http";
import { AuthProvider, HttpClientProvider, useHttp, useSSE, useSession } from "../../src/react";
import { fakeFetch, jsonResponse } from "../helpers";

function client(): HttpClient {
  const net = fakeFetch(() => jsonResponse({}));
  return createHttpClient({ fetch: net.fetch, baseUrl: "https://qa.test", getToken: () => null });
}

function UsesHttp({ expected }: { expected: HttpClient }) {
  return <p>{useHttp() === expected ? "same client" : "other client"}</p>;
}

function Who() {
  const session = useSession();
  return (
    <p>
      {session.status}:{session.projectId ?? "none"}:{"token" in session ? "leak" : "no-token"}
    </p>
  );
}

const Schema = z.object({ stage: z.string() });

function Stream({ enabled }: { enabled: boolean }) {
  const snapshot = useSSE({ path: "/v1/runs/r1/events", schema: Schema, onEvent: () => undefined, enabled });
  return <p>{snapshot.status}</p>;
}

describe("react binding", () => {
  it("useHttp returns the client from HttpClientProvider", () => {
    const c = client();
    const html = renderToString(
      <HttpClientProvider client={c}>
        <UsesHttp expected={c} />
      </HttpClientProvider>,
    );
    expect(html).toContain("same client");
  });

  it("useHttp throws a clear error outside the provider", () => {
    expect(() => renderToString(createElement(UsesHttp, { expected: client() }))).toThrow(
      "useHttp must be used inside HttpClientProvider",
    );
  });

  it("useSession reads the auth state and never exposes the token", async () => {
    const auth = createAuth({ storage: webSessionAdapter({ storage: null }) });
    await auth.setToken({ token: "tok-t1-qa" }, "p-hos");
    const html = renderToString(
      <AuthProvider auth={auth}>
        <Who />
      </AuthProvider>,
    );
    expect(html.replaceAll("<!-- -->", "")).toContain("signed-in:p-hos:no-token");
    expect(html).not.toContain("tok-t1-qa");
  });

  it("useSession throws outside AuthProvider", () => {
    expect(() => renderToString(<Who />)).toThrow("useSession must be used inside AuthProvider");
  });

  it("useSSE renders connecting while enabled and closed while disabled, without opening a stream on the server", () => {
    const net = fakeFetch(() => jsonResponse({}));
    const c = createHttpClient({ fetch: net.fetch, baseUrl: "https://qa.test", getToken: () => null });
    const on = renderToString(
      <HttpClientProvider client={c}>
        <Stream enabled />
      </HttpClientProvider>,
    );
    const off = renderToString(
      <HttpClientProvider client={c}>
        <Stream enabled={false} />
      </HttpClientProvider>,
    );
    expect(on).toContain("connecting");
    expect(off).toContain("closed");
    expect(net.calls).toHaveLength(0);
  });
});
