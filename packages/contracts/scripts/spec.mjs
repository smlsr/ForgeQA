import { existsSync, readFileSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { parse } from "yaml";

/**
 * Loads the four OpenAPI files, merges them in the order A-024 merges them, and normalises the
 * result so the generator accepts it. The source files are never written.
 */

export const SPEC_FILES = [
  "forge-qa.yaml",
  "forge-qa-console.yaml",
  "forge-qa-manual.yaml",
  "forge-qa-ext.yaml",
];

/** Operations whose success response is not a JSON body. They get no "any JSON" response schema. */
export const NON_JSON_OPERATIONS = [
  "GET /v1/runs/{id}/events",
  "GET /v1/runs/{id}/export",
  "GET /v1/runs/{id}/bundle/{file}",
  "GET /v1/artifacts/{id}",
  "GET /v1/objects/{token}",
  "GET /v1/reports/export",
  "GET /v1/skills/{skillKey}/selftest/events",
];

const METHODS = ["get", "put", "post", "delete", "options", "head", "patch", "trace"];
const OPERATION_KEYS = new Set([
  "operationId",
  "summary",
  "description",
  "tags",
  "parameters",
  "requestBody",
  "responses",
  "security",
  "deprecated",
  "servers",
  "callbacks",
  "externalDocs",
]);

const RESPONSE_KEYS = new Set(["description", "headers", "content", "links", "$ref"]);

const here = dirname(fileURLToPath(import.meta.url));

export const PACKAGE_DIR = resolve(here, "..");
export const REPO_ROOT = resolve(PACKAGE_DIR, "..", "..");

/**
 * The live contract in api/openapi wins. A file that is not there yet is read from the frozen
 * design baseline in the spec pack (read-only), so the generator runs before every file is seeded.
 */
export function resolveSpecFiles({ rootDir = REPO_ROOT, specDir } = {}) {
  return SPEC_FILES.map((name) => {
    if (specDir !== undefined) {
      const path = join(specDir, name);
      if (!existsSync(path)) throw new Error(`spec file not found: ${path}`);
      return { name, path };
    }
    const live = join(rootDir, "api", "openapi", name);
    const frozen = join(rootDir, "FORGEQA", "spec", "openapi", name);
    if (existsSync(live)) return { name, path: live };
    if (existsSync(frozen)) return { name, path: frozen };
    throw new Error(`spec file not found: ${live} or ${frozen}`);
  });
}

function pascal(segment) {
  return segment
    .split(/[^A-Za-z0-9]+/)
    .filter(Boolean)
    .map((part) => part[0].toUpperCase() + part.slice(1))
    .join("");
}

/** Resource (generated file and subpath) an operation belongs to. */
export function resourceOf(path) {
  const segments = path.split("/").filter(Boolean);
  if (segments[0] === "v1") {
    segments.shift();
    if (segments[0] === "queue" && segments[1] === "manual") return "manual";
    if (segments[0] === "_debug") return "debug";
    return segments[0];
  }
  if (["healthz", "readyz", "openapi.json"].includes(segments[0])) return "health";
  return segments[0];
}

/** Console-facing means a versioned API path the console can call. */
export function isConsoleFacing(path) {
  return path.startsWith("/v1/") && resourceOf(path) !== "debug";
}

export function operationName(method, path) {
  const segments = path
    .split("/")
    .filter((segment) => segment !== "" && segment !== "v1")
    .map((segment) => {
      const param = /^\{(.+)\}$/.exec(segment);
      return param ? `By${pascal(param[1])}` : pascal(segment);
    });
  return method + segments.join("");
}

function mergeComponents(target, source, file) {
  for (const [kind, entries] of Object.entries(source ?? {})) {
    target[kind] ??= {};
    for (const [name, value] of Object.entries(entries ?? {})) {
      const existing = target[kind][name];
      if (existing !== undefined && JSON.stringify(existing) !== JSON.stringify(value)) {
        throw new Error(`${file}: components.${kind}.${name} conflicts with an earlier file`);
      }
      target[kind][name] = value;
    }
  }
}

export function mergeSpecs(files) {
  const merged = {
    openapi: "3.1.0",
    info: { title: "FORGE-QA API", version: "1.0.0" },
    paths: {},
    components: {},
  };
  for (const { name, path } of files) {
    const doc = parse(readFileSync(path, "utf8"));
    for (const [route, item] of Object.entries(doc.paths ?? {})) {
      merged.paths[route] ??= {};
      for (const [key, value] of Object.entries(item ?? {})) {
        // The earlier file wins: forge-qa.yaml carries the live /readyz that the frozen ext stub repeats.
        merged.paths[route][key] ??= value;
      }
    }
    mergeComponents(merged.components, doc.components, name);
  }
  return merged;
}

function stringifyDescriptions(node) {
  if (Array.isArray(node)) {
    node.forEach(stringifyDescriptions);
  } else if (node !== null && typeof node === "object") {
    if ("description" in node && typeof node.description !== "string") {
      node.description = node.description === null ? "" : String(node.description);
    }
    Object.values(node).forEach(stringifyDescriptions);
  }
}

/** OpenAPI allows an array without `items`; the generator then emits `zod.array()`, which is invalid. */
function completeArrays(node) {
  if (Array.isArray(node)) {
    node.forEach(completeArrays);
  } else if (node !== null && typeof node === "object") {
    if (node.type === "array" && node.items === undefined) node.items = {};
    Object.values(node).forEach(completeArrays);
  }
}

function paramName(parameter, components) {
  if (parameter.$ref !== undefined) {
    return components.parameters?.[parameter.$ref.split("/").pop()]?.name;
  }
  return parameter.in === "path" ? parameter.name : undefined;
}

function normaliseOperation(method, route, item, operation, components) {
  const clean = {};
  for (const [key, value] of Object.entries(operation)) {
    if (OPERATION_KEYS.has(key) || key.startsWith("x-")) clean[key] = value;
  }
  clean.operationId ??= operationName(method, route);
  clean.tags = [resourceOf(route)];

  const parameters = [...(item.parameters ?? []), ...(clean.parameters ?? [])];
  for (const name of [...route.matchAll(/\{([^}]+)\}/g)].map((match) => match[1])) {
    if (!parameters.some((parameter) => paramName(parameter, components) === name)) {
      parameters.push({ name, in: "path", required: true, schema: { type: "string" } });
    }
  }
  clean.parameters = parameters;

  const nonJson = NON_JSON_OPERATIONS.includes(`${method.toUpperCase()} ${route}`);
  const statuses = Object.keys(clean.responses ?? {});
  // The generator emits a response schema for status 200 only, so the primary success
  // response (200, else the first other 2xx that carries a body) is filed under 200.
  const primary = statuses.includes("200")
    ? "200"
    : statuses.find((status) => /^2\d\d$/.test(status) && status !== "204" && status !== "205");
  clean["x-success-status"] = primary;
  const responses = {};
  for (const [originalStatus, response] of Object.entries(clean.responses ?? {})) {
    const status = originalStatus === primary ? "200" : originalStatus;
    const value = {};
    for (const [key, entry] of Object.entries(response ?? {})) {
      if (RESPONSE_KEYS.has(key) || key.startsWith("x-")) value[key] = entry;
    }
    if (value.$ref === undefined) {
      value.description ??= status;
      if (status === "200" && !nonJson && value.content === undefined) {
        value.content = { "application/json": { schema: {} } };
      }
    }
    responses[status] = value;
  }
  clean.responses = responses;
  return clean;
}

