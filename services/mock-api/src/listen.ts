import { serve, type ServerType } from "@hono/node-server";
import { createState } from "@forge-qa/testing/state";
import { createApp, DEFAULT_CORS_ORIGINS, type MockApp } from "./app";

export const DEFAULT_PORT = 8787;

export interface Listening extends MockApp {
  server: ServerType;
  port: number;
  close(): Promise<void>;
}

export interface ListenOptions {
  /** 0 picks a free port (tests). */
  port?: number;
  hostname?: string;
  slowMs?: number;
  corsOrigins?: string[];
}

export function startServer(options: ListenOptions = {}): Promise<Listening> {
  const state = createState(options.slowMs === undefined ? {} : { slowMs: options.slowMs });
  const mock = createApp({ state, corsOrigins: options.corsOrigins ?? DEFAULT_CORS_ORIGINS });
  return new Promise((resolve, reject) => {
    const server = serve({ fetch: mock.app.fetch, port: options.port ?? DEFAULT_PORT, hostname: options.hostname ?? "127.0.0.1" }, (info) => {
      resolve({
        ...mock,
        server,
        port: info.port,
        close: () =>
          new Promise<void>((done, fail) => {
            server.close((error) => (error === undefined ? done() : fail(error)));
          }),
      });
    });
    server.once("error", reject);
  });
}
