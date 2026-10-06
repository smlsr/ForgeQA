import { DEFAULT_PORT, startServer } from "./listen";

const port = Number(process.env.MOCK_API_PORT ?? DEFAULT_PORT);
const slowMs = process.env.MOCK_API_SLOW_MS === undefined ? undefined : Number(process.env.MOCK_API_SLOW_MS);
const corsOrigins = process.env.MOCK_API_CORS_ORIGINS?.split(",").map((origin) => origin.trim());

const listening = await startServer({
  port,
  ...(slowMs === undefined ? {} : { slowMs }),
  ...(corsOrigins === undefined ? {} : { corsOrigins }),
});
console.log(`mock-api listening on http://127.0.0.1:${listening.port} (POST /__reset restores the seed)`);

for (const signal of ["SIGINT", "SIGTERM"] as const) {
  process.once(signal, () => {
    void listening.close().finally(() => process.exit(0));
  });
}
