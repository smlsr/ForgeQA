import { Button, buttonVariants } from "@forge-qa/ui/primitives/button";
import { Input } from "@forge-qa/ui/primitives/input";
import { DataTable, type DataTableColumn } from "@forge-qa/ui/patterns/data-table";
import { ErrorState } from "@forge-qa/ui/patterns/error-state";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { PageHeader } from "@forge-qa/ui/patterns/page-header";
import { getRouteApi, Link } from "@tanstack/react-router";
import { ErrorView } from "../../../app/error-view";
import { cx } from "../model/cx";
import { useRouteCatalog, useScenarioList } from "../model/data";
import { effectiveStatus } from "../model/routes";
import type { ListSearch } from "../model/search";
import type { Scenario } from "../model/types";
import { RouteChip, ScenarioStatusChip } from "./chips";
import { VoiceGate } from "./voice-gate";
import { VoiceTabs } from "./voice-tabs";

const routeApi = getRouteApi("/qa/voice/");

const FILTERS: { value: ListSearch["status"]; label: string }[] = [
  { value: undefined, label: "All" },
  { value: "draft", label: "Draft" },
  { value: "compiled", label: "Compiled" },
  { value: "run", label: "Run" },
  { value: "promoted", label: "Promoted" },
  { value: "needs_route", label: "Needs route" },
];

interface Row {
  scenario: Scenario;
  status: string;
  costClass: string | undefined;
}

export function ScenarioListScreen() {
  return (
    <VoiceGate>
      <ScenarioList />
    </VoiceGate>
  );
}

function ScenarioList() {
  const search = routeApi.useSearch();
  const navigate = routeApi.useNavigate();
  const list = useScenarioList({ ...(search.cursor === undefined ? {} : { cursor: search.cursor }) });
  const { routes } = useRouteCatalog();

  const rows: Row[] | undefined = list.items?.map((scenario) => ({
    scenario,
    status: effectiveStatus(scenario, routes),
    costClass: routes?.find((route) => route.dest === scenario.route)?.costClass,
  }));
  const needle = (search.q ?? "").trim().toLowerCase();
  const shown = rows?.filter(
    (row) =>
      (search.status === undefined || row.status === search.status) &&
      (needle === "" || row.scenario.name.toLowerCase().includes(needle) || row.scenario.route.toLowerCase().includes(needle)),
  );

  const columns: DataTableColumn<Row>[] = [
    {
      id: "name",
      header: "Scenario",
      accessor: (row) => row.scenario.name,
      sortable: true,
      cell: (row) => (
        <Link to="/qa/voice/$id" params={{ id: row.scenario.id }} className="font-medium text-primary">
          {row.scenario.name}
        </Link>
      ),
    },
    { id: "status", header: "Status", accessor: (row) => row.status, sortable: true, cell: (row) => <ScenarioStatusChip status={row.status} /> },
    {
      id: "route",
      header: "Route",
      accessor: (row) => row.scenario.route,
      sortable: true,
      cell: (row) => <RouteChip dest={row.scenario.route} costClass={row.costClass} />,
    },
    {
      id: "languages",
      header: "Languages",
      accessor: (row) => languagesText(row.scenario),
    },
    {
      id: "lastRun",
      header: "Last run",
      accessor: (row) => row.scenario.lastRunId ?? "",
      cell: (row) =>
        row.scenario.lastRunId === undefined ? (
          <span className="text-muted-foreground">never run</span>
        ) : (
          <Link to="/qa/voice/$id" params={{ id: row.scenario.id }} search={{ panel: "replay" }} className="rounded-full border border-border px-2 py-px text-[11.5px] font-semibold">
            run {row.scenario.lastRunId}
          </Link>
        ),
    },
  ];

  return (
    <div className="flex flex-col gap-3.5">
      <PageHeader
        title="Voice Scenario Studio"
        description="Author two-way voice scenarios, compile them, run them and replay the call."
        actions={
          <Link to="/qa/voice/$id" params={{ id: "new" }} className={buttonVariants()}>
            New scenario
          </Link>
        }
      />
      <VoiceTabs current="scenarios" />
      <div className="flex flex-wrap items-center gap-3">
        <div role="group" aria-label="Filter by status" className="flex gap-1">
          {FILTERS.map((filter) => (
            <Link
              key={filter.label}
              to="/qa/voice"
              search={{ ...(search.q === undefined ? {} : { q: search.q }), ...(filter.value === undefined ? {} : { status: filter.value }) }}
              {...(search.status === filter.value ? { "aria-current": "true" as const } : {})}
              className={cx(
                "rounded-full border px-2.5 py-0.5 text-[12px] no-underline",
                search.status === filter.value ? "border-primary bg-primary text-primary-foreground" : "border-border text-foreground",
              )}
            >
              {filter.label}
            </Link>
          ))}
        </div>
        <Input
          aria-label="Search scenarios"
          placeholder="Search by name or route"
          className="max-w-64"
          value={search.q ?? ""}
          onChange={(event) =>
            void navigate({ search: (previous) => ({ ...previous, q: event.target.value === "" ? undefined : event.target.value }), replace: true })
          }
        />
      </div>
      {list.query.isPending ? (
        <Loading label="Loading scenarios" rows={4} />
      ) : list.query.isError ? (
        <ErrorView error={list.query.error} onRetry={() => void list.query.refetch()} />
      ) : shown === undefined ? (
        <ErrorState
          title="Unexpected answer"
          message="The voice API answered with a scenario list this console cannot read."
          retryLabel="Retry"
          onRetry={() => void list.query.refetch()}
        />
      ) : (
        <>
          <DataTable
            caption="Voice scenarios"
            columns={columns}
            rows={shown}
            rowId={(row) => row.scenario.id}
            labels={{
              sortBy: (header) => `Sort by ${header}`,
              exportCsv: "Export CSV",
              emptyTitle: rows !== undefined && rows.length > 0 ? "No scenario matches the filters" : "No voice scenarios yet",
              emptyDescription: rows !== undefined && rows.length > 0 ? "Clear the status filter or the search." : "Create a scenario to hear two parties talk through a route.",
            }}
            emptyAction={
              <Link to="/qa/voice/$id" params={{ id: "new" }} className={buttonVariants()}>
                New scenario
              </Link>
            }
          />
          <div className="flex gap-2">
            {search.cursor === undefined ? null : (
              <Link to="/qa/voice" search={{}} className={buttonVariants({ variant: "outline" })}>
                First page
              </Link>
            )}
            {list.nextCursor === undefined ? null : (
              <Button variant="outline" onClick={() => void navigate({ search: (previous) => ({ ...previous, cursor: list.nextCursor }) })}>
                Next page
              </Button>
            )}
          </div>
        </>
      )}
    </div>
  );
}

function languagesText(scenario: Scenario): string {
  const languages = scenario.timeline.languages;
  return languages === undefined ? "" : `${languages.caller ?? "?"} / ${languages.agent ?? "?"}`;
}
