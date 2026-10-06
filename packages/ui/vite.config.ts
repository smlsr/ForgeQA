import { forgeQaTailwind } from "@forge-qa/tailwind-config/vite";
import { forgeQaApp } from "@forge-qa/vite-config/app";
import { defineConfig } from "vite";

export const GALLERY_PORT = 4173;

export default defineConfig({
  root: "gallery",
  ...forgeQaApp({ port: GALLERY_PORT, otlpProxy: false, plugins: [forgeQaTailwind()] }),
});
