import type { AnyFieldApi } from "@tanstack/react-form";
import { useState } from "react";
import { Button } from "../primitives/button";
import { Input } from "../primitives/input";
import { FieldShell, type FieldChrome } from "./field";

export interface SecretFieldProps extends FieldChrome {
  field: AnyFieldApi;
  /** True when a value is already stored. Its content is never available to the browser. */
  isSet: boolean;
  /** Text shown in place of the stored value, for example "Stored". */
  storedLabel: string;
  replaceLabel: string;
  cancelLabel: string;
  disabled?: boolean;
}

/**
 * Write-only secret. The field only ever holds what the user typed this session: a stored secret
 * shows as a label with a Replace button, and cancelling clears the typed value.
 */
export function SecretField({ field, isSet, storedLabel, replaceLabel, cancelLabel, disabled, ...chrome }: SecretFieldProps) {
  const [replacing, setReplacing] = useState(!isSet);
  const showInput = replacing || !isSet;
  return (
    <FieldShell field={field} {...chrome}>
      {({ id, describedBy, invalid }) =>
        showInput ? (
          <div className="flex items-center gap-2">
            <Input
              id={id}
              name={field.name}
              type="password"
              autoComplete="new-password"
              value={String(field.state.value ?? "")}
              onChange={(event) => field.handleChange(event.target.value)}
              onBlur={field.handleBlur}
              aria-invalid={invalid || undefined}
              aria-required={chrome.required || undefined}
              {...(describedBy ? { "aria-describedby": describedBy } : {})}
              {...(disabled ? { disabled } : {})}
            />
            {isSet ? (
              <Button
                variant="ghost"
                onClick={() => {
                  field.handleChange("");
                  setReplacing(false);
                }}
              >
                {cancelLabel}
              </Button>
            ) : null}
          </div>
        ) : (
          <div className="flex items-center gap-2">
            <span id={id} className="flex-1 rounded-md border border-border bg-muted px-2.5 py-1.5 font-mono text-[13px]">
              <span aria-hidden="true">••••••••</span> <span>{storedLabel}</span>
            </span>
            <Button variant="outline" onClick={() => setReplacing(true)} {...(disabled ? { disabled: true } : {})}>
              {replaceLabel}
            </Button>
          </div>
        )
      }
    </FieldShell>
  );
}
