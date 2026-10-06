import type { SpecOperation } from "./spec.mjs";

export const GENERATED_DIR: string;
export const MANIFEST_FILE: string;

export interface ManifestOperation extends SpecOperation {
  exports: string[];
}

export interface DriftEntry {
  file: string;
  reason: string;
}

export function generateContracts(options?: {
  outDir?: string;
  rootDir?: string;
  specDir?: string;
}): Promise<ManifestOperation[]>;

export function checkDrift(options?: {
  generatedDir?: string;
  rootDir?: string;
  specDir?: string;
}): Promise<DriftEntry[]>;

export function formatDrift(drift: DriftEntry[], generatedDir?: string): string;
