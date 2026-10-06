import { getHealthzResponse, getReadyzResponse } from "@forge-qa/contracts/health";
import { defineRoutes } from "../kit";
import type { MockState } from "../state";

export function healthHandlers(state: MockState) {
  return defineRoutes(state, [
    { method: "get", path: "/healthz", op: "getHealthz", access: "public", schema: getHealthzResponse, handle: () => ({ body: { status: "ok" } }) },
    {
      method: "get",
      path: "/readyz",
      op: "getReadyz",
      access: "public",
      schema: getReadyzResponse,
      handle: () => ({ body: { status: "ok", checks: {} } }),
    },
    {
      method: "get",
      path: "/v1/version",
      op: "getVersion",
      access: "public",
      handle: () => ({ body: { version: "0.0.0-mock", commit: "mock" } }),
    },
  ]);
}
