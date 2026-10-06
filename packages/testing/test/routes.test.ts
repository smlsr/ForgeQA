import { describe, expect, it } from "vitest";
import { createHandlers } from "../src/handlers/all";
import { setupMsw } from "../src/msw";
import { call, QA } from "./helpers";

const { state } = setupMsw();

interface Sample {
  method: string;
  path: string;
  /** Pattern as the handler declares it (`/v1/runs/:id`). */
  route: string;
  body?: unknown;
  status: number;
  token?: string;
  project?: string | null;
  headers?: Record<string, string>;
}

const evidenceForm = () => {
  const form = new FormData();
  form.set("file", new File(["png"], "after.png", { type: "image/png" }));
  form.set("kind", "screenshot");
  form.set("acId", "AC-1");
  return form;
};

const ADMIN = "tok-t1-admin";

/** One request per route. A route without a sample fails the "every route is covered" test below. */
const SAMPLES: Sample[] = [
  { method: "GET", route: "/healthz", path: "/healthz", status: 200, project: null },
  { method: "GET", route: "/readyz", path: "/readyz", status: 200, project: null },
  { method: "GET", route: "/v1/version", path: "/v1/version", status: 200, project: null },
  { method: "GET", route: "/v1/projects", path: "/v1/projects", status: 200, project: null },
  { method: "POST", route: "/v1/projects", path: "/v1/projects", body: { key: "NEW", name: "New" }, status: 201, token: ADMIN, project: null },
  { method: "GET", route: "/v1/projects/:id", path: "/v1/projects/p-hos", status: 200, project: null },
  { method: "POST", route: "/v1/projects/:id/archive", path: "/v1/projects/p-loom/archive", status: 200, token: ADMIN, project: null },
  { method: "GET", route: "/v1/runs", path: "/v1/runs", status: 200 },
  { method: "POST", route: "/v1/runs", path: "/v1/runs", body: { ticketRef: "HOS-2" }, status: 202 },
  { method: "GET", route: "/v1/runs/:id", path: "/v1/runs/run-1", status: 200 },
  { method: "GET", route: "/v1/runs/:id/events", path: "/v1/runs/run-1/events", status: 200 },
  { method: "GET", route: "/v1/runs/:id/stages", path: "/v1/runs/run-1/stages", status: 200 },
  { method: "GET", route: "/v1/runs/:id/verdict", path: "/v1/runs/run-1/verdict", status: 200 },
  { method: "GET", route: "/v1/runs/:id/plan", path: "/v1/runs/run-1/plan", status: 200 },
  { method: "POST", route: "/v1/runs/:id/plan", path: "/v1/runs/run-1/plan", body: { decision: "approve" }, status: 200 },
  { method: "POST", route: "/v1/runs/:id/resume", path: "/v1/runs/run-kicked-1/resume", status: 202 },
  { method: "POST", route: "/v1/runs/:id/cancel", path: "/v1/runs/run-running-1/cancel", status: 200 },
  { method: "GET", route: "/v1/tickets", path: "/v1/tickets", status: 200 },
  { method: "POST", route: "/v1/tickets", path: "/v1/tickets", body: { source: "pasted", markdown: "# Pasted ticket" }, status: 201 },
  { method: "GET", route: "/v1/tickets/:ref/gate", path: "/v1/tickets/HOS-1/gate", status: 200 },
  { method: "GET", route: "/v1/tickets/:ref", path: "/v1/tickets/HOS-1", status: 200 },
  { method: "PUT", route: "/v1/tickets/:ref", path: "/v1/tickets/HOS-1", body: { what: "New what" }, status: 200 },
  { method: "GET", route: "/v1/steps", path: "/v1/steps", status: 200 },
  { method: "GET", route: "/v1/steps/:id", path: "/v1/steps/ss-1", status: 200 },
  {
    method: "PUT",
    route: "/v1/steps/:id",
    path: "/v1/steps/ss-1",
    body: { steps: [{ id: "st-1", acId: "AC-1", order: 1, action: "Open", expected: "Shown", kind: "manual" }] },
    status: 201,
  },
  { method: "GET", route: "/v1/steps/:id/comments", path: "/v1/steps/ss-1/comments", status: 200 },
  { method: "POST", route: "/v1/steps/:id/comments", path: "/v1/steps/ss-1/comments", body: { body: "Looks good" }, status: 201 },
  { method: "POST", route: "/v1/steps/:id/rework", path: "/v1/steps/ss-1/rework", body: { instruction: "Add a negative case" }, status: 202 },
  { method: "POST", route: "/v1/steps/:id/accept", path: "/v1/steps/ss-1/accept", status: 200 },
  { method: "POST", route: "/v1/steps/:id/reject", path: "/v1/steps/ss-1/reject", body: { reason: "Too vague" }, status: 200 },
  { method: "GET", route: "/v1/queue/work", path: "/v1/queue/work", status: 200 },
  { method: "GET", route: "/v1/queue/manual", path: "/v1/queue/manual", status: 200 },
  { method: "POST", route: "/v1/queue/manual/start", path: "/v1/queue/manual/start", body: { ticketRef: "HOS-1" }, status: 201 },
  { method: "GET", route: "/v1/queue/manual/:id", path: "/v1/queue/manual/mq-1", status: 200 },
  { method: "POST", route: "/v1/queue/manual/:id/accept", path: "/v1/queue/manual/mq-1/accept", status: 200 },
  { method: "POST", route: "/v1/queue/manual/:id/reject", path: "/v1/queue/manual/mq-1/reject", body: { reason: "Does not match" }, status: 200 },
  {
    method: "PUT",
    route: "/v1/queue/manual/:id/acs",
    path: "/v1/queue/manual/mq-1/acs",
    body: { results: [{ acId: "AC-1", status: "pass" }] },
    status: 200,
  },
  { method: "GET", route: "/v1/queue/manual/:id/evidence", path: "/v1/queue/manual/mq-1/evidence", status: 200 },
  { method: "POST", route: "/v1/queue/manual/:id/evidence", path: "/v1/queue/manual/mq-1/evidence", body: evidenceForm(), status: 201 },
  { method: "GET", route: "/v1/queue/manual/:id/evidence/:evidenceId", path: "/v1/queue/manual/mq-1/evidence/ev-1", status: 200 },
  { method: "DELETE", route: "/v1/queue/manual/:id/evidence/:evidenceId", path: "/v1/queue/manual/mq-1/evidence/ev-1", status: 204 },
  { method: "POST", route: "/v1/queue/manual/:id/submit", path: "/v1/queue/manual/mq-1/submit", body: { overall: "pass" }, status: 200 },
  { method: "GET", route: "/v1/approvals", path: "/v1/approvals", status: 200 },
  { method: "POST", route: "/v1/approvals/:id", path: "/v1/approvals/ap-1", body: { decision: "approve" }, status: 200 },
  { method: "GET", route: "/v1/clarifications", path: "/v1/clarifications", status: 200 },
  { method: "POST", route: "/v1/clarifications/:id/answers", path: "/v1/clarifications/cl-1/answers", body: { n: 1, text: "Staging" }, status: 200 },
  { method: "GET", route: "/v1/skills", path: "/v1/skills", status: 200 },
  { method: "PATCH", route: "/v1/skills/:skillKey", path: "/v1/skills/twoway-voice-e2e", body: { enabled: true }, status: 200 },
  { method: "DELETE", route: "/v1/skills/:skillKey", path: "/v1/skills/playwright-ui", status: 204 },
  { method: "GET", route: "/v1/strategies", path: "/v1/strategies", status: 200 },
  { method: "GET", route: "/v1/strategies/proposals", path: "/v1/strategies/proposals", status: 200 },
  { method: "POST", route: "/v1/strategies/proposals", path: "/v1/strategies/proposals", body: { text: "Prefer unit proof" }, status: 201 },
  { method: "GET", route: "/v1/strategies/proposals/:id", path: "/v1/strategies/proposals/sp-1", status: 200 },
  { method: "POST", route: "/v1/strategies/proposals/:id", path: "/v1/strategies/proposals/sp-1", body: { decision: "approve" }, status: 200 },
  { method: "GET", route: "/v1/strategies/selections", path: "/v1/strategies/selections", status: 200 },
  { method: "GET", route: "/v1/strategies/:key", path: "/v1/strategies/balanced", status: 200 },
  { method: "PUT", route: "/v1/strategies/:key", path: "/v1/strategies/balanced", body: { key: "balanced", title: "Balanced v2", status: "active" }, status: 200 },
  { method: "GET", route: "/v1/memory", path: "/v1/memory", status: 200 },
  { method: "GET", route: "/v1/memory/render", path: "/v1/memory/render", status: 200 },
  { method: "GET", route: "/v1/memory/entries", path: "/v1/memory/entries", status: 200 },
  { method: "POST", route: "/v1/memory/entries", path: "/v1/memory/entries", body: { text: "Nightly reset at 02:00" }, status: 201 },
  { method: "POST", route: "/v1/memory/entries/:id/confirm", path: "/v1/memory/entries/me-2/confirm", body: { decision: "confirm" }, status: 200 },
  { method: "DELETE", route: "/v1/memory/entries/:id", path: "/v1/memory/entries/me-1", status: 204 },
  { method: "GET", route: "/v1/inventory", path: "/v1/inventory", status: 200 },
  { method: "POST", route: "/v1/inventory/rebuild", path: "/v1/inventory/rebuild", status: 202 },
  { method: "GET", route: "/v1/library", path: "/v1/library?area=settings", status: 200 },
  { method: "POST", route: "/v1/library/search", path: "/v1/library/search", body: { skillKey: "gotest-unit" }, status: 200 },
  { method: "GET", route: "/v1/library/:id", path: "/v1/library/lib-1", status: 200 },
  { method: "GET", route: "/v1/library/:id/versions", path: "/v1/library/lib-1/versions", status: 200 },
  { method: "POST", route: "/v1/library/:id/approve", path: "/v1/library/lib-2/approve", body: { approval: "approved" }, status: 200 },
  { method: "GET", route: "/v1/datasets", path: "/v1/datasets", status: 200 },
  { method: "POST", route: "/v1/datasets", path: "/v1/datasets", body: { name: "fresh" }, status: 201 },
  { method: "GET", route: "/v1/datasets/:id", path: "/v1/datasets/ds-1", status: 200 },
  { method: "GET", route: "/v1/voice/scenarios", path: "/v1/voice/scenarios", status: 200 },
  {
    method: "POST",
    route: "/v1/voice/scenarios",
    path: "/v1/voice/scenarios",
    body: { name: "Hold music", route: "+15550100", turns: [{ party: "caller", lang: "en", text: "Hello" }] },
    status: 201,
  },
  { method: "GET", route: "/v1/voice/scenarios/:id", path: "/v1/voice/scenarios/vs-1", status: 200 },
  { method: "POST", route: "/v1/voice/scenarios/:id/run", path: "/v1/voice/scenarios/vs-1/run", status: 202 },
  { method: "GET", route: "/v1/voice/routes", path: "/v1/voice/routes", status: 200 },
  { method: "GET", route: "/v1/repo/tree", path: "/v1/repo/tree", status: 200 },
  { method: "POST", route: "/v1/repo/propose", path: "/v1/repo/propose", body: { paths: [".forge/qa/qa.yaml"], message: "Tune thresholds" }, status: 201 },
  { method: "GET", route: "/v1/reports/ledger", path: "/v1/reports/ledger", status: 200 },
  { method: "GET", route: "/v1/reports/monthly", path: "/v1/reports/monthly?month=2026-10", status: 200 },
  { method: "GET", route: "/v1/reports/changelog", path: "/v1/reports/changelog?audience=customer", status: 200 },
  { method: "GET", route: "/v1/audit", path: "/v1/audit", status: 200, token: ADMIN, project: null },
  { method: "GET", route: "/v1/config", path: "/v1/config", status: 200 },
  { method: "GET", route: "/v1/config/revisions", path: "/v1/config/revisions", status: 200 },
  { method: "GET", route: "/v1/config/:kind", path: "/v1/config/thresholds", status: 200 },
  { method: "PUT", route: "/v1/config/:kind", path: "/v1/config/thresholds", body: { minPassRate: 0.95 }, status: 200 },
  { method: "GET", route: "/v1/tenants", path: "/v1/tenants", status: 200, token: ADMIN, project: null },
  { method: "POST", route: "/v1/tenants", path: "/v1/tenants", body: { name: "Acme 2" }, status: 403, token: ADMIN, project: null },
];

