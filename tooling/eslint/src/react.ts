import type { Linter } from "eslint";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";

const hooks = reactHooks.configs.flat["recommended-latest"] as Linter.Config;

/** React rules of hooks and the React Compiler rules for browser code. */
export const react: Linter.Config[] = [
  {
    ...hooks,
    files: ["**/*.{ts,tsx,js,jsx}"],
    languageOptions: {
      globals: globals.browser,
      parserOptions: { ecmaFeatures: { jsx: true } },
    },
  },
];
