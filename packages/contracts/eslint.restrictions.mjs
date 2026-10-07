/**
 * contracts depends on @forge-qa/platform for result and utils only (FRONTEND.md section 4), and
 * the generator (orval, yaml) never ships in the runtime code under src/.
 * `no-restricted-imports` options do not merge across blocks, so the two blocks cover disjoint files.
 */
export const PLATFORM_IMPORT_MESSAGE =
  "contracts may import only @forge-qa/platform/result and @forge-qa/platform/utils";
export const GENERATOR_IMPORT_MESSAGE = "the generator is a build tool: src/ must not import orval or yaml";

const CODE = "**/*.{ts,tsx,mts,cts,js,jsx,mjs,cjs}";

const onlyPlatformResultAndUtils = {
  regex: "^@forge-qa/(?!platform/(?:result|utils)$)",
  message: PLATFORM_IMPORT_MESSAGE,
};
const noGenerator = { regex: "^(?:orval|yaml)(?:/|$)", message: GENERATOR_IMPORT_MESSAGE };

const restrict = (...patterns) => ({ "no-restricted-imports": ["error", { patterns }] });

export const contractsImportRestrictions = [
  { files: ["src/**/*.{ts,tsx,mts,cts,js,mjs}"], rules: restrict(onlyPlatformResultAndUtils, noGenerator) },
  { files: [CODE], ignores: ["src/**", "eslint.config.mjs"], rules: restrict(onlyPlatformResultAndUtils) },
];
