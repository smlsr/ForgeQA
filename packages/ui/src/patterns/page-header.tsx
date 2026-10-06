import type { ComponentProps, ReactNode } from "react";
import { cn } from "../lib/cn";

export interface PageHeaderProps extends Omit<ComponentProps<"div">, "title"> {
  title: ReactNode;
  description?: ReactNode;
  /** Status chips, counters and buttons shown to the right of the title. */
  actions?: ReactNode;
  breadcrumb?: ReactNode;
}

export function PageHeader({ title, description, actions, breadcrumb, className, ...props }: PageHeaderProps) {
  return (
    <div className={cn("flex flex-col gap-1", className)} {...props}>
      {breadcrumb ? <div className="text-[13px] text-muted-foreground">{breadcrumb}</div> : null}
      <div className="flex items-center gap-3">
        <h1 className="text-xl font-semibold">{title}</h1>
        <span className="flex-1" />
        {actions ? <div className="flex items-center gap-2">{actions}</div> : null}
      </div>
      {description ? <p className="text-[13px] text-muted-foreground">{description}</p> : null}
    </div>
  );
}
