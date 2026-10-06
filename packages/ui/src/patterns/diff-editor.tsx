import type { ThemeName } from "../tokens/tokens";
import { MonacoHost, type MonacoAdapter } from "../internal/monaco-host";
import { editorFont, monacoThemeName, type EditorLanguage, type MonacoLoader } from "../internal/monaco-runtime";

export interface DiffEditorProps {
  original: string;
  modified: string;
  language?: EditorLanguage;
  /** Accessible name of the diff. */
  label: string;
  loadingLabel: string;
  errorLabel: string;
  height?: number;
  theme?: ThemeName;
  /** Side by side (default) or inline. */
  sideBySide?: boolean;
  loader?: MonacoLoader;
  className?: string;
}

interface Options {
  original: string;
  modified: string;
  language: EditorLanguage;
  label: string;
  theme: ThemeName;
  sideBySide: boolean;
}

const adapter: MonacoAdapter<Options> = {
  create(monaco, element, getOptions) {
    const initial = getOptions();
    const original = monaco.editor.createModel(initial.original, initial.language);
    const modified = monaco.editor.createModel(initial.modified, initial.language);
    const editor = monaco.editor.createDiffEditor(element, {
      readOnly: true,
      originalEditable: false,
      renderSideBySide: initial.sideBySide,
      theme: monacoThemeName(initial.theme),
      ariaLabel: initial.label,
      automaticLayout: true,
      minimap: { enabled: false },
      scrollBeyondLastLine: false,
      ...editorFont,
    });
    editor.setModel({ original, modified });
    return {
      update(runtime, next) {
        if (original.getValue() !== next.original) original.setValue(next.original);
        if (modified.getValue() !== next.modified) modified.setValue(next.modified);
        if (original.getLanguageId() !== next.language) {
          runtime.editor.setModelLanguage(original, next.language);
          runtime.editor.setModelLanguage(modified, next.language);
        }
        editor.updateOptions({ renderSideBySide: next.sideBySide, ariaLabel: next.label });
        runtime.editor.setTheme(monacoThemeName(next.theme));
      },
      dispose() {
        editor.dispose();
        original.dispose();
        modified.dispose();
      },
    };
  },
};

export function DiffEditor({
  original,
  modified,
  language = "plaintext",
  label,
  loadingLabel,
  errorLabel,
  height = 280,
  theme = "light",
  sideBySide = true,
  loader,
  className,
}: DiffEditorProps) {
  return (
    <MonacoHost
      adapter={adapter}
      options={{ original, modified, language, label, theme, sideBySide }}
      label={label}
      loadingLabel={loadingLabel}
      errorLabel={errorLabel}
      height={height}
      loader={loader}
      className={className}
    />
  );
}
