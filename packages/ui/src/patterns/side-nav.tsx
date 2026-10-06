import type { ReactNode } from "react";
import { cn } from "../lib/cn";

export interface NavItem {
  id: string;
  label: string;
  href: string;
  /** Pending count shown as a pill. */
  badge?: number;
  /** Text read out for the pill, for example "2 pending". */
  badgeLabel?: string;
}

export interface NavGroup {
  id: string;
  label: string;
  items: NavItem[];
}

export interface NavLinkRenderProps {
  item: NavItem;
  className: string;
  current: boolean;
  children: ReactNode;
}

export interface SideNavProps {
  /** Accessible name of the navigation landmark. */
  ariaLabel: string;
  brand: ReactNode;
  groups: NavGroup[];
  currentId?: string;
  /** Lets the app plug its router's Link in; defaults to a plain anchor. */
  renderLink?: (props: NavLinkRenderProps) => ReactNode;
  className?: string;
}

const linkClass =
  "flex items-center justify-between rounded-md px-2.5 py-1.5 text-[13px] text-ground-foreground no-underline hover:bg-white/5 aria-[current=page]:bg-accent/15 aria-[current=page]:font-semibold aria-[current=page]:text-white aria-[current=page]:shadow-[inset_3px_0_0_var(--fqa-accent)]";

export function SideNav({ ariaLabel, brand, groups, currentId, renderLink, className }: SideNavProps) {
  return (
    <nav
      aria-label={ariaLabel}
      className={cn("flex h-full min-h-0 w-56 shrink-0 flex-col gap-0.5 overflow-y-auto bg-ground px-2.5 py-3.5 text-ground-foreground", className)}
    >
      <div className="flex items-center gap-2.5 px-2.5 pb-3.5 pt-1.5 text-[13px] font-semibold tracking-[.06em] text-white">{brand}</div>
      {groups.map((group) => (
        <div key={group.id} role="group" aria-labelledby={`fqa-nav-${group.id}`} className="flex flex-col gap-0.5">
          <div
            id={`fqa-nav-${group.id}`}
            className="px-2.5 pb-1 pt-3 text-[10.5px] uppercase tracking-[.1em] text-ground-muted"
          >
            {group.label}
          </div>
          {group.items.map((item) => {
            const current = item.id === currentId;
            const content = (
              <>
                <span>{item.label}</span>{" "}
                {item.badge !== undefined && item.badge > 0 ? (
                  <span className="rounded-full bg-fail px-1.5 text-[11px] font-semibold text-white dark:text-ground">
                    <span aria-hidden="true">{item.badge}</span>
                    <span className="sr-only">{item.badgeLabel ?? String(item.badge)}</span>
                  </span>
                ) : null}
              </>
            );
            if (renderLink) return <div key={item.id}>{renderLink({ item, className: linkClass, current, children: content })}</div>;
            return (
              <a key={item.id} href={item.href} className={linkClass} {...(current ? { "aria-current": "page" as const } : {})}>
                {content}
              </a>
            );
          })}
        </div>
      ))}
    </nav>
  );
}

export function NavBrandMark() {
  return <i aria-hidden="true" className="inline-block size-[22px] rounded-[5px] bg-primary shadow-[inset_0_0_0_5px_var(--fqa-accent)]" />;
}
