import { Button, buttonVariants } from "@forge-qa/ui/primitives/button";
import { Card, CardContent, CardHeader, CardTitle } from "@forge-qa/ui/primitives/card";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@forge-qa/ui/primitives/dialog";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@forge-qa/ui/primitives/tabs";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { PageHeader } from "@forge-qa/ui/patterns/page-header";
import { useStore } from "@tanstack/react-form";
import { getRouteApi, Link } from "@tanstack/react-router";
import { useEffect, useRef, useState } from "react";
import {
  useCompileVoiceScenario,
  useCreateVoiceScenario,
  usePromoteVoiceScenario,
  useRunVoiceScenario,
  useUpdateVoiceScenario,
} from "../../../api/voice";
import { ErrorView } from "../../../app/error-view";
import { createDraftStore, DraftStoreContext, initialBody, isBodyDirty, useDraft, useDraftStore } from "../model/draft-store";
import { numericPathSet } from "../model/expectations";
import { hasErrors, findingsFromError, validateDraft } from "../model/lint";
import { metadataSchema, useMetadataForm } from "../model/metadata-form";
import { readAs, useRouteCatalog, useScenarioRecord, useSourceRegistry } from "../model/data";
import { effectiveStatus, routeNeeds, suggestDest } from "../model/routes";
import {
  CompileResultSchema,
  PromoteResultSchema,
  RunStartSchema,
  ScenarioSchema,
  TimelineSchema,
  type CompileResult,
  type LintFinding,
  type Scenario,
  type Timeline,
  type VoiceRoute,
  type ArtifactSource,
} from "../model/types";
import { buildBody, checkBody, metadataOf, splitList, type Metadata } from "../model/wire";
import { AssertionsPanel } from "./assertions-panel";
import { CostBadge, RouteChip, ScenarioStatusChip } from "./chips";
import { ExpectationsTable } from "./expectations-table";
import { LintPanel } from "./lint-panel";
import { MetadataCard } from "./metadata-card";
import { ReplayPanel } from "./replay-panel";
import { RouteRequestDialog } from "./route-request-dialog";
import { RunPanel } from "./run-panel";
import { TurnEditor } from "./turn-editor";
import { TurnTimeline } from "./turn-timeline";
import { VoiceGate } from "./voice-gate";
import { VoiceTabs } from "./voice-tabs";

const routeApi = getRouteApi("/qa/voice/$id");

export function ScenarioEditorScreen() {
  const { id } = routeApi.useParams();
  return <VoiceGate>{id === "new" ? <CatalogGate key="new" scenario={undefined} /> : <ExistingScenario key={id} id={id} />}</VoiceGate>;
}

function ExistingScenario({ id }: { id: string }) {
  const record = useScenarioRecord(id);
  if (record.query.isPending) return <Loading label="Loading the scenario" rows={5} />;
  if (record.query.isError) return <ErrorView error={record.query.error} onRetry={() => void record.query.refetch()} />;
  if (record.scenario === undefined) {
    return <ErrorView error={{ kind: "Parse", message: "The voice API answered with a scenario this console cannot read.", method: "GET", path: `/v1/voice/scenarios/${id}` }} onRetry={() => void record.query.refetch()} />;
  }
  return <CatalogGate scenario={record.scenario} />;
}

/** The editor needs the route catalog and the artifact registry before its first render, so the draft starts right. */
function CatalogGate({ scenario }: { scenario: Scenario | undefined }) {
  const catalog = useRouteCatalog();
  const registry = useSourceRegistry();
  if (catalog.query.isPending || registry.query.isPending) return <Loading label="Loading routes and artifact sources" rows={4} />;
  if (catalog.query.isError) return <ErrorView error={catalog.query.error} onRetry={() => void catalog.query.refetch()} />;
  // Without the registry the editor still works; only the location suggestions are off.
  return <EditorBody scenario={scenario} routes={catalog.routes ?? []} sources={registry.sources ?? []} sourcesUnavailable={registry.query.isError} />;
}

