import type { AnyFieldApi } from "@tanstack/react-form";
import { Select, SelectContent, SelectItem, SelectTrigger } from "../primitives/select";
import { FieldShell, type FieldChrome } from "./field";

export interface FieldOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SelectFieldProps extends FieldChrome {
  field: AnyFieldApi;
  options: readonly FieldOption[];
  placeholder: string;
  disabled?: boolean;
}

export function SelectField({ field, options, placeholder, disabled, ...chrome }: SelectFieldProps) {
  const labels = new Map(options.map((option) => [option.value, option.label]));
  return (
    <FieldShell field={field} {...chrome}>
      {({ id, describedBy, invalid }) => (
        <Select
          value={(field.state.value as string | undefined) || null}
          onValueChange={(value) => field.handleChange(value ?? "")}
          {...(disabled ? { disabled } : {})}
        >
          <SelectTrigger
            id={id}
            placeholder={placeholder}
            renderValue={(value) => labels.get(String(value)) ?? String(value)}
            onBlur={field.handleBlur}
            aria-invalid={invalid || undefined}
            aria-required={chrome.required || undefined}
            {...(describedBy ? { "aria-describedby": describedBy } : {})}
          />
          <SelectContent>
            {options.map((option) => (
              <SelectItem key={option.value} value={option.value} {...(option.disabled ? { disabled: true } : {})}>
                {option.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
    </FieldShell>
  );
}
