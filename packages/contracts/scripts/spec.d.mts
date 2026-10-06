export const SPEC_FILES: readonly string[];
export const NON_JSON_OPERATIONS: readonly string[];
export const PACKAGE_DIR: string;
export const REPO_ROOT: string;

export interface SpecFile {
  name: string;
  path: string;
}

export interface OpenApiDocument {
  openapi: string;
  info: { title: string; version: string };
  paths: Record<string, Record<string, OpenApiOperation>>;
  components: Record<string, Record<string, unknown>>;
}

export interface OpenApiOperation {
  operationId: string;
  tags: string[];
  responses: Record<string, unknown>;
  [key: string]: unknown;
}

export interface SpecOperation {
  operationId: string;
  method: string;
  path: string;
  resource: string;
  successStatus: string | null;
  nonJson: boolean;
}

export function resolveSpecFiles(options?: { rootDir?: string; specDir?: string }): SpecFile[];
export function resourceOf(path: string): string;
export function isConsoleFacing(path: string): boolean;
export function operationName(method: string, path: string): string;
export function mergeSpecs(files: SpecFile[]): OpenApiDocument;
export function normaliseSpec(merged: OpenApiDocument): OpenApiDocument;
export function loadSpec(options?: { rootDir?: string; specDir?: string }): {
  files: SpecFile[];
  document: OpenApiDocument;
};
export function listOperations(document: OpenApiDocument): SpecOperation[];
