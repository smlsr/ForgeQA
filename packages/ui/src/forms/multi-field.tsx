import type { AnyFieldApi } from "@tanstack/react-form";
import { Checkbox } from "../primitives/checkbox";
import { ControlLabel } from "../primitives/label";
import { FieldShell, type FieldChrome } from "./field";
import type { FieldOption } from "./select-field";

export interface MultiFieldProps extends FieldChrome {
  field: AnyFieldApi;
  options: readonly FieldOption[];
}

/** Several picks out of a short list, as a group of labelled checkboxes. The value is a string array. */
export function MultiField({ field, options, ...chrome }: MultiFieldProps) {
  const selected = new Set<string>((field.state.value as string[] | undefined) ?? []);
  const toggle = (value: string, checked: boolean) => {
    const next = new Set(selected);
    if (checked) next.add(value);
    else next.delete(value);
    field.handleChange(options.filter((option) => next.has(option.value)).map((option) => option.value));
  };
  return (
    <FieldShell field={field} group {...chrome}>
      {() => (
        <div className="flex flex-col gap-1.5">
          {options.map((option) => (
            <ControlLabel key={option.value}>
              <Checkbox
                checked={selected.has(option.value)}
                onCheckedChange={(checked) => toggle(option.value, checked)}
                onBlur={field.handleBlur}
                name={field.name}
                {...(option.disabled ? { disabled: true } : {})}
              />
              {option.label}
            </ControlLabel>
          ))}
        </div>
      )}
    </FieldShell>
  );
}
