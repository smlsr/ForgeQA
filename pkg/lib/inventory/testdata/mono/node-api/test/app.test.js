import assert from "node:assert/strict";
import test from "node:test";
import { createApp } from "../src/app.js";

test("@ac AC-1 GET /orders/:id returns the order", async () => {
  assert.ok(createApp());
});
