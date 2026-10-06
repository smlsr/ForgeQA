import type { AnyFieldApi } from "@tanstack/react-form";
import { useId, type ReactNode } from "react";
import { cn } from "../lib/cn";
import { Label } from "../primitives/label";

export interface FieldChrome {
  label: string;
  description?: string;
  /** Marks the control as required for assistive technology and shows the marker text. */
  required?: boolean;
  requiredLabel?: string;
  className?: string;
}

export function fieldErrors(field: AnyFieldApi): string[] {
  const meta = field.state.meta;
  const submitted = field.form.state.submissionAttempts > 0;
  if (!meta.isTouched && !submitted) return [];
  const messages = meta.errors
    .map((error: unknown) => (typeof error === "string" ? error : ((error as { message?: string } | null)?.message ?? "")))
    .filter((message: string) => message.length > 0);
  return [...new Set(messages)];
}

export interface FieldShellProps extends FieldChrome {
  field: AnyFieldApi;
  /** Receives the ids that wire the control to its description and errors. */
  children: (control: { id: string; describedBy: string | undefined; invalid: boolean }) => ReactNode;
  /** Render the label as a legend inside a fieldset (for groups of controls). */
  group?: boolean;
}

/** Label, description and error text around one bound control. Errors appear after the field is touched or a submit was tried. */
export function FieldShell({ field, label, description, required, requiredLabel, className, children, group }: FieldShellProps) {
  const base = useId();
  const id = `${base}-control`;
  const descriptionId = `${base}-description`;
  const errorId = `${base}-error`;
  const errors = fieldErrors(field);
  const invalid = errors.length > 0;
  const describedBy = [description ? descriptionId : null, invalid ? errorId : null].filter(Boolean).join(" ") || undefined;

  const labelContent = (
    <>
      {label}
      {required && requiredLabel ? <span className="ml-1 text-xs font-normal text-muted-foreground">{requiredLabel}</span> : null}
    </>
  );
  const body = (
    <>
      {description ? (
        <p id={descriptionId} className="text-xs text-muted-foreground">
          {description}
        </p>
      ) : null}
      {children({ id, describedBy, invalid })}
      {invalid ? (
        <p id={errorId} role="alert" className="border-l-2 border-fail bg-fail-soft px-2 py-1 text-xs text-fail">
          {errors.join(" ")}
        </p>
      ) : null}
    </>
  );

  if (group) {
    return (
      <fieldset className={cn("flex min-w-0 flex-col gap-1.5", className)} {...(describedBy ? { "aria-describedby": describedBy } : {})}>
        <legend className="mb-1 text-[13px] font-medium">{labelContent}</legend>
        {body}
      </fieldset>
    );
  }
  return (
    <div className={cn("flex min-w-0 flex-col gap-1.5", className)}>
      <Label htmlFor={id}>{labelContent}</Label>
      {body}
    </div>
  );
}
