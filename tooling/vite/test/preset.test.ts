import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { build, mergeConfig, resolveConfig, type Rollup } from "vite";
import { afterEach, describe, expect, it, vi } from "vitest";
import { forgeQaApp, portFromAddr } from "../src/app.js";

const fixture = join(dirname(fileURLToPath(import.meta.url)), "fixtures", "app");

async function bundle(options: Parameters<typeof forgeQaApp>[0] = {}): Promise<string> {
  const config = mergeConfig(forgeQaApp(options), {
    root: fixture,
    configFile: false,
    logLevel: "silent",
    build: { write: false, sourcemap: false, minify: false },
  });
  const output = (await build(config)) as Rollup.RollupOutput;
  return output.output
    .filter((chunk): chunk is Rollup.OutputChunk => chunk.type === "chunk")
    .map((chunk) => chunk.code)
    .join("\n");
}

afterEach(() => {
  vi.unstubAllEnvs();
});

describe("vite preset", () => {
  it("AC-4 builds a React app with the React Compiler on", async () => {
    const code = await bundle();

    expect(code).toContain("react.memo_cache_sentinel");
  });

  it("AC-4 loads the TanStack Router plugin only when asked", async () => {
    const without = await resolveConfig(
      mergeConfig(forgeQaApp(), { root: fixture, configFile: false, logLevel: "silent" }),
      "serve",
    );
    const withRouter = await resolveConfig(
      mergeConfig(forgeQaApp({ router: { routesDirectory: "./src/routes" } }), {
        root: fixture,
        configFile: false,
        logLevel: "silent",
      }),
      "serve",
    );
    const names = (config: typeof without) => config.plugins.map((plugin) => plugin.name);

    expect(names(without).some((name) => name.includes("tanstack"))).toBe(false);
    expect(names(withRouter).some((name) => name.includes("tanstack"))).toBe(true);
  });

  it("AC-4 serves on the QA_CONSOLE_ADDR port and falls back to 3100", () => {
    vi.stubEnv("QA_CONSOLE_ADDR", ":3217");
    expect(forgeQaApp().server?.port).toBe(3217);

    vi.stubEnv("QA_CONSOLE_ADDR", "");
    expect(forgeQaApp().server?.port).toBe(3100);
    expect(forgeQaApp({ port: 4000 }).server?.port).toBe(4000);
  });

  it("AC-4 parses listen addresses", () => {
    expect(portFromAddr(":3100")).toBe(3100);
    expect(portFromAddr("0.0.0.0:8080")).toBe(8080);
    expect(portFromAddr("localhost")).toBeUndefined();
    expect(portFromAddr(":99999")).toBeUndefined();
    expect(portFromAddr(undefined)).toBeUndefined();
  });

  it("AC-4 proxies browser OTLP spans to the collector in dev and can switch it off", () => {
    const proxy = forgeQaApp().server?.proxy?.["/otlp"];

    expect(proxy).toMatchObject({ target: "http://localhost:4318", changeOrigin: true });
    expect((proxy as { rewrite: (path: string) => string }).rewrite("/otlp/v1/traces")).toBe("/v1/traces");
    expect(forgeQaApp({ otlpProxy: false }).server?.proxy).toBeUndefined();
    expect(forgeQaApp({ otlpProxy: { path: "/trace", target: "http://collector:4318" } }).server?.proxy).toHaveProperty(
      "/trace",
    );
  });
});
