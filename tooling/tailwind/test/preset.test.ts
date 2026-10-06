import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { build, type Rollup } from "vite";
import { describe, expect, it } from "vitest";
import { forgeQaTailwind } from "../src/vite.js";

const fixture = join(dirname(fileURLToPath(import.meta.url)), "fixtures", "app");

describe("tailwind preset", () => {
  it("AC-4 compiles preset.css: utilities and the dark variant come out in the CSS", async () => {
    const output = (await build({
      root: fixture,
      configFile: false,
      logLevel: "silent",
      plugins: [forgeQaTailwind()],
      resolve: { alias: { "@forge-qa/tailwind-config/preset.css": join(fixture, "..", "..", "..", "preset.css") } },
      build: { write: false, minify: false },
    })) as Rollup.RollupOutput;
    const css = output.output
      .filter((asset): asset is Rollup.OutputAsset => asset.type === "asset" && asset.fileName.endsWith(".css"))
      .map((asset) => String(asset.source))
      .join("\n");

    expect(css).toContain(".p-4");
    expect(css).toContain(".dark\\:text-white");
    expect(css).toMatch(/:where\(\.dark, \.dark \*\)/);
  });
});
