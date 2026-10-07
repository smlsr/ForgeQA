import { readFileSync } from "node:fs";
import { Hono } from "hono";
import { parse } from "yaml";

const specPath = new URL("../openapi.yaml", import.meta.url);

// FIXTURE_BUG=1 simulates the bug/rename-total branch: the Order field `total` becomes `amount`
// in both the responses and the served OpenAPI document, a breaking change for every client.
export function openapi(bug = false) {
  const spec = parse(readFileSync(specPath, "utf8"));
  if (bug) {
    const order = spec.components.schemas.Order;
    order.properties = Object.fromEntries(
      Object.entries(order.properties).map(([k, v]) => [k === "total" ? "amount" : k, v]),
    );
    order.required = order.required.map((k) => (k === "total" ? "amount" : k));
  }
  return spec;
}

export function createApp({ bug = process.env.FIXTURE_BUG === "1" } = {}) {
  const orders = new Map([["o-1", { id: "o-1", item: "pen", total: 1.5 }]]);
  const view = (o) => (bug ? { id: o.id, item: o.item, amount: o.total } : o);
  const app = new Hono();

  app.get("/healthz", (c) => c.json({ status: "ok" }));
  app.get("/openapi.json", (c) => c.json(openapi(bug)));
  app.get("/orders", (c) => c.json([...orders.values()].map(view)));
  app.get("/orders/:id", (c) => {
    const o = orders.get(c.req.param("id"));
    return o ? c.json(view(o)) : c.json({ code: "not_found", message: "order not found" }, 404);
  });
  app.post("/orders", async (c) => {
    const body = await c.req.json().catch(() => ({}));
    if (typeof body.item !== "string" || body.item === "" || typeof body.total !== "number" || body.total < 0) {
      return c.json({ code: "invalid", message: "item and a non-negative total are required" }, 422);
    }
    const o = { id: `o-${orders.size + 1}`, item: body.item, total: body.total };
    orders.set(o.id, o);
    return c.json(view(o), 201);
  });
  return app;
}
