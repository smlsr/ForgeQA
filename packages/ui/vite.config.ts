import { forgeQaTailwind } from "@forge-qa/tailwind-config/vite";
import { forgeQaApp } from "@forge-qa/vite-config/app";
import { defineConfig } from "vite";

export const GALLERY_PORT = 4173;

/**
 * Pre-bundled at server start. Without the list Vite discovers these while the first page loads, reloads,
 * and the first render runs against two copies of React.
 */
const PREBUNDLE = [
  "react",
  "react-dom",
  "react-dom/client",
  "react/jsx-runtime",
  "react/jsx-dev-runtime",
  "react/compiler-runtime",
  ...[
    "button", "checkbox", "dialog", "field", "input", "menu", "popover", "radio", "radio-group", "scroll-area",
    "select", "separator", "switch", "tabs", "toast", "tooltip",
  ].map((name) => `@base-ui-components/react/${name}`),
  "@tanstack/react-form",
  "@tanstack/react-table",
  "class-variance-authority",
  "clsx",
  "monaco-editor/editor/editor.main",
  "react-markdown",
  "recharts",
  "rehype-sanitize",
  "tailwind-merge",
  "yaml",
  "zod",
];

export default defineConfig({
  root: "gallery",
  resolve: { dedupe: ["react", "react-dom"] },
  optimizeDeps: { include: PREBUNDLE },
  ...forgeQaApp({ port: GALLERY_PORT, otlpProxy: false, plugins: [forgeQaTailwind()] }),
});
