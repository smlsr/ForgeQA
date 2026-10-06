export type AttributeValue = string | number | boolean;
export type Attributes = Record<string, AttributeValue | null | undefined>;

/** OTEL.md: at most five low-cardinality attributes per span. */
export const MAX_ATTRIBUTES = 5;

const SENSITIVE_KEY = /token|authorization|secret|password|passwd|email|api[-_]?key|cookie|credential/i;
const BEARER = /Bearer\s+[A-Za-z0-9._~+/=-]+/gi;
const EMAIL = /[^\s@]+@[^\s@]+\.[^\s@]+/g;

/** Removes bearer tokens and email addresses from free text before it reaches a span. */
export function redact(text: string): string {
  return text.replace(BEARER, "Bearer [redacted]").replace(EMAIL, "[redacted-email]");
}

/** Drops sensitive keys, redacts string values and keeps the first five attributes. */
export function sanitizeAttributes(attributes: Attributes | undefined): Record<string, AttributeValue> {
  const clean: Record<string, AttributeValue> = {};
  if (attributes === undefined) return clean;
  for (const [key, value] of Object.entries(attributes)) {
    if (Object.keys(clean).length >= MAX_ATTRIBUTES) break;
    if (value === undefined || value === null || SENSITIVE_KEY.test(key)) continue;
    clean[key] = typeof value === "string" ? redact(value) : value;
  }
  return clean;
}

const VERSION_SEGMENT = /^v\d+$/;
// Ids are numbers, UUIDs, hashes or short-prefix slugs such as `p-hos`; collection names are words.
const ID_SEGMENT = /\d|^[a-z]{1,2}-[\w-]+$/i;

/** Turns a concrete path into a route template so span attributes stay low-cardinality. */
export function routeTemplate(path: string): string {
  const [pathname = ""] = path.split("?");
  return pathname
    .split("/")
    .map((segment) => (ID_SEGMENT.test(segment) && !VERSION_SEGMENT.test(segment) ? ":id" : segment))
    .join("/");
}
