import { cn } from "../lib/cn";
import { Menu, MenuContent, MenuRadioGroup, MenuRadioItem, MenuTrigger } from "../primitives/menu";

export interface ProjectOption {
  id: string;
  name: string;
  /** Short key, for example HOS. */
  key: string;
  /** Secondary text, for example the tenant. */
  detail?: string;
}

export interface ProjectSwitcherProps {
  /** Text in front of the key on the trigger, for example "Project". */
  label: string;
  projects: ProjectOption[];
  currentId: string;
  onSelect: (projectId: string) => void;
  /** Accessible name of the list of projects. */
  menuLabel: string;
  /** Open on first render. For stories and tests. */
  defaultOpen?: boolean;
  className?: string;
}

/** Props only: the app owns where projects come from and what selecting one does. */
export function ProjectSwitcher({ label, projects, currentId, onSelect, menuLabel, defaultOpen, className }: ProjectSwitcherProps) {
  const current = projects.find((project) => project.id === currentId);
  return (
    <Menu {...(defaultOpen ? { defaultOpen } : {})}>
      <MenuTrigger
        className={cn(
          "flex items-center gap-2 rounded-md border border-border bg-background px-2.5 py-1 text-[13px] text-foreground",
          className,
        )}
      >
        <span>{label}</span>
        <b>{current?.key ?? "—"}</b>
        {current?.detail ? <small className="text-muted-foreground">{current.name} · {current.detail}</small> : null}
        <svg aria-hidden="true" viewBox="0 0 12 12" className="size-3" fill="none" stroke="currentColor" strokeWidth="1.5">
          <path d="M3 4.5l3 3 3-3" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      </MenuTrigger>
      <MenuContent align="start" aria-label={menuLabel}>
        <MenuRadioGroup value={currentId} onValueChange={(value) => onSelect(String(value))}>
          {projects.map((project) => (
            <MenuRadioItem key={project.id} value={project.id}>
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
