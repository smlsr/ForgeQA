import { ESLint } from "eslint";
import { describe, expect, it } from "vitest";
import { base } from "../src/base.js";
import { react } from "../src/react.js";
import { FIXTURES } from "./helpers.js";

async function lintText(code: string) {
  const eslint = new ESLint({ cwd: FIXTURES, overrideConfigFile: true, overrideConfig: [...base, ...react] });
  const [result] = await eslint.lintText(code, { filePath: `${FIXTURES}/lint-text/widget.tsx` });
  return result?.messages.map((message) => message.ruleId) ?? [];
}

describe("react preset", () => {
  it("AC-4 a hook called conditionally fails react-hooks/rules-of-hooks", async () => {
    const code = `
import { useState } from "react";

export function Widget({ on }: { on: boolean }) {
  if (on) {
    const [count] = useState(0);
    return <p>{count}</p>;
  }
  return null;
}
`;

    expect(await lintText(code)).toContain("react-hooks/rules-of-hooks");
  });

  it("AC-4 a component that follows the rules of hooks lints clean", async () => {
    const code = `
import { useState } from "react";

export function Widget() {
  const [count] = useState(0);
  return <p>{count}</p>;
}
`;

    expect(await lintText(code)).toEqual([]);
  });
});