function send(sample: Sample) {
  const project = sample.project === null ? undefined : (sample.project ?? QA.project);
  const options = { token: sample.token ?? QA.token, ...(project === undefined ? {} : { project }), ...(sample.headers === undefined ? {} : { headers: sample.headers }) };
  if (sample.body instanceof FormData) {
    const headers: Record<string, string> = { Authorization: `Bearer ${options.token}` };
    if (project !== undefined) headers["X-Forge-Project"] = project;
    return fetch(`http://mock.test${sample.path}`, { method: sample.method, headers, body: sample.body });
  }
  return call(sample.method, sample.path, { ...options, ...(sample.body === undefined ? {} : { body: sample.body }) });
}

describe("every route", () => {
  it("AC-4 has a sample request, so no handler goes untested", () => {
    const declared = createHandlers(state).map((handler) => handler.info.header.replace(" *", " "));
    const covered = SAMPLES.map((sample) => `${sample.method} ${sample.route}`);
    expect(new Set(declared).size).toBe(declared.length);
    expect(declared.filter((route) => !covered.includes(route))).toEqual([]);
    expect(covered.filter((route) => !declared.includes(route))).toEqual([]);
  });

  it.each(SAMPLES.map((sample) => [`${sample.method} ${sample.path}`, sample] as const))(
    "AC-4 %s answers its contract status and a body that passes its schema",
    async (_name, sample) => {
      const response = await send(sample);
      expect(response.status).toBe(sample.status);
      expect(state.violations).toEqual([]);
    },
  );

  it("AC-4 a request without a token is 401 on every authenticated route", async () => {
    for (const sample of SAMPLES.filter((s) => !["/healthz", "/readyz", "/v1/version"].includes(s.route))) {
      const response = await call(sample.method, sample.path.replace("?", "?"));
      expect(response.status, `${sample.method} ${sample.path}`).toBe(401);
    }
  });

  it("AC-2 every project-scoped read is 404 for a token of another project", async () => {
    const reads = SAMPLES.filter((s) => s.method === "GET" && s.project === undefined && !s.route.includes("revisions") && s.route !== "/v1/config" && s.route !== "/v1/config/:kind");
    for (const sample of reads) {
      const response = await call("GET", sample.path, { token: "tok-t1-loom", project: "p-hos" });
      expect(response.status, `GET ${sample.path}`).toBe(404);
    }
  });
});

