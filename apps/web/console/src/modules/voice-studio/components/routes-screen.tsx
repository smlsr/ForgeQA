import { Button, buttonVariants } from "@forge-qa/ui/primitives/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@forge-qa/ui/primitives/dialog";
import { Input } from "@forge-qa/ui/primitives/input";
import { MultiField } from "@forge-qa/ui/forms/multi-field";
import { SelectField } from "@forge-qa/ui/forms/select-field";
import { TextField } from "@forge-qa/ui/forms/text-field";
import { DataTable, type DataTableColumn } from "@forge-qa/ui/patterns/data-table";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { PageHeader } from "@forge-qa/ui/patterns/page-header";
import { useForm } from "@tanstack/react-form";
import { getRouteApi, Link } from "@tanstack/react-router";
import { useState } from "react";
import { z } from "zod";
import { useCreateVoiceRoute, useUpdateVoiceRoute } from "../../../api/voice";
import { ErrorView } from "../../../app/error-view";
import { useRouteCatalog } from "../model/data";
import { findingsFromError } from "../model/lint";
import { COST_CLASSES, ENVIRONMENTS, type VoiceRoute } from "../model/types";
import { splitList } from "../model/wire";
import { CostBadge } from "./chips";
import { VoiceGate } from "./voice-gate";
import { VoiceTabs } from "./voice-tabs";

const routeApi = getRouteApi("/qa/voice/routes");

export function RoutesScreen() {
  return (
    <VoiceGate>
      <Routes />
    </VoiceGate>
  );
}

function Routes() {
  const search = routeApi.useSearch();
  const navigate = routeApi.useNavigate();
  const { query, routes } = useRouteCatalog();
  const needle = (search.q ?? "").trim().toLowerCase();
  const shown = routes?.filter((route) => needle === "" || [route.dest, ...route.features, ...route.languages, ...route.vendors].some((text) => text.toLowerCase().includes(needle)));
  const editing = search.edit === undefined ? undefined : routes?.find((route) => route.dest === search.edit);
  const open = search.add === true || editing !== undefined;
  const close = () => void navigate({ search: (previous) => ({ ...previous, add: undefined, edit: undefined }) });

  const columns: DataTableColumn<VoiceRoute>[] = [
    {
      id: "dest",
      header: "Dest",
      accessor: (route) => route.dest,
      sortable: true,
      cell: (route) => (
        <Link to="/qa/voice/routes" search={(previous) => ({ ...previous, edit: route.dest })} aria-label={`Edit route ${route.dest}`} className="font-mono font-medium text-primary">
          {route.dest}
        </Link>
      ),
    },
    { id: "features", header: "Features", accessor: (route) => route.features.join(", ") },
    { id: "languages", header: "Languages", accessor: (route) => route.languages.join(", ") },
    { id: "vendors", header: "Vendors", accessor: (route) => route.vendors.join(", ") },
    { id: "secrets", header: "Required secrets", accessor: (route) => route.requiredSecrets.join(", ") },
    { id: "enabledIn", header: "Enabled in", accessor: (route) => route.enabledIn.join(", ") },
    { id: "costClass", header: "Cost class", accessor: (route) => route.costClass, sortable: true, cell: (route) => <CostBadge costClass={route.costClass} /> },
    { id: "lead", header: "Greeting lead-in (ms)", accessor: (route) => route.greetingLeadInMs ?? "", align: "right" },
  ];

  return (
    <div className="flex flex-col gap-3.5">
      <PageHeader
        title="Voice routes"
        description="The test numbers the twoway driver can dial. A scenario picks one by features, languages and cost."
        actions={
          <Link to="/qa/voice/routes" search={(previous) => ({ ...previous, add: true })} className={buttonVariants()}>
            Add route
          </Link>
        }
      />
      <VoiceTabs current="routes" />
      <Input
        aria-label="Search routes"
        placeholder="Search by dest, feature, language or vendor"
        className="max-w-80"
        value={search.q ?? ""}
        onChange={(event) => void navigate({ search: (previous) => ({ ...previous, q: event.target.value === "" ? undefined : event.target.value }), replace: true })}
      />
      {query.isPending ? (
        <Loading label="Loading routes" rows={4} />
      ) : query.isError ? (
        <ErrorView error={query.error} onRetry={() => void query.refetch()} />
      ) : (
        <DataTable
          caption="Voice route catalog"
          columns={columns}
          rows={shown ?? []}
          rowId={(route) => route.dest}
          labels={{
            sortBy: (header) => `Sort by ${header}`,
            exportCsv: "Export CSV",
            emptyTitle: "No routes",
            emptyDescription: "Add a route, or enable the skill again to seed the catalog from voice.yaml.",
          }}
        />
      )}
      <Dialog open={open} onOpenChange={(next) => (next ? undefined : close())}>
        <DialogContent closeLabel="Close route editor" aria-label={editing === undefined ? "Add route" : `Edit route ${editing.dest}`}>
          <RouteForm route={editing} onDone={close} />
        </DialogContent>
      </Dialog>
    </div>
  );
}

