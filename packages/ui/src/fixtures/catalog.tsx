import { useForm } from "@tanstack/react-form";
import { useEffect, useState, type ReactNode } from "react";
import { z } from "zod";
import { oneOfMany, requiredText, yamlText } from "../forms/validators";
import { MultiField } from "../forms/multi-field";
import { SecretField } from "../forms/secret-field";
import { SelectField } from "../forms/select-field";
import { TextField } from "../forms/text-field";
import { YamlField } from "../forms/yaml-field";
import type { MonacoLoader } from "../internal/monaco-runtime";
import { AcMatrix } from "../patterns/ac-matrix";
import { AppShell, ShellHeader } from "../patterns/app-shell";
import { Chart } from "../patterns/chart";
import { CodeEditor } from "../patterns/code-editor";
import { CostBar } from "../patterns/cost-bar";
import { Countdown } from "../patterns/countdown";
import { DataTable } from "../patterns/data-table";
import { DiffEditor } from "../patterns/diff-editor";
import { EmptyState } from "../patterns/empty-state";
import { ErrorState } from "../patterns/error-state";
import { parseJunitXml, parseWebVtt, type JunitStatus } from "../patterns/evidence-parsers";
import { EvidenceViewer } from "../patterns/evidence-viewer";
import { Forbidden } from "../patterns/forbidden";
import { JsonView } from "../patterns/json-view";
import { Loading } from "../patterns/loading";
import { Markdown } from "../patterns/markdown";
import { NotFoundInProject } from "../patterns/not-found-in-project";
import { PageHeader } from "../patterns/page-header";
import { NavBrandMark, SideNav } from "../patterns/side-nav";
import { ProjectSwitcher } from "../patterns/project-switcher";
import { StageTimeline } from "../patterns/stage-timeline";
import { StatusChip } from "../patterns/status-chip";
import { Badge } from "../primitives/badge";
import { Button } from "../primitives/button";
import { Card, CardContent, CardDescription, CardFooter, CardHeader, CardTitle } from "../primitives/card";
import { Checkbox } from "../primitives/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
  DialogClose,
} from "../primitives/dialog";
import {
  Drawer,
  DrawerContent,
  DrawerDescription,
  DrawerFooter,
  DrawerHeader,
  DrawerTitle,
  DrawerTrigger,
} from "../primitives/drawer";
import { Input } from "../primitives/input";
import { ControlLabel, Label } from "../primitives/label";
import { Menu, MenuContent, MenuGroup, MenuGroupLabel, MenuItem, MenuSeparator, MenuTrigger } from "../primitives/menu";
import { Popover, PopoverContent, PopoverDescription, PopoverTitle, PopoverTrigger } from "../primitives/popover";
import { Radio, RadioGroup } from "../primitives/radio";
import { ScrollArea } from "../primitives/scroll-area";
import { Select, SelectContent, SelectItem, SelectTrigger } from "../primitives/select";
import { Separator } from "../primitives/separator";
import { Skeleton } from "../primitives/skeleton";
import { Switch } from "../primitives/switch";
import { Table, TableBody, TableCaption, TableCell, TableHead, TableHeader, TableRow } from "../primitives/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../primitives/tabs";
import { ToastProvider, useToast } from "../primitives/toast";
import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "../primitives/tooltip";
import { statuses, type Status, type ThemeName } from "../tokens/tokens";
import { chaptersVtt, junitXml, logLines, transcriptTurns } from "./evidence";
import { chartData, jsonSample, markdownSample, runColumns, runRows, yamlSample } from "./misc";
import { navGroups, projects } from "./shell";

export type CatalogKind = "primitive" | "pattern" | "form";

export interface CatalogEntry {
  /** File name of the module this entry exercises, without the extension. */
  module: string;
  kind: CatalogKind;
  title: string;
  /** The component with fixture data, as the gallery shows it. */
  render: () => ReactNode;
  /** The same component with its popup open, for components that render into a portal. */
  renderOpen?: () => ReactNode;
  /** What proves the popup is open: an ARIA role, or visible text when the popup has no role of its own. */
  opened?: { role: string } | { text: string };
}

export interface CatalogOptions {
  /** Replaces the Monaco loader. Tests pass one that never resolves. */
  monacoLoader?: MonacoLoader;
  /** Fixed clock for Countdown, so screenshots do not move. */
  now?: () => number;
  /** URL of the fixture video. */
  videoSrc?: string;
  captionsSrc?: string;
  /** Theme the Monaco editors use; the rest follows the `dark` class. */
  editorTheme?: ThemeName;
}

