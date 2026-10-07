/**
 * Import restrictions that keep vendor SDKs and React inside their one subpath.
 * Plain data so the lint test can run them without the built tooling presets.
 * `no-restricted-imports` options do not merge across blocks, so the three blocks
 * cover disjoint file sets.
 */
export const TELEMETRY_IMPORT_MESSAGE = "import telemetry through @forge-qa/platform/telemetry";
export const REACT_IMPORT_MESSAGE = "React is only allowed in @forge-qa/platform/react";

const CODE = "**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs}";
const TELEMETRY_DIRS = ["src/telemetry/**", "test/telemetry/**"];
const REACT_DIRS = ["src/react/**", "test/react/**"];

const noOpenTelemetry = { group: ["/@opentelemetry/*", "/@opentelemetry/**"], message: TELEMETRY_IMPORT_MESSAGE };
const noReact = { group: ["/react", "/react/*", "/react-dom", "/react-dom/*"], message: REACT_IMPORT_MESSAGE };

const restrict = (...patterns) => ({ "no-restricted-imports": ["error", { patterns }] });

export const platformImportRestrictions = [
  { files: TELEMETRY_DIRS, rules: restrict(noReact) },
  { files: REACT_DIRS, rules: restrict(noOpenTelemetry) },
  { files: [CODE], ignores: [...TELEMETRY_DIRS, ...REACT_DIRS], rules: restrict(noOpenTelemetry, noReact) },
];
