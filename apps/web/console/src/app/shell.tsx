import { useSession } from "@forge-qa/platform/react";
import { Badge } from "@forge-qa/ui/primitives/badge";
import { EmptyState } from "@forge-qa/ui/patterns/empty-state";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { AppShell, ShellHeader } from "@forge-qa/ui/patterns/app-shell";
import { ProjectSwitcher } from "@forge-qa/ui/patterns/project-switcher";
import { NavBrandMark, SideNav, type NavLinkRenderProps } from "@forge-qa/ui/patterns/side-nav";
import { Menu, MenuContent, MenuGroup, MenuGroupLabel, MenuItem, MenuTrigger } from "@forge-qa/ui/primitives/menu";
import { Navigate, Outlet, useChildMatches, useLocation, useRouter } from "@tanstack/react-router";
import { useEffect, type ReactNode } from "react";
import { useProjects, type Project } from "../api/projects";
import { isSkillEnabled, useSkills } from "../api/skills";
import { ErrorView } from "./error-view";
import { ComingSoon } from "./coming-soon";
import { buildNavGroups, currentNavId, VOICE_SKILL_KEY } from "./nav";
import { useShellCounts } from "./shell-counts";

const FULL_PAGE = "flex h-full items-start justify-center p-8";

/** Authenticated layout of /qa: nothing renders until the session, the project list and a project are settled. */
export function ConsoleLayout() {
  const session = useSession();
  const href = useLocation({ select: (location) => location.href });
  if (session.status === "signed-out") {
    return <Navigate to="/qa/login" search={{ redirect: href }} replace />;
  }
  if (session.status === "loading") return <FullPage><Loading label="Loading session" rows={3} /></FullPage>;
  return <SignedInShell />;
}

function FullPage({ children }: { children: ReactNode }) {
  return <div className={FULL_PAGE}><div className="w-full max-w-xl">{children}</div></div>;
}

function SignedInShell() {
  const session = useSession();
  const projects = useProjects();
  const list = projects.data;
  const projectId = session.projectId;
  const known = projectId !== null && (list?.some((project) => project.id === projectId) ?? false);

  const first = list?.[0];
  useEffect(() => {
    if (first !== undefined && !known) void session.selectProject(first.id);
  }, [first, known, session]);

  if (projects.isPending) return <FullPage><Loading label="Loading projects" rows={3} /></FullPage>;
  if (projects.isError) {
    return <FullPage><ErrorView error={projects.error} onRetry={() => void projects.refetch()} /></FullPage>;
  }
  if (list === undefined || list.length === 0) {
    return (
      <FullPage>
        <EmptyState
          data-state="no-project"
          title="No project yet"
          description="Your account has no project. Ask an administrator to add you to one, then reload."
        />
      </FullPage>
    );
  }
  if (!known) return <FullPage><Loading label="Selecting project" rows={3} /></FullPage>;
  return <ProjectShell projects={list} projectId={projectId} />;
}

function ProjectShell({ projects, projectId }: { projects: Project[]; projectId: string }) {
  const session = useSession();
  const router = useRouter();
  const pathname = useLocation({ select: (location) => location.pathname });
  const skills = useSkills(projectId);
  const counts = useShellCounts(projectId);

  const enabledSkills = new Set<string>();
  if (isSkillEnabled(skills.data, VOICE_SKILL_KEY)) enabledSkills.add(VOICE_SKILL_KEY);
  const groups = buildNavGroups(enabledSkills, {
    approvals: counts.data?.approvalsPending,
    manual: counts.data?.manualPending,
  });
  const approvals = counts.data?.approvalsPending ?? 0;
  const current = projects.find((project) => project.id === projectId);

  const navigate = (href: string) => router.history.push(href);

  return (
    <AppShell
      skipLinkLabel="Skip to content"
      sidebar={
        <SideNav
          ariaLabel="Main"
          brand={
            <>
              <NavBrandMark />
              FORGE-QA
            </>
          }
          groups={groups}
          {...(currentNavId(pathname) === undefined ? {} : { currentId: currentNavId(pathname) as string })}
          renderLink={(props) => <NavAnchor {...props} onNavigate={navigate} />}
        />
      }
      header={
        <ShellHeader>
          <ProjectSwitcher
            label="Project"
            menuLabel="Projects"
            currentId={projectId}
            projects={projects.map((project) => ({
              id: project.id,
              name: project.name,
              key: project.key,
              detail: `tenant ${project.tenantId}`,
            }))}
            onSelect={(next) => void session.selectProject(next)}
          />
          <span className="flex-1" />
          {approvals > 0 ? (
            <a
              href="/qa/approvals"
              onClick={(event) => followInApp(event, navigate)}
              className="flex items-center gap-1.5 rounded-full border border-awaiting px-2.5 py-0.5 text-[12px] font-semibold text-awaiting no-underline"
            >
              Approvals <Badge variant="count">{approvals}</Badge>
              <span className="sr-only">pending</span>
            </a>
          ) : null}
          <Menu>
            <MenuTrigger className="rounded-md border border-border bg-background px-2.5 py-1 text-[13px] text-foreground">
              Account
            </MenuTrigger>
            <MenuContent align="end" aria-label="Account">
              <MenuGroup>
                <MenuGroupLabel>{current === undefined ? "Signed in" : `Signed in · ${current.key}`}</MenuGroupLabel>
                <MenuItem onClick={() => void session.signOut()}>Sign out</MenuItem>
              </MenuGroup>
            </MenuContent>
          </Menu>
        </ShellHeader>
      }
    >
      <PageSlot />
    </AppShell>
  );
}

/** The matched page, or "Coming soon" for /qa itself until the dashboard ticket adds its index route. */
function PageSlot() {
  const children = useChildMatches();
  return children.length === 0 ? <ComingSoon /> : <Outlet />;
}

function followInApp(event: React.MouseEvent<HTMLAnchorElement>, navigate: (href: string) => void) {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  event.preventDefault();
  navigate(event.currentTarget.getAttribute("href") ?? "/qa");
}

function NavAnchor({ item, className, current, children, onNavigate }: NavLinkRenderProps & { onNavigate: (href: string) => void }) {
  return (
    <a
      href={item.href}
      className={className}
      {...(current ? { "aria-current": "page" as const } : {})}
      onClick={(event) => followInApp(event, onNavigate)}
    >
      {children}
    </a>
  );
}
