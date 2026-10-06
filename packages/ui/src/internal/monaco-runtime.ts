import type * as MonacoApi from "monaco-editor/editor/editor.api";
import { fonts, themes, type SemanticTokens, type ThemeName } from "../tokens/tokens";

export type Monaco = typeof MonacoApi;

export type MonacoLoader = () => Promise<Monaco>;

/** Languages the console edits. Others fall back to plain text highlighting. */
export type EditorLanguage = "plaintext" | "yaml" | "json" | "markdown" | "shell" | "go" | "sql" | "typescript";

export function monacoThemeName(theme: ThemeName): string {
  return `forge-qa-${theme}`;
}

/** Token colours drawn from the status tokens, each at least 4.5:1 on the editor background in both themes. */
function tokenRules(tokens: SemanticTokens): { token: string; foreground: string; fontStyle?: string }[] {
  const hex = (value: string) => value.slice(1);
  const plain = hex(tokens.foreground);
  const accent = hex(tokens.pass);
  const string = hex(tokens.info);
  const number = hex(tokens.awaiting);
  return [
    { token: "", foreground: plain },
    { token: "comment", foreground: hex(tokens["muted-foreground"]), fontStyle: "italic" },
    { token: "string", foreground: string },
    { token: "attribute.value", foreground: string },
    { token: "number", foreground: number },
    { token: "constant", foreground: number },
    { token: "keyword", foreground: accent },
    { token: "type", foreground: accent },
    { token: "tag", foreground: accent },
    { token: "attribute.name", foreground: accent },
    { token: "predefined", foreground: accent },
    { token: "regexp", foreground: hex(tokens.awaiting) },
    { token: "delimiter", foreground: plain },
    { token: "operators", foreground: plain },
    { token: "variable", foreground: plain },
    { token: "identifier", foreground: plain },
  ];
}

function defineThemes(monaco: Monaco): void {
  for (const name of ["light", "dark"] as const) {
    const tokens = themes[name];
    monaco.editor.defineTheme(monacoThemeName(name), {
      base: name === "dark" ? "vs-dark" : "vs",
      inherit: true,
      rules: tokenRules(tokens),
      colors: {
        "editor.background": tokens.card,
        "editor.foreground": tokens.foreground,
        "editorLineNumber.foreground": tokens["muted-foreground"],
        "editorLineNumber.activeForeground": tokens.foreground,
        "editor.lineHighlightBackground": tokens.muted,
        "editorCursor.foreground": tokens.primary,
        "editor.selectionBackground": `${tokens.primary}44`,
        "editorWidget.background": tokens.card,
        "editorWidget.border": tokens.border,
        "diffEditor.insertedTextBackground": `${tokens.pass}12`,
        "diffEditor.removedTextBackground": `${tokens.fail}12`,
        "diffEditor.insertedLineBackground": `${tokens.pass}08`,
        "diffEditor.removedLineBackground": `${tokens.fail}08`,
        "diffEditorGutter.insertedLineBackground": `${tokens.pass}30`,
        "diffEditorGutter.removedLineBackground": `${tokens.fail}30`,
        "diffEditorOverview.insertedForeground": `${tokens.pass}80`,
        "diffEditorOverview.removedForeground": `${tokens.fail}80`,
      },
    });
  }
}

let cached: Promise<Monaco> | undefined;

/**
 * Loads Monaco on first use. Everything is a dynamic import, so pages that never mount an editor
 * download none of it. Workers are created through Vite's `?worker` imports.
 */
export function loadMonaco(): Promise<Monaco> {
  cached ??= (async () => {
    const [monaco, editorWorker, jsonWorker, tsWorker] = await Promise.all([
      import("monaco-editor/editor/editor.main"),
      import("monaco-editor/editor/editor.worker?worker"),
      import("monaco-editor/language/json/json.worker?worker"),
      import("monaco-editor/language/typescript/ts.worker?worker"),
    ]);
    globalThis.MonacoEnvironment = {
      getWorker(_id: string, label: string): Worker {
        if (label === "json") return new jsonWorker.default();
        if (label === "typescript" || label === "javascript") return new tsWorker.default();
        return new editorWorker.default();
      },
    };
    defineThemes(monaco);
    return monaco;
  })();
  cached.catch(() => {
    cached = undefined;
  });
  return cached;
}

export const editorFont = { fontFamily: fonts.mono, fontSize: 12 } as const;
