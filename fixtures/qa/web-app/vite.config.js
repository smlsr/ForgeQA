import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// FIXTURE_BUG=1 simulates the bug/missing-alt branch: the settings page ships an image without alt text.
export default defineConfig({
  plugins: [react()],
  define: { __FIXTURE_BUG__: JSON.stringify(process.env.FIXTURE_BUG === "1") },
  server: { port: 5173, host: "0.0.0.0" },
  preview: { port: 5173, host: "0.0.0.0" },
  test: { environment: "node" },
});
