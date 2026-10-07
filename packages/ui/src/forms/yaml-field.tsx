import type { AnyFieldApi } from "@tanstack/react-form";
import { cn } from "../lib/cn";
import { FieldShell, type FieldChrome } from "./field";

export interface YamlFieldProps extends FieldChrome {
  field: AnyFieldApi;
  rows?: number;
  disabled?: boolean;
}

/**
 * A YAML text area. Pair it with the `yamlText` validator so a syntax error shows under the field with its line.
 * The console's full editor (CodeEditor) takes the same string value when a page wants Monaco.
 */
export function YamlField({ field, rows = 10, disabled, ...chrome }: YamlFieldProps) {
  return (
    <FieldShell field={field} {...chrome}>
      {({ id, describedBy, invalid }) => (
        <textarea
          id={id}
          name={field.name}
          rows={rows}
          spellCheck={false}
          value={String(field.state.value ?? "")}
          onChange={(event) => field.handleChange(event.target.value)}
          onBlur={field.handleBlur}
          aria-invalid={invalid || undefined}
          aria-required={chrome.required || undefined}
          {...(describedBy ? { "aria-describedby": describedBy } : {})}
          {...(disabled ? { disabled } : {})}
          className={cn(
            "w-full resize-y rounded-md border border-control bg-card p-2.5 font-mono text-xs leading-relaxed text-foreground aria-invalid:border-fail",
          )}
        />
      )}
    </FieldShell>
  );
}
