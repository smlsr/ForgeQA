import { createStore, type Store } from "./fixtures/store";
import { loadSeed, type Seed, type SeedOptions, type SeedToken } from "./seed";

export interface MockOptions extends SeedOptions {
  /** Delay of `?scenario=slow`, in milliseconds. */
  slowMs?: number;
}

export interface IdempotentReply {
  fingerprint: string;
  status: number;
  body: unknown;
}

/**
 * The seeded, resettable world behind the handlers. Handlers read `state.store` on every request,
 * never a cached reference, so `reset()` takes effect for the next call.
 */
export interface MockState {
  readonly seed: Seed;
  store: Store;
  readonly options: { slowMs: number };
  /** Mock responses that failed their contract schema; every test that calls a route asserts it stays empty. */
  violations: string[];
  idempotency: Map<string, IdempotentReply>;
  reset(): void;
  nextId(prefix: string): string;
  findToken(bearer: string): SeedToken | undefined;
  /** Project ids a token may read: its own list, or every project of its tenant for a tenant-wide token. */
  accessibleProjects(token: SeedToken): string[];
}

export function createState(options: MockOptions = {}): MockState {
  const seed = loadSeed(options);
  const counters = new Map<string, number>();
  const state: MockState = {
    seed,
    store: createStore(seed),
    options: { slowMs: options.slowMs ?? 1500 },
    violations: [],
    idempotency: new Map(),
    reset() {
      state.store = createStore(seed);
      state.violations = [];
      state.idempotency = new Map();
      counters.clear();
    },
    nextId(prefix) {
      const next = (counters.get(prefix) ?? 0) + 1;
      counters.set(prefix, next);
      return `${prefix}-new-${next}`;
    },
    findToken: (bearer) => seed.tokens.find((token) => token.token === bearer),
    accessibleProjects(token) {
      const tenantProjects = state.store.projects.filter((project) => project.tenantId === token.tenantId);
      if (token.projectIds.length === 0) return tenantProjects.map((project) => project.id);
      return tenantProjects.filter((project) => token.projectIds.includes(project.id)).map((project) => project.id);
    },
  };
  return state;
}
