import type { ComponentProps } from "react";
import { cn } from "../lib/cn";
import { Skeleton } from "../primitives/skeleton";

export interface LoadingProps extends ComponentProps<"div"> {
  /** Announced to screen readers; visually hidden. */
  label: string;
  rows?: number;
}

/** Skeleton rows with fixed height, so the page does not jump when data arrives. */
export function Loading({ label, rows = 4, className, ...props }: LoadingProps) {
  return (
    <div role="status" aria-live="polite" data-state="loading" className={cn("flex flex-col gap-2", className)} {...props}>
      <span className="sr-only">{label}</span>
      {Array.from({ length: rows }, (_, index) => (
        <Skeleton key={index} className="h-8 w-full" />
      ))}
    </div>
  );
}
