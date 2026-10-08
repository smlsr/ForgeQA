import { describe, expect, it } from "vitest";
import { App } from "./App.jsx";

describe("web-app routes", () => {
  it("@ac AC-1 / renders the Home panel", () => {
    expect(App("/")).toContain("<h1");
  });

  it("settings renders the retry field", () => {
    // @ac AC-4
    expect(App("/settings")).toContain("30");
  });
});
