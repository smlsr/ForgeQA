import type { ComponentProps, ReactNode } from "react";
import { cn } from "../lib/cn";

export interface AppShellProps {
  /** A SideNav. */
  sidebar: ReactNode;
  /** A ShellHeader holding the project switcher, search, counters and the user. */
  header: ReactNode;
  /** Text of the first focusable link, which jumps past the navigation. */
  skipLinkLabel: string;
  children: ReactNode;
  className?: string;
}

const MAIN_ID = "fqa-main";

export function AppShell({ sidebar, header, skipLinkLabel, children, className }: AppShellProps) {
  return (
    <div className={cn("relative flex h-full min-h-0 w-full overflow-hidden bg-background text-foreground", className)}>
      <a
        href={`#${MAIN_ID}`}
        className="sr-only focus:not-sr-only focus:absolute focus:left-2 focus:top-2 focus:z-50 focus:rounded-md focus:bg-card focus:px-3 focus:py-1.5"
      >
        {skipLinkLabel}
      </a>
      {sidebar}
      <div className="flex min-w-0 flex-1 flex-col">
        {header}
        <main id={MAIN_ID} tabIndex={-1} className="flex min-h-0 flex-1 flex-col gap-3.5 overflow-auto px-5 py-4 outline-none">
          {children}
        </main>
      </div>
    </div>
  );
}

export function ShellHeader({ className, ...props }: ComponentProps<"header">) {
  return (
    <header
      className={cn("flex h-[52px] shrink-0 items-center gap-4 border-b border-border bg-card px-5 text-foreground", className)}
      {...props}
    />
  );
}
