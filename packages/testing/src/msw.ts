import { setupServer, type SetupServer } from "msw/node";
import { afterAll, afterEach, beforeAll } from "vitest";
import { createHandlers } from "./handlers/all";
import { createState, type MockOptions, type MockState } from "./state";

export interface MswHarness {
  server: SetupServer;
  state: MockState;
}

export interface SetupMswOptions extends MockOptions {
  /** `error` (default) fails a test that calls an endpoint no handler mirrors. */
  onUnhandledFrame?: "error" | "warn" | "bypass";
}

/**
 * Starts the shared handlers for one Vitest file: listens before all tests, resets seeded state after
 * each, and fails a test whose mock responses broke a contract schema.
 */
export function setupMsw(options: SetupMswOptions = {}): MswHarness {
  const state = createState(options);
  const server = setupServer(...createHandlers(state));
  beforeAll(() => {
    server.listen({ onUnhandledFrame: options.onUnhandledFrame ?? "error" });
  });
  afterEach(() => {
    server.resetHandlers();
    const violations = state.violations;
    state.reset();
    if (violations.length > 0) {
      throw new Error(`mock responses broke the contract:\n${violations.map((line) => `  - ${line}`).join("\n")}`);
    }
  });
  afterAll(() => {
    server.close();
  });
  return { server, state };
}
