import type { ProjectOption } from "@forge-qa/ui/patterns/project-switcher";
import { Menu, MenuContent, MenuRadioGroup, MenuRadioItem, MenuTrigger } from "@forge-qa/ui/primitives/menu";

export interface ShellProjectSwitcherProps {
  projects: ProjectOption[];
  currentId: string;
  onSelect: (projectId: string) => void;
}

/**
 * The header's project switcher. It is the `@forge-qa/ui` pattern with one difference: choosing a project
 * closes the list, which the pattern does not offer (Base UI keeps a radio menu open by default).
 */
export function ShellProjectSwitcher({ projects, currentId, onSelect }: ShellProjectSwitcherProps) {
  const current = projects.find((project) => project.id === currentId);
  return (
    <Menu>
      <MenuTrigger className="flex items-center gap-2 rounded-md border border-border bg-background px-2.5 py-1 text-[13px] text-foreground">
        <span>Project</span> <b>{current?.key ?? "—"}</b>{" "}
        {current?.detail ? (
          <small className="text-muted-foreground">
            {current.name} · {current.detail}
          </small>
        ) : null}
        <svg aria-hidden="true" viewBox="0 0 12 12" className="size-3" fill="none" stroke="currentColor" strokeWidth="1.5">
          <path d="M3 4.5l3 3 3-3" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </MenuTrigger>
      <MenuContent align="start" aria-label="Projects">
        <MenuRadioGroup value={currentId} onValueChange={(value) => onSelect(String(value))}>
          {projects.map((project) => (
            <MenuRadioItem key={project.id} value={project.id} closeOnClick>
              <span className="flex flex-col">
                <span>
                  {project.name} <span className="font-mono text-xs text-muted-foreground">{project.key}</span>
                </span>
                {project.detail ? <span className="text-xs text-muted-foreground">{project.detail}</span> : null}
              </span>
            </MenuRadioItem>
          ))}
        </MenuRadioGroup>
      </MenuContent>
    </Menu>
  );
}
