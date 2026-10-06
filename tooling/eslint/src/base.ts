import js from "@eslint/js";
import json from "@eslint/json";
import { defineConfig, globalIgnores } from "eslint/config";
import globals from "globals";
import tseslint from "typescript-eslint";
import { catalogOnlyPlugin } from "./catalog-only.js";

const CODE_FILES = ["**/*.{js,mjs,cjs,jsx,ts,mts,cts,tsx}"];
const BARREL_FILES = ["**/index.{js,mjs,cjs,ts,mts,cts,tsx,jsx}"];

/**
 * Base rules for every package: ESLint and TypeScript recommended sets,
 * catalog-only dependency versions in package.json, and no re-exporting
 * barrels (packages expose subpath exports instead).
 */
export const base = defineConfig([
  globalIgnores([
    "**/node_modules/**",
    "**/dist/**",
    "**/coverage/**",
    "**/.turbo/**",
    "**/routeTree.gen.ts",
    "**/src/generated/**",
  ]),
  {
    files: CODE_FILES,
    extends: [js.configs.recommended, tseslint.configs.recommended],
    languageOptions: { globals: globals.node },
  },
  {
    files: ["**/*.{ts,tsx,mts,cts}"],
    rules: {
      "@typescript-eslint/consistent-type-imports": [
        "error",
        { fixStyle: "inline-type-imports" },
      ],
    },
  },
  {
    files: BARREL_FILES,
    rules: {
      "no-restricted-syntax": [
        "error",
        {
          selector: "ExportAllDeclaration",
          message: "No barrel files: expose subpath exports in package.json instead of export * from.",
        },
        {
          selector: "ExportNamedDeclaration[source] > ExportSpecifier[local.name='default']",
          message: "No default-export barrels: do not re-export default from an index file.",
        },
        {
          selector: "ExportDefaultDeclaration",
          message: "No default exports from index files: use named exports.",
        },
      ],
    },
  },
  {
    files: ["**/package.json"],
    plugins: { json, "forge-qa": catalogOnlyPlugin },
    language: "json/json",
    rules: { "forge-qa/catalog-only": "error" },
  },
]);