function blankTimeline(routes: readonly VoiceRoute[]): Timeline {
  return TimelineSchema.parse({
    name: "",
    route: routes[0]?.dest ?? "",
    languages: { caller: "en-US", agent: "en-US" },
    turns: [{ party: "caller", lang: "en-US", text: "" }],
  });
}

interface EditorBodyProps {
  scenario: Scenario | undefined;
  routes: readonly VoiceRoute[];
  sources: readonly ArtifactSource[];
  sourcesUnavailable?: boolean;
}

function EditorBody({ scenario, routes, sources, sourcesUnavailable = false }: EditorBodyProps) {
  const [timeline] = useState(() => scenario?.timeline ?? blankTimeline(routes));
  const [store] = useState(() => createDraftStore(initialBody(timeline)));
  return (
    <DraftStoreContext value={store}>
      <Editor scenario={scenario} timeline={timeline} routes={routes} sources={sources} sourcesUnavailable={sourcesUnavailable} />
    </DraftStoreContext>
  );
}

interface Notice {
  tone: "info" | "error";
  text: string;
}

function messageOf(failure: unknown): string {
  return (failure as { message?: string } | null)?.message ?? "The request failed.";
}

function Editor({ scenario, timeline, routes, sources, sourcesUnavailable = false }: EditorBodyProps & { timeline: Timeline }) {
  const store = useDraftStore();
  const search = routeApi.useSearch();
  const navigate = routeApi.useNavigate();
  const creating = scenario === undefined;

  const update = useUpdateVoiceScenario();
  const create = useCreateVoiceScenario();
  const compile = useCompileVoiceScenario();
  const run = useRunVoiceScenario();
  const promote = usePromoteVoiceScenario();

  const [savedMeta, setSavedMeta] = useState(() => JSON.stringify(metadataOf(timeline)));
  const [savedFeatures, setSavedFeatures] = useState<string[]>([]);
  const [findings, setFindings] = useState<{ items: LintFinding[]; origin: "validate" | "compile" | "save" } | null>(null);
  const [compiled, setCompiled] = useState<CompileResult | null>(null);
  const [runId, setRunId] = useState<string | undefined>(undefined);
  const [promoteUrl, setPromoteUrl] = useState<string | undefined>(undefined);
  const [notice, setNotice] = useState<Notice | undefined>(undefined);
  const [requestOpen, setRequestOpen] = useState(false);
  const [confirmCost, setConfirmCost] = useState(false);

  const afterSave = useRef<((saved: Scenario) => Promise<void>) | undefined>(undefined);
  const submit = useRef<(values: Metadata) => Promise<void>>(async () => undefined);
  const form = useMetadataForm(metadataOf(timeline), (values) => submit.current(values));
  const values = useStore(form.store, (state) => state.values);
  const draftDirty = useDraft((state) => isBodyDirty(state));
  const ticked = useDraft((state) => state.features);
  const turns = useDraft((state) => state.turns);
  const dirty = draftDirty || JSON.stringify(values) !== savedMeta;

  const numericPaths = numericPathSet(sources);
  const selectedRoute = routes.find((route) => route.dest === values.route);

  async function persist(meta: Metadata): Promise<Scenario | undefined> {
    const draft = store.getState();
    const body = buildBody(meta, draft, timeline.audio);
    const checked = checkBody(body);
    if (!checked.ok) {
      setFindings({ items: checked.messages.map((message) => ({ level: "error", rule: "invalid_scenario", message })), origin: "save" });
      return undefined;
    }
    try {
      let saved: Scenario | undefined;
      if (creating) {
        // The generated create schema keeps no key of expectations, agentAssertions or audio, so a first
        // save sends the typed part and the PUT below carries the rest.
        const created = readAs(ScenarioSchema, await create.mutateAsync({ ...(body as { name: string; route: string; turns: never[] }), expectations: [], agentAssertions: [] }));
        if (created === undefined) throw new Error("The voice API answered with a scenario this console cannot read.");
        const rest = draft.expectations.length > 0 || draft.agentAssertions.length > 0 || timeline.audio !== undefined;
        saved = rest ? (readAs(ScenarioSchema, await update.mutateAsync({ id: created.id, body })) ?? created) : created;
      } else {
        saved = readAs(ScenarioSchema, await update.mutateAsync({ id: scenario.id, body }));
      }
      if (saved === undefined) throw new Error("The voice API answered with a scenario this console cannot read.");
      store.getState().markSaved();
      setSavedMeta(JSON.stringify(meta));
      setSavedFeatures(draft.features);
      setFindings(null);
      setCompiled(null);
      setNotice({ tone: "info", text: `Saved ${saved.name}.` });
      if (creating) void navigate({ to: "/qa/voice/$id", params: { id: saved.id }, search: {}, replace: true });
      return saved;
    } catch (failure) {
      const items = findingsFromError((failure as { details?: unknown }).details);
      if (items.length > 0) setFindings({ items, origin: "save" });
      else setNotice({ tone: "error", text: messageOf(failure) });
      return undefined;
    }
  }

  useEffect(() => {
    submit.current = async (meta) => {
      const saved = await persist(meta);
      const next = afterSave.current;
      afterSave.current = undefined;
      if (saved !== undefined && next !== undefined) await next(saved);
    };
  });

  const saveThen = (next?: (saved: Scenario) => Promise<void>) => {
    afterSave.current = next;
    void form.handleSubmit();
  };

  const doCompile = async (saved: Scenario) => {
    try {
      const result = readAs(CompileResultSchema, await compile.mutateAsync({ id: saved.id }));
      setCompiled(result ?? null);
      setFindings({ items: result?.lint ?? [], origin: "compile" });
      setNotice({ tone: "info", text: "Compiled." });
    } catch (failure) {
      setCompiled(null);
      const items = findingsFromError((failure as { details?: unknown }).details);
      if (items.length > 0) setFindings({ items, origin: "compile" });
      else setNotice({ tone: "error", text: messageOf(failure) });
    }
  };

  const startRun = async () => {
    if (scenario === undefined) return;
    setConfirmCost(false);
    try {
      const started = readAs(RunStartSchema, await run.mutateAsync({ id: scenario.id }));
      const id = started?.runId ?? started?.id;
      if (id === undefined) throw new Error("The voice API did not name the run.");
      setRunId(id);
      setNotice({ tone: "info", text: `Run ${id} started.` });
      void navigate({ search: (previous) => ({ ...previous, panel: "run" }), replace: true });
    } catch (failure) {
      setNotice({ tone: "error", text: messageOf(failure) });
    }
  };

  const doPromote = async () => {
    if (scenario === undefined) return;
    try {
      const result = readAs(PromoteResultSchema, await promote.mutateAsync({ id: scenario.id }));
      setPromoteUrl(result?.prUrl);
      setNotice({ tone: "info", text: "Promoted. The suite pull request is open." });
    } catch (failure) {
      const forbidden = (failure as { kind?: string }).kind === "Forbidden";
      setNotice({ tone: "error", text: forbidden ? "Only an approver can promote a scenario." : messageOf(failure) });
    }
  };

  const validate = () => {
    const draft = store.getState();
    const body = buildBody(values, draft, timeline.audio);
    const local = validateDraft(
      { ...timeline, name: values.name, route: values.route, turns: draft.turns, expectations: draft.expectations, agentAssertions: draft.agentAssertions },
      numericPaths,
    );
    const checked = checkBody(body);
    const contract = checked.ok ? [] : checked.messages.map((message): LintFinding => ({ level: "error", rule: "invalid_scenario", message }));
    const metaChecked = metadataSchema.safeParse(values);
    const meta = metaChecked.success ? [] : metaChecked.error.issues.map((issue): LintFinding => ({ level: "error", rule: "invalid_scenario", message: `${issue.path.join(".")}: ${issue.message}` }));
    const seen = new Set<string>();
    const items = [...local, ...meta, ...contract].filter((finding) => {
      const key = `${finding.rule}:${finding.message}`;
      if (seen.has(key)) return false;
      seen.add(key);
      return true;
    });
    setFindings({ items, origin: "validate" });
    void form.validateAllFields("change");
  };

  const status = scenario === undefined ? "draft" : effectiveStatus(scenario, routes, savedFeatures);
  const stored = scenario?.status ?? "draft";
  const compiledOk = ["compiled", "run", "promoted"].includes(stored);
  const lintBlocks = findings !== null && hasErrors(findings.items);
  const runBlocked = scenario === undefined || dirty || lintBlocks || !compiledOk || status === "needs_route";
  const needs = routeNeeds({ caller: values.callerLanguage, agent: values.agentLanguage }, ticked);

  const panel = search.panel ?? (runId !== undefined ? "run" : scenario?.lastRunId !== undefined ? "replay" : undefined);
  const selected = search.turn !== undefined && search.turn < turns.length ? search.turn : null;
  const select = (index: number | null) => void navigate({ search: (previous) => ({ ...previous, turn: index ?? undefined }), replace: true });

  const title = values.name.trim() === "" ? (creating ? "New scenario" : "Untitled scenario") : values.name;
  const showSurface = panel !== undefined;

  return (
    <div className="flex flex-col gap-3.5">
      <PageHeader
        title={`Voice Scenario Studio · ${title}`}
        breadcrumb={
          <Link to="/qa/voice" className="text-primary">
            All scenarios
          </Link>
        }
        actions={
          <>
            {values.route === "" ? null : <RouteChip dest={values.route} costClass={selectedRoute?.costClass} />}
            <ScenarioStatusChip status={status} />
          </>
        }
      />
      <VoiceTabs current="scenarios" />

      <div role="toolbar" aria-label="Scenario actions" className="flex flex-wrap items-center gap-2">
        <Button variant="outline" onClick={() => saveThen()}>
          Save
        </Button>
        <Button variant="outline" onClick={validate}>
          Validate
        </Button>
        <Button variant="outline" disabled={compile.isPending} onClick={() => saveThen(doCompile)}>
          Compile
        </Button>
        <Button
          disabled={runBlocked || run.isPending}
          onClick={() => {
            if (selectedRoute?.costClass === "high") setConfirmCost(true);
            else void startRun();
          }}
        >
          Run
        </Button>
        <Button
          variant="outline"
          disabled={scenario?.lastRunId === undefined && runId === undefined}
          onClick={() => void navigate({ search: (previous) => ({ ...previous, panel: "replay" }), replace: true })}
        >
          Replay
        </Button>
        <Button variant="outline" disabled={scenario === undefined || dirty || !compiledOk || promote.isPending} onClick={() => void doPromote()}>
          Promote
        </Button>
        {selectedRoute === undefined ? null : <CostBadge costClass={selectedRoute.costClass} />}
        {runBlocked && scenario !== undefined ? (
          <span className="text-[12px] text-muted-foreground">
            {lintBlocks ? "Run is blocked by lint errors." : dirty ? "Save and compile before running." : status === "needs_route" ? "Run is blocked: no route serves this scenario." : !compiledOk ? "Compile before running." : ""}
          </span>
        ) : null}
      </div>

      <div role="status" aria-live="polite" className="min-h-5 text-[13px]" data-state={notice === undefined ? "quiet" : notice.tone}>
        {notice === undefined ? null : notice.tone === "error" ? <span className="text-fail">{notice.text}</span> : notice.text}
        {promoteUrl === undefined ? null : (
          <>
            {" "}
            <a href={promoteUrl} className="text-primary" rel="noreferrer" target="_blank">
              Open the pull request
            </a>
          </>
        )}
      </div>

      <div className="grid grid-cols-1 gap-3.5 xl:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col gap-3.5">
          <MetadataCard form={form} routes={routes} onRouteRequest={() => setRequestOpen(true)} />

          <Card aria-label="Timeline">
            <CardHeader>
              <CardTitle>Timeline</CardTitle>
              <Button
                variant="outline"
                size="sm"
                onClick={() => {
                  const index = store.getState().turns.length;
                  store.getState().addTurn({ party: index % 2 === 0 ? "caller" : "agent", lang: (index % 2 === 0 ? values.callerLanguage : values.agentLanguage) || "en-US", text: "" });
                  select(index);
                }}
              >
                Add turn
              </Button>
            </CardHeader>
            <CardContent className="flex flex-col gap-3">
              <TurnTimeline
                turns={turns}
                selected={selected}
                onSelect={select}
                onMove={(from, to) => {
                  store.getState().moveTurn(from, to);
                  if (selected === from) select(to);
                }}
                compiledSeconds={compiled?.audioLength}
                callerLanguage={values.callerLanguage}
                agentLanguage={values.agentLanguage}
              />
              {selected === null ? null : <TurnEditor index={selected} onSelect={select} />}
            </CardContent>
          </Card>

          <Card aria-label="Expectations">
            <CardHeader>
              <CardTitle>Expectations</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              {sourcesUnavailable ? (
                <p role="note" className="text-[12px] text-muted-foreground">
                  The artifact registry could not be loaded, so location suggestions are off. Expectations can still be typed.
                </p>
              ) : null}
              <ExpectationsTable sources={sources} acIds={splitList(values.acIds)} />
            </CardContent>
          </Card>

          {findings === null ? null : <LintPanel findings={findings.items} origin={findings.origin} />}
        </div>

        <div className="flex min-w-0 flex-col gap-3.5">
          <Card aria-label="Agent assertions">
            <CardHeader>
              <CardTitle>Agent assertions</CardTitle>
            </CardHeader>
            <CardContent>
              <AssertionsPanel />
            </CardContent>
          </Card>

          <Card aria-label="Routes and artifacts">
            <CardHeader>
              <CardTitle>Routes &amp; artifacts</CardTitle>
            </CardHeader>
            <CardContent className="flex flex-col gap-2">
              <p className="text-[12px] text-muted-foreground">
                Catalog: {routes.map((route) => route.dest).join(" · ") || "no routes yet"}. Artifact registry: {sources.map((source) => source.source).join(" · ") || "no sources yet"}.
              </p>
              <div className="flex flex-wrap gap-2">
                <Button variant="outline" size="sm" onClick={() => setRequestOpen(true)}>
                  Route request…
                </Button>
                <Link to="/qa/voice/routes" className={buttonVariants({ variant: "outline", size: "sm" })}>
                  Edit routes
                </Link>
                <Link to="/qa/voice/artifact-sources" className={buttonVariants({ variant: "outline", size: "sm" })}>
                  Artifact sources
                </Link>
              </div>
            </CardContent>
          </Card>

          {showSurface && scenario !== undefined ? (
            <Card aria-label="Run and replay">
              <CardContent>
                <Tabs value={panel} onValueChange={(next) => void navigate({ search: (previous) => ({ ...previous, panel: next === "replay" ? "replay" : "run" }), replace: true })}>
                  <TabsList aria-label="Run and replay">
                    <TabsTrigger value="run" className="aria-selected:font-semibold aria-selected:text-foreground">
                      Run
                    </TabsTrigger>
                    <TabsTrigger value="replay" className="aria-selected:font-semibold aria-selected:text-foreground">
                      Replay
                    </TabsTrigger>
                  </TabsList>
                  <TabsContent value="run">
                    {runId === undefined ? <p className="text-[13px] text-muted-foreground">No run started in this session. Compile, then Run.</p> : <RunPanel runId={runId} />}
                  </TabsContent>
                  <TabsContent value="replay">
                    <ReplayPanel scenarioId={scenario.id} scenarioName={scenario.name} />
                  </TabsContent>
                </Tabs>
              </CardContent>
            </Card>
          ) : null}
        </div>
      </div>

      <RouteRequestDialog
        open={requestOpen}
        onOpenChange={setRequestOpen}
        defaults={{ dest: suggestDest(values.name), features: needs.features, languages: needs.languages }}
      />

      <Dialog open={confirmCost} onOpenChange={setConfirmCost}>
        <DialogContent closeLabel="Close cost warning" aria-label="Cost warning">
          <DialogHeader>
            <DialogTitle>Run on a high-cost route?</DialogTitle>
            <DialogDescription>
              Route {values.route} has cost class high. The call uses paid vendors and an approver may be needed (--allow-costly). Run it only when the scenario is ready.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setConfirmCost(false)}>
              Cancel
            </Button>
            <Button onClick={() => void startRun()}>Run anyway</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
