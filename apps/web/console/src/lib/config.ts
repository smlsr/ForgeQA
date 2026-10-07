export interface ConsoleConfig {
  /** Origin of qa-api (or mock-api in dev). Empty means same origin. */
  apiBaseUrl: string;
  /** OTLP/HTTP traces URL. Spans are created but not exported when absent. */
  otlpUrl: string | undefined;
  /** Shows the fixture token picker on the sign-in page. */
  fixtureTokens: boolean;
}

type ConsoleEnv = Record<string, string | boolean | undefined>;

const DEV_API_BASE_URL = "http://localhost:8787";

function text(value: string | boolean | undefined): string | undefined {
  return typeof value === "string" && value.trim() !== "" ? value.trim() : undefined;
}

export function readConfig(env: ConsoleEnv): ConsoleConfig {
  const dev = env.DEV === true;
  return {
    apiBaseUrl: text(env["VITE_API_BASE_URL"]) ?? (dev ? DEV_API_BASE_URL : ""),
    otlpUrl: text(env["VITE_OTLP_URL"]),
    fixtureTokens: dev || text(env["VITE_FIXTURE_TOKENS"]) === "1",
  };
}
