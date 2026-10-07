import { Input } from "@forge-qa/ui/primitives/input";
import { Label } from "@forge-qa/ui/primitives/label";
import { Select, SelectContent, SelectItem, SelectTrigger } from "@forge-qa/ui/primitives/select";
import { useId } from "react";
import { cx } from "../model/cx";

export interface TextInputProps {
  label: string;
  value: string;
  onChange: (value: string) => void;
  type?: "text" | "number";
  /** Id of a `<datalist>` that offers completions. */
  list?: string;
  placeholder?: string;
  className?: string;
  /** Hide the visible label; the control keeps its accessible name. */
  hideLabel?: boolean;
  disabled?: boolean;
  mono?: boolean;
}

/** A labelled input bound to draft state (the turn and expectation grids), not to a TanStack Form field. */
export function TextInput({ label, value, onChange, type = "text", list, placeholder, className, hideLabel, disabled, mono }: TextInputProps) {
  const id = useId();
  return (
    <div className={cx("flex min-w-0 flex-col gap-1", className)}>
      <Label htmlFor={id} className={hideLabel ? "sr-only" : undefined}>
        {label}
      </Label>
      <Input
        id={id}
        type={type}
        value={value}
        onChange={(event) => onChange(event.target.value)}
        {...(list === undefined ? {} : { list })}
        {...(placeholder === undefined ? {} : { placeholder })}
        {...(disabled ? { disabled } : {})}
        {...(mono ? { className: "font-mono" } : {})}
      />
    </div>
  );
}

export interface PickProps {
  label: string;
  value: string;
  options: readonly { value: string; label: string }[];
  onChange: (value: string) => void;
  placeholder?: string;
  className?: string;
}

/** A Select with an accessible name and no visible label, for table cells and toolbars. */
export function Pick({ label, value, options, onChange, placeholder = "Choose", className }: PickProps) {
  const labels = new Map(options.map((option) => [option.value, option.label]));
  return (
    <Select value={value === "" ? null : value} onValueChange={(next) => onChange(next ?? "")}>
      <SelectTrigger
        aria-label={label}
        placeholder={placeholder}
        renderValue={(current) => labels.get(String(current)) ?? String(current)}
        {...(className === undefined ? {} : { className })}
      />
      <SelectContent>
        {options.map((option) => (
          <SelectItem key={option.value} value={option.value}>
            {option.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
