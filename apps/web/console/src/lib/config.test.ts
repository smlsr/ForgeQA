import { describe, expect, it } from "vitest";
import { readConfig } from "./config";

describe("readConfig", () => {
  it("points dev at mock-api and shows fixture tokens", () => {
    expect(readConfig({ DEV: true })).toEqual({ apiBaseUrl: "http://localhost:8787", otlpUrl: undefined, fixtureTokens: true });
  });

  it("uses the same origin in production and hides fixture tokens unless asked", () => {
    expect(readConfig({ DEV: false })).toEqual({ apiBaseUrl: "", otlpUrl: undefined, fixtureTokens: false });
    expect(readConfig({ DEV: false, VITE_FIXTURE_TOKENS: "1" }).fixtureTokens).toBe(true);
  });

  it("reads the API origin and the OTLP URL from VITE_ variables", () => {
    const config = readConfig({ DEV: false, VITE_API_BASE_URL: " https://qa.example ", VITE_OTLP_URL: "/otlp/v1/traces" });
    expect(config.apiBaseUrl).toBe("https://qa.example");
    expect(config.otlpUrl).toBe("/otlp/v1/traces");
  });
});
