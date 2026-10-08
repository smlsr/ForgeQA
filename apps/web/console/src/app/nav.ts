import type { NavGroup, NavItem } from "@forge-qa/ui/patterns/side-nav";

export const VOICE_SKILL_KEY = "twoway-voice-e2e";

export interface ConsoleNavItem {
  id: string;
  label: string;
  href: string;
  /** The item is listed only while the project has this skill enabled. */
  requiresSkill?: string;
  /** Which shell counter feeds the pill on this item. */
  counter?: "approvals" | "manual";
}

export interface ConsoleNavGroup {
  id: string;
  label: string;
  items: ConsoleNavItem[];
}

/** Shell nav of FORGEQA/spec/SCREENS.md. Pages that no ticket has built yet resolve to "Coming soon". */
export const CONSOLE_NAV: readonly ConsoleNavGroup[] = [
  {
    id: "work",
    label: "Work",
    items: [
      { id: "dashboard", label: "Dashboard", href: "/qa" },
      { id: "queue", label: "Work queue", href: "/qa/queue" },
      { id: "manual", label: "Manual QA", href: "/qa/queue/manual", counter: "manual" },
      { id: "tickets", label: "Tickets", href: "/qa/tickets" },
      { id: "runs", label: "Runs", href: "/qa/runs" },
      { id: "approvals", label: "Approvals", href: "/qa/approvals", counter: "approvals" },
    ],
  },
  {
    id: "proof",
    label: "Proof",
    items: [
      { id: "steps", label: "Steps", href: "/qa/steps" },
      { id: "inventory", label: "Inventory", href: "/qa/inventory" },
      { id: "library", label: "Library", href: "/qa/library" },
      { id: "strategies", label: "Strategies", href: "/qa/strategies" },
      { id: "skills", label: "Skills", href: "/qa/skills" },
      { id: "datasets", label: "Datasets", href: "/qa/datasets" },
      { id: "voice", label: "Voice", href: "/qa/voice", requiresSkill: VOICE_SKILL_KEY },
    ],
  },
  {
    id: "system",
    label: "System",
    items: [
      { id: "repo", label: "Repo", href: "/qa/repo" },
      { id: "memory", label: "Memory", href: "/qa/memory" },
      { id: "scout", label: "Scout", href: "/qa/scout" },
      { id: "areas", label: "Areas & regression", href: "/qa/areas" },
      { id: "reports", label: "Reports", href: "/qa/reports" },
      { id: "config", label: "Config", href: "/qa/config" },
      { id: "setup", label: "Setup", href: "/qa/setup" },
      { id: "audit", label: "Audit", href: "/qa/audit" },
    ],
  },
];

export interface ShellCounters {
  approvals?: number | undefined;
  manual?: number | undefined;
}

/** Drops items whose skill is off and attaches the counters, producing what `SideNav` renders. */
export function buildNavGroups(
  enabledSkills: ReadonlySet<string>,
  counters: ShellCounters = {},
): NavGroup[] {
  return CONSOLE_NAV.map((group) => ({
    id: group.id,
    label: group.label,
    items: group.items
      .filter((item) => item.requiresSkill === undefined || enabledSkills.has(item.requiresSkill))
      .map((item): NavItem => {
        const count = item.counter === undefined ? undefined : counters[item.counter];
        return {
          id: item.id,
          label: item.label,
          href: item.href,
          ...(count !== undefined && count > 0 ? { badge: count, badgeLabel: `${count} pending` } : {}),
        };
      }),
  }));
}

/** The nav item whose route is the longest prefix of the pathname; `/qa` matches only itself. */
export function currentNavId(pathname: string): string | undefined {
  const path = pathname.length > 1 ? pathname.replace(/\/+$/, "") : pathname;
  let best: { id: string; length: number } | undefined;
  for (const group of CONSOLE_NAV) {
    for (const item of group.items) {
      const matches = item.href === "/qa" ? path === "/qa" : path === item.href || path.startsWith(`${item.href}/`);
      if (matches && (best === undefined || item.href.length > best.length)) {
        best = { id: item.id, length: item.href.length };
      }
    }
  }
  return best?.id;
}
