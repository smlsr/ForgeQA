import type * as MonacoApi from "monaco-editor/editor/editor.api";
import { fonts, themes, type ThemeName } from "../tokens/tokens";

export type Monaco = typeof MonacoApi;

export type MonacoLoader = () => Promise<Monaco>;

/** Languages the console edits. Others fall back to plain text highlighting. */
export type EditorLanguage = "plaintext" | "yaml" | "json" | "markdown" | "shell" | "go" | "sql" | "typescript";

export function monacoThemeName(theme: ThemeName): string {
  return `forge-qa-${theme}`;
}

function defineThemes(monaco: Monaco): void {
  for (const name of ["light", "dark"] as const) {
    const tokens = themes[name];
    monaco.editor.defineTheme(monacoThemeName(name), {
      base: name === "dark" ? "vs-dark" : "vs",
      inherit: true,
      rules: [],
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
        "diffEditor.insertedTextBackground": `${tokens.pass}22`,
        "diffEditor.removedTextBackground": `${tokens.fail}22`,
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