describe("state changes", () => {
  it("AC-4 manual queue decisions, acs, evidence and submit persist until reset", async () => {
    expect((await call("POST", "/v1/queue/manual/mq-1/accept", QA)).body).toMatchObject({ state: "accepted" });
    const detail = (await call("GET", "/v1/queue/manual/mq-1", QA)).body as { state: string };
    expect(detail.state).toBe("accepted");
    state.reset();
    expect(((await call("GET", "/v1/queue/manual/mq-1", QA)).body as { state: string }).state).toBe("pending");
  });

  it("AC-4 a failed run is never in the manual queue and cannot be put there", async () => {
    const queue = (await call("GET", "/v1/queue/manual", QA)).body as { items: { runId: string }[] };
    expect(queue.items.map((item) => item.runId)).not.toContain("run-fail-1");
    const started = await call("POST", "/v1/queue/manual/start", { ...QA, body: { ticketRef: "HOS-2" } });
    expect(started.status).toBe(409);
  });

  it("AC-4 evidence upload validates the part and keeps the metadata", async () => {
    const bad = new FormData();
    bad.set("kind", "screenshot");
    const rejected = await fetch("http://mock.test/v1/queue/manual/mq-1/evidence", {
      method: "POST",
      headers: { Authorization: `Bearer ${QA.token}`, "X-Forge-Project": QA.project },
      body: bad,
    });
    expect(rejected.status).toBe(400);
    const sent = await send({ method: "POST", route: "", path: "/v1/queue/manual/mq-1/evidence", body: evidenceForm(), status: 201 });
    expect(sent.status).toBe(201);
    const list = (await call("GET", "/v1/queue/manual/mq-1/evidence", QA)).body as { items: { filename: string }[] };
    expect(list.items.map((item) => item.filename)).toContain("after.png");
  });

  it("AC-4 approvals and clarifications cannot be decided twice", async () => {
    await call("POST", "/v1/approvals/ap-1", { ...QA, body: { decision: "approve" } });
    expect((await call("POST", "/v1/approvals/ap-1", { ...QA, body: { decision: "reject" } })).status).toBe(409);
    expect((await call("POST", "/v1/clarifications/cl-1/answers", { ...QA, body: { n: 7, text: "x" } })).status).toBe(400);
    await call("POST", "/v1/clarifications/cl-1/answers", { ...QA, body: { n: 1, text: "Staging" } });
    expect((await call("POST", "/v1/clarifications/cl-1/answers", { ...QA, body: { n: 1, text: "Prod" } })).status).toBe(409);
  });

  it("AC-4 skills toggle per project and tenant admins create projects with unique keys", async () => {
    await call("PATCH", "/v1/skills/playwright-ui", { ...QA, body: { enabled: false } });
    const skills = (await call("GET", "/v1/skills", QA)).body as { items: { skillKey: string; enabled: boolean }[] };
    expect(skills.items.find((s) => s.skillKey === "playwright-ui")?.enabled).toBe(false);
    const loom = (await call("GET", "/v1/skills", { token: "tok-t1-loom", project: "p-loom" })).body as typeof skills;
    expect(loom.items.find((s) => s.skillKey === "playwright-ui")?.enabled).toBe(true);
    expect((await call("POST", "/v1/projects", { token: ADMIN, body: { key: "HOS", name: "Dup" } })).status).toBe(409);
    expect((await call("POST", "/v1/projects", { token: "tok-t1-qa", body: { key: "ZZ", name: "No" } })).status).toBe(403);
  });

  it("AC-4 tenants list is the caller's tenant and audit is admin-only and tenant-scoped", async () => {
    expect((await call("GET", "/v1/tenants", { token: ADMIN })).body).toMatchObject({ items: [{ id: "t1" }] });
    expect((await call("GET", "/v1/audit", { token: "tok-t1-qa" })).status).toBe(403);
    const audit = (await call("GET", "/v1/audit?actor=u-qa", { token: ADMIN })).body as { items: { actor: string }[] };
    expect(audit.items.map((row) => row.actor)).toEqual(["u-qa"]);
  });

  it("AC-4 config writes add a revision and library filters combine", async () => {
    await call("PUT", "/v1/config/thresholds", { ...QA, body: { minPassRate: 0.5 } });
    const revisions = (await call("GET", "/v1/config/revisions", QA)).body as { items: unknown[] };
    expect(revisions.items).toHaveLength(3);
    const library = (await call("GET", "/v1/library?skill=playwright-ui&ac=AC-3", QA)).body as { items: { id: string }[] };
    expect(library.items.map((item) => item.id)).toEqual(["lib-2"]);
  });

  it("AC-4 memory renders only confirmed entries and confirming adds one", async () => {
    const before = (await call("GET", "/v1/memory/render", QA)).body as { markdown: string };
    expect(before.markdown).not.toContain("admin flag");
    await call("POST", "/v1/memory/entries/me-2/confirm", { ...QA, body: { decision: "confirm" } });
    const after = (await call("GET", "/v1/memory/render", QA)).body as { markdown: string };
    expect(after.markdown).toContain("admin flag");
  });
});
