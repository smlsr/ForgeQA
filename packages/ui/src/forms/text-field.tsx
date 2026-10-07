import type { AnyFieldApi } from "@tanstack/react-form";
import { Input } from "../primitives/input";
import { FieldShell, type FieldChrome } from "./field";

export interface TextFieldProps extends FieldChrome {
  field: AnyFieldApi;
  type?: "text" | "email" | "url" | "number" | "search";
  placeholder?: string;
  autoComplete?: string;
  disabled?: boolean;
}

export function TextField({ field, type = "text", placeholder, autoComplete, disabled, ...chrome }: TextFieldProps) {
  return (
    <FieldShell field={field} {...chrome}>
      {({ id, describedBy, invalid }) => (
        <Input
          id={id}
          name={field.name}
          type={type}
          value={String(field.state.value ?? "")}
          onChange={(event) => field.handleChange(event.target.value)}
          onBlur={field.handleBlur}
          aria-invalid={invalid || undefined}
          aria-required={chrome.required || undefined}
          {...(describedBy ? { "aria-describedby": describedBy } : {})}
          {...(placeholder ? { placeholder } : {})}
          {...(autoComplete ? { autoComplete } : {})}
          {...(disabled ? { disabled } : {})}
        />
      )}
    </FieldShell>
  );
}
