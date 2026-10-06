import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import reactCompiler from "babel-plugin-react-compiler";
import type { PluginOption, ProxyOptions, UserConfig } from "vite";

type RouterPluginOptions = NonNullable<Parameters<typeof tanstackRouter>[0]>;

export interface OtlpProxyOptions {
  /** Path the browser exporter posts to. */
  path?: string;
  /** OTLP/HTTP endpoint of the collector. */
  target?: string;
}

export interface ForgeQaAppOptions {
  /** Enable the TanStack Router plugin. `true` uses the defaults; pass options to override them. */
  router?: boolean | RouterPluginOptions;
  /** Dev server port. Defaults to the port of QA_CONSOLE_ADDR, then 3100. */
  port?: number;
  /** Forward browser OTLP/HTTP spans to the collector in dev. `false` turns the proxy off. */
  otlpProxy?: OtlpProxyOptions | false;
  /** Build output directory, relative to the app root. */
  outDir?: string;
  /** Extra plugins, appended after the React plugin. */
  plugins?: PluginOption[];
}

const DEFAULT_PORT = 3100;
const DEFAULT_OTLP_PATH = "/otlp";
const DEFAULT_OTLP_TARGET = "http://localhost:4318";

/** Reads the port out of a listen address such as ":3100" or "0.0.0.0:3100". */
export function portFromAddr(addr: string | undefined): number | undefined {
  const match = /:(\d{1,5})$/.exec(addr?.trim() ?? "");
  if (!match?.[1]) return undefined;
  const port = Number(match[1]);
  return port > 0 && port < 65536 ? port : undefined;
}

function otlpProxy(options: OtlpProxyOptions): Record<string, ProxyOptions> {
  const path = options.path ?? DEFAULT_OTLP_PATH;
  return {
    [path]: {
      target: options.target ?? DEFAULT_OTLP_TARGET,
      changeOrigin: true,
      rewrite: (requestPath) => requestPath.slice(path.length) || "/",
    },
  };
}

/**
 * Vite config shared by every FORGE-QA web app and, later, a WXT extension.
 * The React Compiler stays on: components do not need manual memoisation.
 */
export function forgeQaApp(options: ForgeQaAppOptions = {}): UserConfig {
  const plugins: PluginOption[] = [];
  if (options.router) {
    const routerOptions = options.router === true ? {} : options.router;
    plugins.push(tanstackRouter({ target: "react", autoCodeSplitting: true, ...routerOptions }));
  }
  plugins.push(react({ babel: { plugins: [[reactCompiler, {}]] } }));
  plugins.push(...(options.plugins ?? []));

  const port = options.port ?? portFromAddr(process.env["QA_CONSOLE_ADDR"]) ?? DEFAULT_PORT;
  const proxy = options.otlpProxy === false ? undefined : otlpProxy(options.otlpProxy ?? {});

  return {
    plugins,
    envPrefix: "VITE_",
    server: { port, strictPort: true, ...(proxy ? { proxy } : {}) },
    preview: { port, strictPort: true },
    build: {
      target: "es2023",
      sourcemap: true,
      ...(options.outDir ? { outDir: options.outDir, emptyOutDir: true } : {}),
    },
  };
}
