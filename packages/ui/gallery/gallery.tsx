import { useMemo } from "react";
import { createCatalog, type CatalogEntry } from "../src/fixtures/catalog";
import { ShadowRootDemo } from "./shadow-root-demo";

const params = new URLSearchParams(location.search);
const theme = params.get("theme") === "dark" ? "dark" : "light";
const only = params.get("section");

const extras: CatalogEntry[] = [
  { module: "shadow-root", kind: "primitive", title: "Dialog in a shadow root", render: () => <ShadowRootDemo /> },
];

function link(search: Record<string, string>): string {
  const next = new URLSearchParams(params);
  for (const [key, value] of Object.entries(search)) next.set(key, value);
  return `?${next.toString()}`;
}

export function Gallery() {
  const entries = useMemo(() => [...createCatalog({ editorTheme: theme }), ...extras], []);
  const visible = only && only !== "all" ? entries.filter((entry) => entry.module === only) : entries;
  return (
    <div className="min-h-screen bg-background p-6 text-foreground">
      <header className="mb-6 flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-border pb-3">
        <h1 className="text-lg font-semibold">@forge-qa/ui gallery</h1>
        <nav aria-label="Gallery" className="flex flex-wrap gap-x-3 gap-y-1 text-[13px]">
          <a className="text-primary underline" href={link({ section: "all" })}>
            All
          </a>
          {entries.map((entry) => (
            <a key={entry.module} className="text-primary underline" href={link({ section: entry.module })}>
              {entry.title}
            </a>
          ))}
        </nav>
        <span className="flex-1" />
        <a className="text-[13px] text-primary underline" href={link({ theme: theme === "dark" ? "light" : "dark" })}>
          {theme === "dark" ? "Light theme" : "Dark theme"}
        </a>
      </header>
      <main className="flex flex-col gap-8">
        {visible.map((entry) => (
          <section key={entry.module} data-gallery-section={entry.module} aria-labelledby={`gallery-${entry.module}`} className="flex flex-col gap-3">
            <h2 id={`gallery-${entry.module}`} className="text-sm font-semibold uppercase tracking-[.07em] text-muted-foreground">
              {entry.title} <span className="font-mono text-xs normal-case">{entry.kind}</span>
            </h2>
            <div data-gallery-fixture={entry.module}>{entry.render()}</div>
          </section>
        ))}
      </main>
    </div>
  );
}
