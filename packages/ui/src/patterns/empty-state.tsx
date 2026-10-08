import type { ComponentProps, ReactNode } from "react";
import { cn } from "../lib/cn";

export interface StateBlockProps extends Omit<ComponentProps<"div">, "title"> {
  title: string;
  description?: string;
  /** The primary action: a Button, a link, or both. */
  action?: ReactNode;
  icon?: ReactNode;
}

/** Shared frame for the page states (empty, error, forbidden, not found). */
export function StateBlock({ title, description, action, icon, className, children, ...props }: StateBlockProps) {
  return (
    <div
      className={cn(
        "flex flex-col items-center gap-2 rounded-lg border border-border bg-card px-6 py-10 text-center text-foreground",
        className,
      )}
      {...props}
    >
      {icon ? <div aria-hidden="true" className="text-muted-foreground">{icon}</div> : null}
      <h2 className="text-base font-semibold">{title}</h2>
      {description ? <p className="max-w-prose text-[13px] text-muted-foreground">{description}</p> : null}
      {children}
      {action ? <div className="mt-2 flex gap-2">{action}</div> : null}
    </div>
  );
}

export type EmptyStateProps = StateBlockProps;

/** One sentence plus the primary action. */
export function EmptyState(props: EmptyStateProps) {
  return <StateBlock data-state="empty" {...props} />;
}