const statusLabels: Record<Status, string> = {
  pass: "pass",
  fail: "fail",
  risk: "risk",
  kicked_back: "kicked back",
  awaiting: "awaiting",
  untested: "untested",
};

const junitLabels = {
  status: { passed: "passed", failed: "failed", error: "error", skipped: "skipped" } satisfies Record<JunitStatus, string>,
  tree: "Test results",
  summary: (totals: { tests: number; failed: number }) => `${totals.failed} failed of ${totals.tests}`,
  duration: (seconds: number) => `${seconds.toFixed(2)} s`,
};

const formatClock = (seconds: number) => `${Math.floor(seconds / 60)}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;

function ToastFixture({ open }: { open: boolean }) {
  const toast = useToast();
  useEffect(() => {
    if (open) toast.add({ title: "Run started", description: "HOS-77 pass 3 is running.", timeout: 0 });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  return (
    <Button variant="outline" onClick={() => toast.add({ title: "Saved", description: "Retention is 31 days.", timeout: 0 })}>
      Show toast
    </Button>
  );
}

const formSchema = z.object({
    name: requiredText("Name is required"),
    env: z.string().min(1, "Choose an environment"),
    scopes: oneOfMany(["runs", "evidence", "audit"], "Pick at least one scope"),
    config: yamlText(({ reason, line }) => `Invalid YAML at line ${line ?? "?"}: ${reason}`),
    token: z.string(),
  });

function FormFixture() {
  const form = useForm({
    defaultValues: { name: "", env: "", scopes: [] as string[], config: yamlSample, token: "" },
    validators: { onChange: formSchema, onBlur: formSchema },
    onSubmit: () => undefined,
  });
  return (
    <form
      className="flex max-w-md flex-col gap-3"
      onSubmit={(event) => {
        event.preventDefault();
        void form.handleSubmit();
      }}
    >
      <form.Field name="name">
        {(field) => <TextField field={field} label="Name" required requiredLabel="(required)" description="Shown in the list." />}
      </form.Field>
      <form.Field name="env">
        {(field) => (
          <SelectField
            field={field}
            label="Environment"
            placeholder="Choose"
            options={[
              { value: "local", label: "local-compose" },
              { value: "stage", label: "stage" },
            ]}
          />
        )}
      </form.Field>
      <form.Field name="scopes">
        {(field) => (
          <MultiField
            field={field}
            label="Scopes"
            options={[
              { value: "runs", label: "Runs" },
              { value: "evidence", label: "Evidence" },
              { value: "audit", label: "Audit" },
            ]}
          />
        )}
      </form.Field>
      <form.Field name="config">{(field) => <YamlField field={field} label="Thresholds (YAML)" rows={4} />}</form.Field>
      <form.Field name="token">
        {(field) => (
          <SecretField
            field={field}
            label="Connector token"
            isSet
            storedLabel="Stored"
            replaceLabel="Replace"
            cancelLabel="Cancel"
          />
        )}
      </form.Field>
      <Button type="submit">Save</Button>
    </form>
  );
}

function SelectFixture({ open }: { open: boolean }) {
  return (
    <Select defaultValue="local" {...(open ? { defaultOpen: true } : {})}>
      <SelectTrigger aria-label="Environment" renderValue={(value) => String(value)} />
      <SelectContent>
        <SelectItem value="local">local</SelectItem>
        <SelectItem value="stage">stage</SelectItem>
      </SelectContent>
    </Select>
  );
}

function InteractiveTabs() {
  const [value, setValue] = useState("a");
  return (
    <Tabs value={value} onValueChange={(next) => setValue(String(next))}>
      <TabsList aria-label="Sections">
        <TabsTrigger value="a">Overview</TabsTrigger>
        <TabsTrigger value="b">Evidence</TabsTrigger>
      </TabsList>
      <TabsContent value="a">Overview panel</TabsContent>
      <TabsContent value="b">Evidence panel</TabsContent>
    </Tabs>
  );
}

export function createCatalog(options: CatalogOptions = {}): CatalogEntry[] {
  const loader = options.monacoLoader;
  const editorTheme = options.editorTheme ?? "light";
  const now = options.now ?? (() => Date.parse("2026-10-06T10:00:00Z"));
  const videoSrc = options.videoSrc ?? "/evidence.webm";
  const captionsSrc = options.captionsSrc ?? "/evidence.captions.vtt";
  const suites = parseJunitXml(junitXml);
  const chapters = parseWebVtt(chaptersVtt);

  return [
    {
      module: "button",
      kind: "primitive",
      title: "Button",
      render: () => (
        <div className="flex flex-wrap items-center gap-2">
          <Button>Primary</Button>
          <Button variant="outline">Outline</Button>
          <Button variant="ghost">Ghost</Button>
          <Button variant="destructive">Destructive</Button>
          <Button variant="link">Link</Button>
          <Button disabled>Disabled</Button>
          <Button size="sm">Small</Button>
          <Button size="lg">Large</Button>
        </div>
      ),
    },
    {
      module: "input",
      kind: "primitive",
      title: "Input",
      render: () => (
        <div className="flex max-w-sm flex-col gap-2">
          <Input aria-label="Search" placeholder="Search tickets, runs, tests, symbols…" />
          <Input aria-label="Invalid example" aria-invalid defaultValue="fqa_01J9" />
          <Input aria-label="Disabled example" disabled defaultValue="read only" />
        </div>
      ),
    },
    {
      module: "label",
      kind: "primitive",
      title: "Label",
      render: () => (
        <div className="flex max-w-sm flex-col gap-1">
          <Label htmlFor="fqa-label-demo">Project name</Label>
          <Input id="fqa-label-demo" defaultValue="HumanifyOS" />
        </div>
      ),
    },
    {
      module: "select",
      opened: { role: "listbox" },
      kind: "primitive",
      title: "Select",
      render: () => (
        <div className="max-w-xs">
          <SelectFixture open={false} />
        </div>
      ),
      renderOpen: () => <SelectFixture open />,
    },
    {
      module: "checkbox",
      kind: "primitive",
      title: "Checkbox",
      render: () => (
        <div className="flex flex-col gap-2">
          <ControlLabel><Checkbox defaultChecked /> Checked</ControlLabel>
          <ControlLabel><Checkbox /> Unchecked</ControlLabel>
          <ControlLabel><Checkbox disabled /> Disabled</ControlLabel>
        </div>
      ),
    },
    {
      module: "radio",
      kind: "primitive",
      title: "Radio",
      render: () => (
        <RadioGroup defaultValue="qa" aria-label="Role">
          <ControlLabel><Radio value="qa" /> qa</ControlLabel>
          <ControlLabel><Radio value="admin" /> admin</ControlLabel>
        </RadioGroup>
      ),
    },
    {
      module: "switch",
      kind: "primitive",
      title: "Switch",
      render: () => (
        <div className="flex flex-col gap-2">
          <ControlLabel><Switch defaultChecked /> Nightly regression</ControlLabel>
          <ControlLabel><Switch /> Voice skill</ControlLabel>
        </div>
      ),
    },
    {
      module: "dialog",
      opened: { role: "dialog" },
      kind: "primitive",
      title: "Dialog",
      render: () => (
        <Dialog>
          <DialogTrigger render={<Button variant="outline">Open dialog</Button>} />
          <DialogContent closeLabel="Close">
            <DialogHeader>
              <DialogTitle>Retire strategy</DialogTitle>
              <DialogDescription>Retire “retention-strict”? Runs keep their history.</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <DialogClose render={<Button variant="outline">Cancel</Button>} />
              <Button variant="destructive">Retire retention-strict</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ),
      renderOpen: () => (
        <Dialog defaultOpen>
          <DialogContent closeLabel="Close">
            <DialogHeader>
              <DialogTitle>Retire strategy</DialogTitle>
              <DialogDescription>Retire “retention-strict”? Runs keep their history.</DialogDescription>
            </DialogHeader>
            <DialogFooter>
              <DialogClose render={<Button variant="outline">Cancel</Button>} />
              <Button variant="destructive">Retire retention-strict</Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      ),
    },
    {
      module: "drawer",
      opened: { role: "dialog" },
      kind: "primitive",
      title: "Drawer",
      render: () => (
        <Drawer>
          <DrawerTrigger render={<Button variant="outline">Open drawer</Button>} />
          <DrawerContent closeLabel="Close">
            <DrawerHeader>
              <DrawerTitle>Provenance</DrawerTitle>
              <DrawerDescription>Where this asset came from.</DrawerDescription>
            </DrawerHeader>
            <DrawerFooter>
              <Button variant="outline">Done</Button>
            </DrawerFooter>
          </DrawerContent>
        </Drawer>
      ),
      renderOpen: () => (
        <Drawer defaultOpen>
          <DrawerContent closeLabel="Close">
            <DrawerHeader>
              <DrawerTitle>Provenance</DrawerTitle>
              <DrawerDescription>Where this asset came from.</DrawerDescription>
            </DrawerHeader>
            <DrawerFooter>
              <Button variant="outline">Done</Button>
            </DrawerFooter>
          </DrawerContent>
        </Drawer>
      ),
    },
    {
      module: "popover",
      opened: { role: "dialog" },
      kind: "primitive",
      title: "Popover",
      render: () => (
        <Popover>
          <PopoverTrigger render={<Button variant="outline">Open popover</Button>} />
          <PopoverContent>
            <PopoverTitle>Gate</PopoverTitle>
            <PopoverDescription>coverageChangedPct must be at least 80.</PopoverDescription>
          </PopoverContent>
        </Popover>
      ),
      renderOpen: () => (
        <Popover defaultOpen>
          <PopoverTrigger render={<Button variant="outline">Open popover</Button>} />
          <PopoverContent>
            <PopoverTitle>Gate</PopoverTitle>
            <PopoverDescription>coverageChangedPct must be at least 80.</PopoverDescription>
          </PopoverContent>
        </Popover>
      ),
    },
    {
      module: "tooltip",
      opened: { text: "Flaky: passed on retry" },
      kind: "primitive",
      title: "Tooltip",
      render: () => (
        <TooltipProvider>
          <Tooltip>
            <TooltipTrigger render={<Button variant="outline">Hover or focus</Button>} />
            <TooltipContent>Flaky: passed on retry</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      ),
      renderOpen: () => (
        <TooltipProvider>
          <Tooltip open>
            <TooltipTrigger render={<Button variant="outline">Hover or focus</Button>} />
            <TooltipContent>Flaky: passed on retry</TooltipContent>
          </Tooltip>
        </TooltipProvider>
      ),
    },
    {
      module: "menu",
      opened: { role: "menu" },
      kind: "primitive",
      title: "Menu",
      render: () => (
        <Menu>
          <MenuTrigger render={<Button variant="outline">Actions</Button>} />
          <MenuContent>
            <MenuGroup>
              <MenuGroupLabel>Run</MenuGroupLabel>
              <MenuItem>Retest</MenuItem>
              <MenuItem>Export zip</MenuItem>
            </MenuGroup>
            <MenuSeparator />
            <MenuItem>Cancel run</MenuItem>
          </MenuContent>
        </Menu>
      ),
      renderOpen: () => (
        <Menu defaultOpen>
          <MenuTrigger render={<Button variant="outline">Actions</Button>} />
          <MenuContent>
            <MenuGroup>
              <MenuGroupLabel>Run</MenuGroupLabel>
              <MenuItem>Retest</MenuItem>
              <MenuItem>Export zip</MenuItem>
            </MenuGroup>
            <MenuSeparator />
            <MenuItem>Cancel run</MenuItem>
          </MenuContent>
        </Menu>
      ),
    },
    { module: "tabs", kind: "primitive", title: "Tabs", render: () => <InteractiveTabs /> },
    {
      module: "toast",
      opened: { text: "Run started" },
      kind: "primitive",
      title: "Toast",
      render: () => (
        <ToastProvider closeLabel="Dismiss">
          <ToastFixture open={false} />
        </ToastProvider>
      ),
      renderOpen: () => (
        <ToastProvider closeLabel="Dismiss">
          <ToastFixture open />
        </ToastProvider>
      ),
    },
    {
      module: "badge",
      kind: "primitive",
      title: "Badge",
      render: () => (
        <div className="flex flex-wrap items-center gap-2">
          <Badge>default</Badge>
          <Badge variant="outline">outline</Badge>
          <Badge variant="muted">muted</Badge>
          <Badge variant="destructive">destructive</Badge>
          <Badge variant="count">3</Badge>
        </div>
      ),
    },
    {
      module: "card",
      kind: "primitive",
      title: "Card",
      render: () => (
        <Card className="max-w-sm">
          <CardHeader>
            <CardTitle>Sign in</CardTitle>
          </CardHeader>
          <CardDescription>Paste a Bearer token or API key.</CardDescription>
          <CardContent className="mt-2">
            <Input aria-label="API key" defaultValue="fqa_01J9…(api key)" />
          </CardContent>
          <CardFooter>
            <Button>Sign in</Button>
          </CardFooter>
        </Card>
      ),
    },
    {
      module: "table",
      kind: "primitive",
      title: "Table",
      render: () => (
        <Table>
          <TableCaption className="sr-only">Projects</TableCaption>
          <TableHeader>
            <TableRow>
              <TableHead scope="col">Project</TableHead>
              <TableHead scope="col">Key</TableHead>
              <TableHead scope="col">Role</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow>
              <TableCell>HumanifyOS</TableCell>
              <TableCell>HOS</TableCell>
              <TableCell>qa</TableCell>
            </TableRow>
            <TableRow>
              <TableCell>Loom</TableCell>
              <TableCell>LOOM</TableCell>
              <TableCell>—</TableCell>
            </TableRow>
          </TableBody>
        </Table>
      ),
    },
    {
      module: "skeleton",
      kind: "primitive",
      title: "Skeleton",
      render: () => (
        <div className="flex max-w-sm flex-col gap-2">
          <Skeleton className="h-8 w-full" />
          <Skeleton className="h-8 w-2/3" />
        </div>
      ),
    },
    {
      module: "separator",
      kind: "primitive",
      title: "Separator",
      render: () => (
        <div className="flex max-w-sm flex-col gap-2 text-[13px]">
          <span>Above</span>
          <Separator />
          <span>Below</span>
        </div>
      ),
    },
    {
      module: "scroll-area",
      kind: "primitive",
      title: "Scroll area",
      render: () => (
        <ScrollArea className="h-24 w-64 rounded-md border border-border" viewportLabel="Release notes">
          <div className="p-2 text-[13px]">
            {Array.from({ length: 12 }, (_, index) => (
              <p key={index}>Line {index + 1} of the changelog</p>
            ))}
          </div>
        </ScrollArea>
      ),
    },
    {
      module: "status-chip",
      kind: "pattern",
      title: "StatusChip",
      render: () => (
        <div className="flex flex-col gap-3" data-testid="status-chips">
          <div className="flex flex-wrap gap-2">
            {statuses.map((status) => (
              <StatusChip key={status} status={status} label={statusLabels[status]} />
            ))}
          </div>
          <div className="flex flex-wrap gap-2">
            {statuses.map((status) => (
              <StatusChip key={status} status={status} label={statusLabels[status]} variant="solid" />
            ))}
          </div>
        </div>
      ),
    },
    {
      module: "empty-state",
      kind: "pattern",
      title: "EmptyState",
      render: () => <EmptyState title="No runs yet" description="Start a run from a ticket." action={<Button>New ticket</Button>} />,
    },
    {
      module: "error-state",
      kind: "pattern",
      title: "ErrorState",
      render: () => (
        <ErrorState
          title="Could not load runs"
          message="The API did not answer in time."
          code="upstream_timeout"
          retryLabel="Retry"
          onRetry={() => undefined}
        />
      ),
    },
    {
      module: "forbidden",
      kind: "pattern",
      title: "Forbidden",
      render: () => <Forbidden title="Forbidden" description="Your role cannot do this." />,
    },
    {
      module: "not-found-in-project",
      kind: "pattern",
      title: "NotFoundInProject",
      render: () => <NotFoundInProject title="Not found in this project" description="Check the project in the header." />,
    },
    {
      module: "loading",
      kind: "pattern",
      title: "Loading",
      render: () => <Loading label="Loading runs" rows={3} />,
    },
    {
      module: "page-header",
      kind: "pattern",
      title: "PageHeader",
      render: () => (
        <PageHeader
          title="HOS-77 · pass 2 · retest"
          breadcrumb="FORGE-QA / Runs"
          description="31 min · $3.12 / $25"
          actions={
            <>
              <StatusChip status="risk" label="risk" variant="solid" />
              <Button variant="outline">Retest</Button>
              <Button variant="outline">Export zip</Button>
            </>
          }
        />
      ),
    },
    {
      module: "side-nav",
      kind: "pattern",
      title: "SideNav",
      render: () => (
        <div className="h-[420px]">
          <SideNav
            ariaLabel="Main"
            brand={
              <>
                <NavBrandMark />
                FORGE-QA
              </>
            }
            groups={navGroups}
            currentId="dashboard"
            renderLink={({ item, className, current, children }) => (
              <a href={item.href} className={className} {...(current ? { "aria-current": "page" as const } : {})}>
                {children}
              </a>
            )}
          />
        </div>
      ),
    },
    {
      module: "project-switcher",
      opened: { role: "menu" },
      kind: "pattern",
      title: "ProjectSwitcher",
      render: () => (
        <ProjectSwitcher label="Project" projects={projects} currentId="p-hos" onSelect={() => undefined} menuLabel="Projects" />
      ),
      renderOpen: () => (
        <ProjectSwitcher label="Project" projects={projects} currentId="p-hos" onSelect={() => undefined} menuLabel="Projects" defaultOpen />
      ),
    },
    {
      module: "app-shell",
      kind: "pattern",
      title: "AppShell",
      render: () => (
        <div className="h-[600px] overflow-hidden rounded-lg border border-border">
          <AppShell
            skipLinkLabel="Skip to content"
            sidebar={
              <SideNav
                ariaLabel="Primary"
                brand={
                  <>
                    <NavBrandMark />
                    FORGE-QA
                  </>
                }
                groups={navGroups}
                currentId="dashboard"
              />
            }
            header={
              <ShellHeader>
                <ProjectSwitcher label="Project" projects={projects} currentId="p-hos" onSelect={() => undefined} menuLabel="Projects" />
                <span className="text-[13px] text-muted-foreground">FORGE-QA / Sign in</span>
                <span className="flex-1" />
                <Input aria-label="Search" className="w-64" placeholder="Search tickets, runs, tests, symbols…" />
                <StatusChip status="awaiting" label="Approvals 3" />
                <span className="text-[13px] text-muted-foreground">u-qa · qa</span>
              </ShellHeader>
            }
          >
            <PageHeader title="Shell, project switcher and page states" />
            <div className="grid grid-cols-2 gap-3.5">
              <Card>
                <CardHeader>
                  <CardTitle>Sign in</CardTitle>
                </CardHeader>
                <CardDescription>Paste a Bearer token or API key. Dev mode lists fixture tokens.</CardDescription>
                <CardFooter>
                  <Button>Sign in</Button>
                </CardFooter>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle>Nav rules</CardTitle>
                </CardHeader>
                <CardDescription>Voice appears only when twoway-voice-e2e is enabled.</CardDescription>
              </Card>
            </div>
          </AppShell>
        </div>
      ),
    },
    {
      module: "data-table",
      kind: "pattern",
      title: "DataTable",
      render: () => (
        <DataTable
          caption="Runs"
          columns={runColumns}
          rows={runRows}
          rowId={(row) => row.id}
          onExportCsv={() => undefined}
          labels={{ sortBy: (header) => `Sort by ${header}`, exportCsv: "Export CSV", emptyTitle: "No runs" }}
        />
      ),
    },
    {
      module: "stage-timeline",
      kind: "pattern",
      title: "StageTimeline",
      render: () => (
        <StageTimeline
          ariaLabel="Pipeline stages"
          stages={[
            { id: "s00", label: "S00", state: "done", stateLabel: "done" },
            { id: "s01", label: "S01", state: "done", stateLabel: "done" },
            { id: "s02", label: "S02", state: "running", stateLabel: "running" },
            { id: "s03", label: "S03", state: "awaiting", stateLabel: "awaiting" },
            { id: "s04", label: "S04", state: "kicked_back", stateLabel: "kicked back" },
            { id: "s05", label: "S05", state: "skipped", stateLabel: "skipped" },
            { id: "s06", label: "S06", state: "pending", stateLabel: "pending" },
          ]}
        />
      ),
    },
    {
      module: "ac-matrix",
      kind: "pattern",
      title: "AcMatrix",
      render: () => (
        <AcMatrix
          caption="Acceptance criteria"
          acHeader="AC"
          statusHeader="Status"
          columns={[
            { id: "skills", label: "Skills" },
            { id: "tests", label: "Tests" },
            { id: "evidence", label: "Evidence" },
          ]}
          rows={[
            { id: "AC-1", status: "pass", statusLabel: "pass", cells: { skills: "redis-inject", tests: "TestRetention_AC1_trims31d", evidence: "junit · log" } },
            { id: "AC-2", status: "pass", statusLabel: "pass", cells: { skills: "gotest-unit", tests: "TestRetention_AC2_override", evidence: "junit" } },
            { id: "AC-3", status: "risk", statusLabel: "risk", cells: { skills: "gotest-unit", tests: "TestRetention_AC3_invalid", evidence: "junit (attempt 2)" } },
          ]}
        />
      ),
    },
    {
      module: "evidence-viewer",
      kind: "pattern",
      title: "EvidenceViewer",
      render: () => (
        <EvidenceViewer
          tabsLabel="Evidence"
          tabLabels={{ tests: "Tests", video: "Video", log: "Log", transcript: "Transcript" }}
          junit={{ suites, labels: junitLabels }}
          video={{ src: videoSrc, captionsSrc, chapters, label: "Run recording", chaptersLabel: "Chapters", formatTime: formatClock }}
          log={{ lines: logLines, firstLine: 120, highlight: [123], label: "Log excerpt", highlightLabel: "match" }}
          transcript={{ turns: transcriptTurns, label: "Call transcript", leftHeading: "Caller", rightHeading: "Agent" }}
        />
      ),
    },
    {
      module: "json-view",
      kind: "pattern",
      title: "JsonView",
      render: () => <JsonView label="Verdict" value={jsonSample} defaultDepth={2} maskKeys={["api_key"]} maskLabel="hidden" />,
    },
    {
      module: "markdown",
      kind: "pattern",
      title: "Markdown",
      render: () => <Markdown source={markdownSample} />,
    },
    {
      module: "code-editor",
      kind: "pattern",
      title: "CodeEditor",
      render: () => (
        <CodeEditor
          value={yamlSample}
          language="yaml"
          label="Thresholds YAML"
          loadingLabel="Loading editor"
          errorLabel="The editor could not load."
          height={160}
          theme={editorTheme}
          {...(loader ? { loader } : {})}
        />
      ),
    },
    {
      module: "diff-editor",
      kind: "pattern",
      title: "DiffEditor",
      render: () => (
        <DiffEditor
          original={"retention:\n  days: 30\n"}
          modified={"retention:\n  days: 31\n  scope: [runs]\n"}
          language="yaml"
          label="Config revision diff"
          loadingLabel="Loading diff"
          errorLabel="The diff could not load."
          height={160}
          theme={editorTheme}
          {...(loader ? { loader } : {})}
        />
      ),
    },
    {
      module: "chart",
      kind: "pattern",
      title: "Chart",
      render: () => (
        <div className="flex flex-wrap gap-6">
          <Chart
            kind="bar"
            title="Verdicts per day"
            data={chartData}
            xKey="day"
            xLabel="Day"
            width={460}
            height={200}
            series={[
              { key: "pass", label: "pass", tone: "primary" },
              { key: "risk", label: "risk", tone: "risk" },
              { key: "fail", label: "fail", tone: "fail" },
            ]}
          />
          <Chart
            kind="line"
            title="Pass trend"
            data={chartData}
            xKey="day"
            xLabel="Day"
            width={460}
            height={200}
            series={[{ key: "pass", label: "pass", tone: "primary" }]}
          />
        </div>
      ),
    },
    {
      module: "cost-bar",
      kind: "pattern",
      title: "CostBar",
      render: () => (
        <div className="flex max-w-lg flex-col gap-4">
          <CostBar
            label="Cost this month"
            segments={[
              { id: "plan", label: "plan", value: 2.1 },
              { id: "author", label: "author", value: 7.4 },
              { id: "run", label: "run", value: 3.5 },
            ]}
            budget={25}
            formatValue={(value) => `$${value.toFixed(2)}`}
            budgetLabel="budget"
            overBudgetLabel="over budget"
          />
          <CostBar
            label="Cost today"
            segments={[{ id: "run", label: "run", value: 31 }]}
            budget={25}
            formatValue={(value) => `$${value.toFixed(2)}`}
            budgetLabel="budget"
            overBudgetLabel="over budget"
          />
        </div>
      ),
    },
    {
      module: "countdown",
      kind: "pattern",
      title: "Countdown",
      render: () => (
        <div className="flex gap-6 text-[13px]">
          <span>
            SLA in <Countdown until={now() + 5_400_000} now={now} label="Time to SLA breach" expiredLabel="SLA breached" />
          </span>
          <span>
            Expired <Countdown until={now() - 1000} now={now} label="Expired timer" expiredLabel="SLA breached" />
          </span>
        </div>
      ),
    },
    { module: "form-fields", kind: "form", title: "Form fields", render: () => <FormFixture /> },
  ];
}
