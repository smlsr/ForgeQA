import assert from "node:assert/strict";
import { existsSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { createApp, openapi } from "../src/app.js";

const app = createApp();
const json = (path, init) => app.request(path, init);

test("@ac AC-1 GET /orders/:id returns the order with a numeric total", async () => {
  const res = await json("/orders/o-1");
  assert.equal(res.status, 200);
  const body = await res.json();
  assert.equal(typeof body.total, "number");
  assert.equal(body.item, "pen");
});

test("@ac AC-2 POST /orders creates an order and 422s a negative total", async () => {
  const ok = await json("/orders", { method: "POST", body: JSON.stringify({ item: "ink", total: 2 }) });
  assert.equal(ok.status, 201);
  const bad = await json("/orders", { method: "POST", body: JSON.stringify({ item: "ink", total: -1 }) });
  assert.equal(bad.status, 422);
  assert.equal((await bad.json()).code, "invalid");
});

test("@ac AC-3 unknown order is a 404 not_found", async () => {
  const res = await json("/orders/nope");
  assert.equal(res.status, 404);
  assert.deepEqual(await res.json(), { code: "not_found", message: "order not found" });
});

test("@ac AC-4 /openapi.json lists total on Order and every path of openapi.yaml", async () => {
  const doc = await (await json("/openapi.json")).json();
  assert.ok(doc.components.schemas.Order.properties.total);
  assert.deepEqual(Object.keys(doc.paths).sort(), ["/orders", "/orders/{id}"]);
});

test("@ac AC-5 the FIXTURE_BUG branch renames total to amount in spec and responses", async () => {
  const spec = openapi(true);
  assert.equal(spec.components.schemas.Order.properties.total, undefined);
  assert.ok(spec.components.schemas.Order.properties.amount);
  const res = await createApp({ bug: true }).request("/orders/o-1");
  assert.equal((await res.json()).amount, 1.5);
});

test("flaky: fails on the first attempt and passes on the retry when FIXTURE_FLAKY=1", { skip: process.env.FIXTURE_FLAKY !== "1" }, () => {
  const marker = join(tmpdir(), "api-service-flaky.marker");
  if (!existsSync(marker)) {
    writeFileSync(marker, "");
    assert.fail("first attempt fails by design; the retry passes");
  }
  rmSync(marker);
});
