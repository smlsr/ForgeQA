import { parse } from "@forge-qa/contracts/parse";
import { http, HttpResponse, type RequestHandler } from "msw";
import type { z, ZodType } from "zod";
import { ApiFailure, badRequest, forbidden, notFound, unauthorized } from "./failure";
import type { SeedToken } from "./seed";
import type { MockState } from "./state";

export type Method = "get" | "post" | "put" | "patch" | "delete";

/**
 * Who may call a route.
 * - `public`: nobody is checked.
 * - `tenant`: a valid token; `scopeIds` are every project the token reaches.
 * - `project`: a valid token and an `X-Forge-Project` header the token reaches (list and create routes).
 * - `by-id`: a valid token; the header is optional but, when sent, must be reachable (read-by-id routes).
 * - `admin`: `tenant`, and the token holds an administrator role.
 */
export type Access = "public" | "tenant" | "project" | "by-id" | "admin";

export interface Ctx {
  state: MockState;
  request: Request;
  url: URL;
  params: Record<string, string>;
  token: SeedToken | undefined;
  /** The project of the request: the header for `project`, the header or empty for `by-id`. */
  projectId: string;
  /** Project ids this request may see: the header project when sent, else everything the token reaches. */
  scopeIds: string[];
  /** Parses the JSON body with a contract schema; a mismatch is a 400 that names every path. */
  input<S extends ZodType>(schema: S): Promise<z.output<S>>;
  /** Whether a row belongs to a project this request may see. */
  inScope(row: { projectId: string }): boolean;
}

export interface Route {
  method: Method;
  /** OpenAPI path, for example `/v1/runs/{id}`. */
  path: string;
  access: Access;
  /** Operation id or `METHOD path`, named in contract-violation reports. */
  op?: string;
  /** Contract schema of the success body. */
  schema?: ZodType;
  /** Success status of the contract; 200 when omitted. */
  status?: number;
  /** List routes answer `?scenario=empty` with an empty page. */
  list?: boolean;
  /** Writes are refused for tokens that only hold the `viewer` role. Default: every non-GET route. */
  write?: boolean;
  /** Replies with a prebuilt response (streams) or a body for the contract status. */
  handle(ctx: Ctx): Response | { status?: number; body?: unknown } | Promise<Response | { status?: number; body?: unknown }>;
}

const ADMIN_ROLES = new Set(["platform_admin", "tenant_admin", "project_admin"]);
const SCENARIOS = new Set(["403", "500", "empty", "slow"]);

export function errorResponse(failure: ApiFailure): Response {
  return HttpResponse.json({ code: failure.code, message: failure.message }, { status: failure.status });
}

function toMswPath(path: string): string {
  return `*${path.replace(/\{([^}]+)\}/g, ":$1")}`;
}

function bearerOf(request: Request): string | undefined {
  const header = request.headers.get("Authorization");
  const match = header === null ? null : /^Bearer\s+(\S+)$/i.exec(header);
  return match?.[1];
}

function authenticate(state: MockState, request: Request): SeedToken {
  const bearer = bearerOf(request);
  if (bearer === undefined) throw unauthorized("missing bearer token");
  const token = state.findToken(bearer);
  if (token === undefined || token.expired === true) throw unauthorized("invalid or expired token");
  return token;
}

function resolveScope(
  route: Route,
  state: MockState,
  request: Request,
  token: SeedToken | undefined,
): { projectId: string; scopeIds: string[] } {
  if (token === undefined || route.access === "public") return { projectId: "", scopeIds: [] };
  const accessible = state.accessibleProjects(token);
  const header = request.headers.get("X-Forge-Project");
  if (route.access === "project") {
    if (header === null || header === "") throw badRequest("X-Forge-Project header is required");
    if (!accessible.includes(header)) throw notFound("project not found");
    return { projectId: header, scopeIds: [header] };
  }
  if (route.access === "by-id" && header !== null && header !== "") {
    // The resource message is applied by the handler's own lookup; an unreachable header scopes to nothing.
    return accessible.includes(header) ? { projectId: header, scopeIds: [header] } : { projectId: header, scopeIds: [] };
  }
  return { projectId: "", scopeIds: accessible };
}

function checkRole(route: Route, token: SeedToken | undefined, method: Method): void {
  if (token === undefined) return;
  if (route.access === "admin" && !token.roles.some((role) => ADMIN_ROLES.has(role))) {
    throw forbidden("administrator role required");
  }
  const write = route.write ?? method !== "get";
  if (write && token.roles.every((role) => role === "viewer")) throw forbidden("viewers cannot change data");
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function contractBody(route: Route, state: MockState, status: number, body: unknown): Response {
  if (route.schema !== undefined && status >= 200 && status < 300) {
    const checked = parse(route.schema, body);
    if (!checked.ok) {
      const message = `${route.op ?? `${route.method.toUpperCase()} ${route.path}`}: ${checked.error.message}`;
      state.violations.push(message);
      return HttpResponse.json({ code: "mock_contract_violation", message }, { status: 500 });
    }
  }
  if (status === 204) return new HttpResponse(null, { status });
  return HttpResponse.json(body as never, { status });
}

/** One MSW handler: auth, project scope, scenario switch, the route logic, then contract validation of the answer. */
export function defineRoute(state: MockState, route: Route): RequestHandler {
  return http[route.method](toMswPath(route.path), async ({ request, params }) => {
    const url = new URL(request.url);
    try {
      const token = route.access === "public" ? undefined : authenticate(state, request);
      const scope = resolveScope(route, state, request, token);
      checkRole(route, token, route.method);

      const scenario = url.searchParams.get("scenario");
      if (scenario !== null && !SCENARIOS.has(scenario)) throw badRequest(`unknown scenario ${scenario}`);
      if (scenario === "403") throw forbidden("scenario: forbidden");
      if (scenario === "500") throw new ApiFailure(500, "internal", "scenario: internal error");
      if (scenario === "empty" && route.list === true) {
        return contractBody(route, state, route.status ?? 200, { items: [], nextCursor: null });
      }
      if (scenario === "slow") await sleep(state.options.slowMs);

      const ctx: Ctx = {
        state,
        request,
        url,
        params: Object.fromEntries(Object.entries(params).map(([key, value]) => [key, String(value)])),
        token,
        projectId: scope.projectId,
        scopeIds: scope.scopeIds,
        async input(schema) {
          let raw: unknown;
          try {
            const text = await request.text();
            raw = text.length === 0 ? {} : (JSON.parse(text) as unknown);
          } catch {
            throw badRequest("request body must be valid JSON");
          }
          const parsed = parse(schema, raw);
          if (!parsed.ok) throw badRequest(parsed.error.message);
          return parsed.value as never;
        },
        inScope: (row) => scope.scopeIds.includes(row.projectId),
      };
      const reply = await route.handle(ctx);
      if (reply instanceof Response) return reply;
      return contractBody(route, state, reply.status ?? route.status ?? 200, reply.body);
    } catch (thrown) {
      if (thrown instanceof ApiFailure) return errorResponse(thrown);
      throw thrown;
    }
  });
}

export function defineRoutes(state: MockState, routes: readonly Route[]): RequestHandler[] {
  return routes.map((route) => defineRoute(state, route));
}
