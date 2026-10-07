import type { ArtifactSource } from "./types";

export const OPS_BY_KIND = {
  presence: ["ISNULL", "NOTNULL"],
  numeric: ["=", "<", ">", "<=", ">=", "Range"],
  text: ["=", "!=", "Contains", "NotContains", "ContainsI", "NotContainsI", "ContainsAnyI", "RegexMatch"],
  bool: ["="],
} as const;

/** Every operation of the twoway template DSL (VOICE-TWOWAY.md); numeric `!=` is not one of them for numbers. */
export const ALL_OPS: readonly string[] = [...new Set(Object.values(OPS_BY_KIND).flat())];

/** Well-known locations the autocomplete offers for a source, from the artifact registry. */
export function pathSuggestions(sources: readonly ArtifactSource[], source: string): { path: string; valueType: string | undefined }[] {
  const entry = sources.find((candidate) => candidate.source === source);
  return (entry?.wellKnownPaths ?? []).map((item) => ({ path: item.path, valueType: item.valueType }));
}

/** `source:location` of every well-known numeric path, for the local `!=` check. */
export function numericPathSet(sources: readonly ArtifactSource[]): Set<string> {
  const numeric = new Set<string>();
  for (const entry of sources) {
    for (const item of entry.wellKnownPaths) {
      if (item.valueType === "int" || item.valueType === "int32" || item.valueType === "int64") numeric.add(`${entry.source}:${item.path}`);
    }
  }
  return numeric;
}

/** Text shown for an expected value that may be a string, number or boolean. */
export function expectedText(expected: unknown): string {
  if (expected === undefined || expected === null) return "";
  return typeof expected === "string" ? expected : JSON.stringify(expected);
}

/** Turns the text of the expected field back into the number or boolean the operation compares. */
export function parseExpected(text: string, valueType: string | undefined): unknown {
  if (valueType === "int" || valueType === "int32" || valueType === "int64") {
    const value = Number(text);
    return text.trim() !== "" && Number.isFinite(value) ? value : text;
  }
  if (valueType === "bool") return text === "true" ? true : text === "false" ? false : text;
  return text;
}
