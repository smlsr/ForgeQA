import { cx } from "../model/cx";
import { Link } from "@tanstack/react-router";

type Section = "scenarios" | "routes" | "artifact-sources";

const SECTIONS: { id: Section; label: string; to: "/qa/voice" | "/qa/voice/routes" | "/qa/voice/artifact-sources" }[] = [
  { id: "scenarios", label: "Scenarios", to: "/qa/voice" },
  { id: "routes", label: "Routes", to: "/qa/voice/routes" },
  { id: "artifact-sources", label: "Artifact sources", to: "/qa/voice/artifact-sources" },
];

/** Section switch of the studio. Links, not tabs: each section is its own URL. */
export function VoiceTabs({ current }: { current: Section }) {
  return (
    <nav aria-label="Voice studio sections" className="flex gap-0.5 border-b border-border">
      {SECTIONS.map((section) => (
        <Link
          key={section.id}
          to={section.to}
          {...(section.id === current ? { "aria-current": "page" as const } : {})}
          className={cx(
            "px-3 py-1.5 text-[13px] text-muted-foreground no-underline",
            section.id === current && "font-semibold text-foreground shadow-[inset_0_-2px_0_var(--fqa-primary)]",
          )}
        >
          {section.label}
        </Link>
      ))}
    </nav>
  );
}
