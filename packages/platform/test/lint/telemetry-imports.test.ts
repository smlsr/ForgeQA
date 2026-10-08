import { fileURLToPath } from "node:url";
import { ESLint } from "eslint";
import tseslint from "typescript-eslint";
import { describe, expect, it } from "vitest";
import {
  REACT_IMPORT_MESSAGE,
  TELEMETRY_IMPORT_MESSAGE,
  platformImportRestrictions,
} from "../../eslint.restrictions.mjs";

const cwd = fileURLToPath(new URL("../..", import.meta.url));

const eslint = new ESLint({
  cwd,
  overrideConfigFile: true,
  overrideConfig: [
    { files: ["**/*.{ts,tsx}"], languageOptions: { parser: tseslint.parser } },
    ...platformImportRestrictions,
  ],
});

async function lint(filePath: string, code: string): Promise<string[]> {
  const [result] = await eslint.lintText(code, { filePath });
  return (result?.messages ?? []).map((m) => m.message);
}

describe("import restrictions", () => {
  it("AC-4 a file outside telemetry that imports @opentelemetry/api fails with the telemetry message", async () => {
    const messages = await lint("src/http/leak.ts", 'import { trace } from "@opentelemetry/api";\nexport const t = trace;\n');
    expect(messages).toHaveLength(1);
    expect(messages[0]).toContain(TELEMETRY_IMPORT_MESSAGE);
    expect(TELEMETRY_IMPORT_MESSAGE).toBe("import telemetry through @forge-qa/platform/telemetry");
  });

  it("AC-4 every @opentelemetry package and type import is caught outside telemetry", async () => {
    const code = [
      'import { WebTracerProvider } from "@opentelemetry/sdk-trace-web";',
      'import type { Span } from "@opentelemetry/api";',
      'export { SpanKind } from "@opentelemetry/api";',
      'import { x } from "@opentelemetry/sdk-trace-web/build/src/utils";',
      "export const all = [WebTracerProvider, x];",
      "export type S = Span;",
    ].join("\n");
    for (const filePath of ["src/auth/leak.ts", "src/react/leak.tsx", "test/http/leak.test.ts"]) {
      const messages = await lint(filePath, code);
      expect(messages.filter((m) => m.includes(TELEMETRY_IMPORT_MESSAGE)), filePath).toHaveLength(4);
    }
  });

  it("AC-4 plain JavaScript config files are covered too", async () => {
    const messages = await lint("eslint.config.mjs", 'import { trace } from "@opentelemetry/api";\nexport default [trace];\n');
    expect(messages).toHaveLength(1);
    expect(messages[0]).toContain(TELEMETRY_IMPORT_MESSAGE);
  });

  it("AC-4 the telemetry directory may import @opentelemetry/*", async () => {
    expect(await lint("src/telemetry/extra.ts", 'import { trace } from "@opentelemetry/api";\nexport const t = trace;\n')).toEqual([]);
    expect(await lint("test/telemetry/extra.test.ts", 'import { trace } from "@opentelemetry/api";\nexport const t = trace;\n')).toEqual([]);
  });

  it("React and react-dom are only importable from the react subpath", async () => {
    const code = 'import { useState } from "react";\nimport { renderToString } from "react-dom/server";\nexport const x = [useState, renderToString];\n';
    const outside = await lint("src/http/leak.ts", code);
    expect(outside).toHaveLength(2);
    expect(outside.every((m) => m.includes(REACT_IMPORT_MESSAGE))).toBe(true);
    expect(await lint("src/react/ok.ts", code)).toEqual([]);
    expect(await lint("src/telemetry/leak.ts", code)).toHaveLength(2);
  });

  it("does not flag unrelated packages whose names contain react", async () => {
    expect(await lint("src/http/ok.ts", 'import x from "@forge-qa/eslint-config/react";\nexport default x;\n')).toEqual([]);
  });
});
