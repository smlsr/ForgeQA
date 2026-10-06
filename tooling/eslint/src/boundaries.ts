import { createRequire } from "node:module";
import { resolve } from "node:path";
import type { Linter } from "eslint";
import boundariesPlugin from "eslint-plugin-boundaries";
import rules from "./boundary-rules.json" with { type: "json" };
import { findWorkspaceRoot } from "./workspace-root.js";

/** Element types of FORGEQA/spec/FRONTEND.md section 4, from boundary-rules.json. */
export type ElementType = keyof typeof rules.elements;

interface ElementRule {
  pattern: string;
  allow: readonly string[];
  package?: boolean;
  lint?: boolean;
}

const ELEMENTS = rules.elements as Record<ElementType, ElementRule>;
const LINTED = (Object.keys(ELEMENTS) as ElementType[]).filter((type) => ELEMENTS[type].lint !== false);
const PACKAGE_TYPES = LINTED.filter((type) => ELEMENTS[type].package === true);

// eslint-module-utils loads a resolver given by absolute path, which keeps pnpm's strict
// node_modules from hiding it from the linted package.
const TS_RESOLVER = createRequire(import.meta.url).resolve("eslint-import-resolver-typescript");

const TEST_FILES = ["**/*.{test,spec}.{ts,tsx}", "**/test/**", "**/tests/**", "**/e2e/**"];

function ruleMessage(from: ElementType): string {
  const allowed = ELEMENTS[from].allow;
  const only = allowed.length === 0 ? "nothing internal" : `${allowed.join(", ")} only`;
  return `${from} → ${only}. ${from} must not import "{{dependency.source}}".`;
}

export interface BoundariesOptions {
  /** Workspace root the element patterns are relative to. Defaults to the nearest pnpm-workspace.yaml. */
  rootPath?: string;
}

/** ESLint flat config that encodes the import rules between workspace packages. */
export function boundaries(options: BoundariesOptions = {}): Linter.Config[] {
  const rootPath = resolve(options.rootPath ?? findWorkspaceRoot(process.cwd()));

  const policies = LINTED.flatMap((from) => {
    const notAllowed = (to: ElementType) => to !== from && !ELEMENTS[from].allow.includes(to);
    const forbidden = PACKAGE_TYPES.filter(notAllowed);
    const forbiddenElements = LINTED.filter(notAllowed);
    if (forbiddenElements.length === 0) return [];
    return [
      {
        from: { element: { type: from } },
        disallow: {
          to: [
            { element: { type: forbiddenElements } },
            ...(forbidden.length > 0
              ? [
                  {
                    module: {
                      origin: "external",
                      source: forbidden.map((to) => `@forge-qa/${to}`),
                    },
                  },
                ]
              : []),
          ],
        },
        message: ruleMessage(from),
      },
    ];
  });

  const testsMayImportTesting = {
    from: { file: { categories: "test" } },
    allow: {
      to: [
        { element: { type: "testing" } },
        { module: { origin: "external", source: "@forge-qa/testing" } },
      ],
    },
  };

  return [
    {
      files: ["**/*.{ts,tsx,js,jsx,mjs,cjs}"],
      plugins: { boundaries: boundariesPlugin },
      settings: {
        "boundaries/root-path": rootPath,
        "boundaries/elements": LINTED.map((type) => ({
          type,
          pattern: ELEMENTS[type].pattern,
        })),
        "boundaries/files": [{ pattern: TEST_FILES, category: "test" }],
        "import/resolver": { [TS_RESOLVER]: { alwaysTryTypes: false } },
        "boundaries/flag-as-external": { customSourcePatterns: ["@forge-qa/**"] },
      },
      rules: {
        "boundaries/dependencies": [
          "error",
          { default: "allow", checkAllOrigins: true, policies: [...policies, testsMayImportTesting] },
        ],
      },
    } as Linter.Config,
  ];
}
