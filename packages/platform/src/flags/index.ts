export interface FlagSources {
  /** Parsed `/v1/config` payload. Flags are read from its `flags` object. */
  config?: unknown;
  /** Build-time environment, for example `import.meta.env`. */
  env?: Record<string, unknown>;
  /** Prefix of env variable names. Default `VITE_FLAG_`. */
  envPrefix?: string;
}

export interface Flags {
  has(key: string): boolean;
  bool(key: string, fallback?: boolean): boolean;
  string(key: string, fallback?: string): string;
  number(key: string, fallback?: number): number;
  oneOf<T extends string>(key: string, allowed: readonly T[], fallback: T): T;
}

const TRUE = new Set(["true", "1", "yes", "on"]);
const FALSE = new Set(["false", "0", "no", "off"]);

export function readConfigFlags(payload: unknown): Record<string, unknown> {
  if (typeof payload !== "object" || payload === null) return {};
  const flags = (payload as { flags?: unknown }).flags;
  return typeof flags === "object" && flags !== null && !Array.isArray(flags)
    ? (flags as Record<string, unknown>)
    : {};
}

export function envName(key: string, prefix: string): string {
  return `${prefix}${key.toUpperCase().replace(/[^A-Z0-9]+/g, "_")}`;
}

function toBool(value: unknown): boolean | undefined {
  if (typeof value === "boolean") return value;
  if (value === 1) return true;
  if (value === 0) return false;
  if (typeof value !== "string") return undefined;
  const text = value.trim().toLowerCase();
  if (TRUE.has(text)) return true;
  if (FALSE.has(text)) return false;
  return undefined;
}

function toNumber(value: unknown): number | undefined {
  if (typeof value === "number") return Number.isFinite(value) ? value : undefined;
  if (typeof value !== "string" || value.trim() === "") return undefined;
  const parsed = Number(value);
  return Number.isFinite(parsed) ? parsed : undefined;
}

/**
 * Typed flag getters. The server config wins over the build-time env, which wins over the
 * fallback, so an operator can change a flag without a new build.
 */
export function createFlags(sources: FlagSources = {}): Flags {
  const config = readConfigFlags(sources.config);
  const env = sources.env ?? {};
  const prefix = sources.envPrefix ?? "VITE_FLAG_";

  function raw(key: string): unknown {
    if (Object.hasOwn(config, key) && config[key] !== undefined && config[key] !== null) return config[key];
    const fromEnv = env[envName(key, prefix)];
    return fromEnv === undefined || fromEnv === "" ? undefined : fromEnv;
  }

  return {
    has: (key) => raw(key) !== undefined,
    bool: (key, fallback = false) => toBool(raw(key)) ?? fallback,
    string(key, fallback = "") {
      const value = raw(key);
      return typeof value === "string" ? value : fallback;
    },
    number: (key, fallback = 0) => toNumber(raw(key)) ?? fallback,
    oneOf(key, allowed, fallback) {
      const value = raw(key);
      return allowed.find((candidate) => candidate === value) ?? fallback;
    },
  };
}
