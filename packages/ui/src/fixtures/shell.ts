import type { NavGroup } from "../patterns/side-nav";
import type { ProjectOption } from "../patterns/project-switcher";

export const navGroups: NavGroup[] = [
  {
    id: "work",
    label: "Work",
    items: [
      { id: "dashboard", label: "Dashboard", href: "#dashboard" },
      { id: "queue", label: "Work queue", href: "#queue" },
      { id: "manual", label: "Manual QA", href: "#manual", badge: 2, badgeLabel: "2 pending" },
      { id: "tickets", label: "Tickets", href: "#tickets" },
      { id: "runs", label: "Runs", href: "#runs" },
      { id: "approvals", label: "Approvals", href: "#approvals", badge: 3, badgeLabel: "3 pending" },
    ],
  },
  {
    id: "proof",
    label: "Proof",
    items: [
      { id: "steps", label: "Steps", href: "#steps" },
      { id: "inventory", label: "Inventory", href: "#inventory" },
      { id: "library", label: "Library", href: "#library" },
    ],
  },
  {
    id: "system",
    label: "System",
    items: [
      { id: "repo", label: "Repo", href: "#repo" },
      { id: "config", label: "Config", href: "#config" },
      { id: "audit", label: "Audit", href: "#audit" },
    ],
  },
];

export const projects: ProjectOption[] = [
  { id: "p-hos", name: "HumanifyOS", key: "HOS", detail: "tenant t1" },
  { id: "p-loom", name: "Loom", key: "LOOM", detail: "tenant t1" },
];
