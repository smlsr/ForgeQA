/** Joins class names, skipping falsy entries. `@forge-qa/ui` does not export its own helper. */
export const cx = (...names: (string | false | null | undefined)[]): string => names.filter(Boolean).join(" ");
