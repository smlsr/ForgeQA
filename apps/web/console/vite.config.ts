import { forgeQaApp } from "@forge-qa/vite-config/app";
import { forgeQaTailwind } from "@forge-qa/tailwind-config/vite";
import { defineConfig } from "vite";

export default defineConfig(
  forgeQaApp({
    outDir: "../../../bin/web/console",
    plugins: [forgeQaTailwind()],
    router: { generatedRouteTree: "./src/app/routeTree.gen.ts" },
  }),
);
