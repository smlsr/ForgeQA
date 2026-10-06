import type { Row } from "./common";

export type LibraryRow = Row & {
  skillKey: string;
  path: string;
  name: string;
  reusable: boolean;
  area: string;
  approval: "candidate" | "approved" | "retired";
  acs: string[];
};

export function buildLibraryItem(overrides: Partial<LibraryRow> = {}): LibraryRow {
  return {
    id: "lib-1",
    projectId: "p-hos",
    skillKey: "gotest-unit",
    path: "pkg/settings/retention_test.go",
    name: "Retention default",
    reusable: true,
    area: "settings",
    approval: "approved",
    version: 1,
    acs: ["AC-1"],
    ...overrides,
  };
}

export function seedLibrary(): LibraryRow[] {
  return [
    buildLibraryItem(),
    buildLibraryItem({ id: "lib-2", skillKey: "playwright-ui", path: "web/settings.spec.ts", name: "Settings page", area: "settings", approval: "candidate", acs: ["AC-3"] }),
    buildLibraryItem({ id: "lib-3", name: "Export button", area: "reports", reusable: false, acs: ["AC-7"] }),
    buildLibraryItem({ id: "lib-loom", projectId: "p-loom", name: "Board load" }),
  ];
}
