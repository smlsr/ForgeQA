import type { ThemeName } from "../tokens/tokens";
import { MonacoHost, type MonacoAdapter } from "../internal/monaco-host";
import { editorFont, monacoThemeName, type EditorLanguage, type MonacoLoader } from "../internal/monaco-runtime";

export interface CodeEditorProps {
  value: string;
  onChange?: (value: string) => void;
  language?: EditorLanguage;
  /** Accessible name of the editor. */
  label: string;
  loadingLabel: string;
  errorLabel: string;
  readOnly?: boolean;
  height?: number;
  theme?: ThemeName;
  /** Replaces the Monaco loader; tests pass a fake. */
  loader?: MonacoLoader;
  className?: string;
}

interface Options {
  value: string;
  onChange: ((value: string) => void) | undefined;
  language: EditorLanguage;
  label: string;
  readOnly: boolean;
  theme: ThemeName;
}

const adapter: MonacoAdapter<Options> = {
  create(monaco, element, getOptions) {
    const initial = getOptions();
    const editor = monaco.editor.create(element, {
      value: initial.value,
      language: initial.language,
      readOnly: initial.readOnly,
      theme: monacoThemeName(initial.theme),
      ariaLabel: initial.label,
      automaticLayout: true,
      minimap: { enabled: false },
      scrollBeyondLastLine: false,
      ...editorFont,
    });
    const subscription = editor.onDidChangeModelContent(() => getOptions().onChange?.(editor.getValue()));
    return {
      update(runtime, next) {
        if (editor.getValue() !== next.value) editor.setValue(next.value);
        const model = editor.getModel();
        if (model && model.getLanguageId() !== next.language) runtime.editor.setModelLanguage(model, next.language);
        editor.updateOptions({ readOnly: next.readOnly, ariaLabel: next.label });
        runtime.editor.setTheme(monacoThemeName(next.theme));
      },
      dispose() {
        subscription.dispose();
        editor.getModel()?.dispose();
        editor.dispose();
      },
    };
  },
};

/** Monaco, loaded on first render. Pages never import monaco-editor themselves. */
export function CodeEditor({
  value,
  onChange,
  language = "plaintext",
  label,
  loadingLabel,
  errorLabel,
  readOnly = false,
  height = 240,
  theme = "light",
  loader,
  className,
}: CodeEditorProps) {
  return (
    <MonacoHost
      adapter={adapter}
      options={{ value, onChange, language, label, readOnly, theme }}
      label={label}
      loadingLabel={loadingLabel}
      errorLabel={errorLabel}
      height={height}
      loader={loader}
      className={className}
    />
  );
}
