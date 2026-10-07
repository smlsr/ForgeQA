import { serve } from "@hono/node-server";
import { createApp } from "./app.js";

const port = Number(process.env.PORT || 3001);
serve({ fetch: createApp().fetch, port, hostname: "0.0.0.0" });
console.log(`api-service listening on :${port}`);