/**
 * Returns the merged document the generator reads: every operation has an operationId, a tag
 * naming its resource, declared path parameters and described responses; 2xx responses that
 * declare no schema carry an explicit "any JSON" schema.
 */
export function normaliseSpec(merged) {
  const doc = structuredClone(merged);
  stringifyDescriptions(doc);
  completeArrays(doc);
  const seen = new Map();
  for (const [route, item] of Object.entries(doc.paths)) {
    for (const method of Object.keys(item)) {
      if (!METHODS.includes(method)) continue;
      const operation = normaliseOperation(method, route, item, item[method] ?? {}, doc.components);
      const previous = seen.get(operation.operationId);
      if (previous !== undefined) {
        throw new Error(`operationId ${operation.operationId} is used by ${previous} and ${method.toUpperCase()} ${route}`);
      }
      seen.set(operation.operationId, `${method.toUpperCase()} ${route}`);
      item[method] = operation;
    }
    delete item.parameters;
  }
  return doc;
}

export function loadSpec(options = {}) {
  const files = resolveSpecFiles(options);
  return { files, document: normaliseSpec(mergeSpecs(files)) };
}

/** Flat list of operations of a normalised document. */
export function listOperations(document) {
  const operations = [];
  for (const [path, item] of Object.entries(document.paths)) {
    for (const method of METHODS) {
      const operation = item[method];
      if (operation === undefined) continue;
      operations.push({
        operationId: operation.operationId,
        method: method.toUpperCase(),
        path,
        resource: operation.tags[0],
        successStatus: operation["x-success-status"] ?? null,
        nonJson: NON_JSON_OPERATIONS.includes(`${method.toUpperCase()} ${path}`),
      });
    }
  }
  return operations;
}