const routeSchema = z.object({
  dest: z.string().regex(/^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$/, "Use letters, digits, dot, dash or underscore, for example 12345-deepl"),
  features: z.string(),
  languages: z.string(),
  vendors: z.string(),
  requiredSecrets: z.string(),
  enabledIn: z.array(z.string()),
  costClass: z.enum(COST_CLASSES, { error: "Pick low, medium or high" }),
  greetingLeadInMs: z.string().regex(/^\d*$/, "Use whole milliseconds, or leave empty"),
  notes: z.string(),
});

function RouteForm({ route, onDone }: { route: VoiceRoute | undefined; onDone: () => void }) {
  const create = useCreateVoiceRoute();
  const update = useUpdateVoiceRoute();
  const [problem, setProblem] = useState<string | undefined>(undefined);
  const form = useForm({
    defaultValues: {
      dest: route?.dest ?? "",
      features: route?.features.join(", ") ?? "",
      languages: route?.languages.join(", ") ?? "",
      vendors: route?.vendors.join(", ") ?? "",
      requiredSecrets: route?.requiredSecrets.join(", ") ?? "",
      enabledIn: route?.enabledIn ?? ["ci", "local"],
      costClass: route?.costClass ?? "medium",
      greetingLeadInMs: route?.greetingLeadInMs == null ? "" : String(route.greetingLeadInMs),
      notes: route?.notes ?? "",
    },
    validators: { onChange: routeSchema, onSubmit: routeSchema },
    onSubmit: async ({ value }) => {
      setProblem(undefined);
      const body: Record<string, unknown> = {
        dest: value.dest,
        features: splitList(value.features),
        languages: splitList(value.languages),
        vendors: splitList(value.vendors),
        requiredSecrets: splitList(value.requiredSecrets),
        enabledIn: value.enabledIn,
        costClass: value.costClass,
      };
      if (value.greetingLeadInMs !== "") body["greetingLeadInMs"] = Number(value.greetingLeadInMs);
      if (value.notes.trim() !== "") body["notes"] = value.notes.trim();
      try {
        if (route === undefined) await create.mutateAsync(body);
        else await update.mutateAsync({ dest: route.dest, body });
        onDone();
      } catch (failure) {
        setProblem(findingsFromError((failure as { details?: unknown }).details)[0]?.message ?? (failure as { message?: string }).message ?? "The route was not saved.");
      }
    },
  });
  return (
    <form
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        void form.handleSubmit();
      }}
    >
      <DialogHeader>
        <DialogTitle>{route === undefined ? "Add route" : `Edit route ${route.dest}`}</DialogTitle>
        <DialogDescription>Lists are comma-separated. Secrets are names only; the values stay in the vault.</DialogDescription>
      </DialogHeader>
      <div className="flex max-h-[60vh] flex-col gap-3 overflow-y-auto pr-1">
        <form.Field name="dest">{(field) => <TextField field={field} label="Dest" required requiredLabel="(required)" disabled={route !== undefined} />}</form.Field>
        <form.Field name="features">{(field) => <TextField field={field} label="Features" />}</form.Field>
        <form.Field name="languages">{(field) => <TextField field={field} label="Languages" description="Language subtags, for example en, es." />}</form.Field>
        <form.Field name="vendors">{(field) => <TextField field={field} label="Vendors" />}</form.Field>
        <form.Field name="requiredSecrets">{(field) => <TextField field={field} label="Required secrets" description="Names of the secrets the route needs." />}</form.Field>
        <form.Field name="enabledIn">{(field) => <MultiField field={field} label="Enabled in" options={ENVIRONMENTS.map((value) => ({ value, label: value }))} />}</form.Field>
        <form.Field name="costClass">
          {(field) => <SelectField field={field} label="Cost class" placeholder="Choose" options={COST_CLASSES.map((value) => ({ value, label: value }))} />}
        </form.Field>
        <form.Field name="greetingLeadInMs">{(field) => <TextField field={field} label="Greeting lead-in (ms)" type="text" />}</form.Field>
        <form.Field name="notes">{(field) => <TextField field={field} label="Notes" />}</form.Field>
        {problem === undefined ? null : (
          <p role="alert" className="border-l-2 border-fail bg-fail-soft px-2 py-1 text-xs text-fail">
            {problem}
          </p>
        )}
      </div>
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onDone}>
          Cancel
        </Button>
        <Button type="submit" disabled={create.isPending || update.isPending}>
          {route === undefined ? "Add route" : "Save route"}
        </Button>
      </DialogFooter>
    </form>
  );
}
