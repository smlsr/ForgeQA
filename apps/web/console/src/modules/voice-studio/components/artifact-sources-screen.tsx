import { Button, buttonVariants } from "@forge-qa/ui/primitives/button";
import { Checkbox } from "@forge-qa/ui/primitives/checkbox";
import { ControlLabel } from "@forge-qa/ui/primitives/label";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@forge-qa/ui/primitives/dialog";
import { TextField } from "@forge-qa/ui/forms/text-field";
import { DataTable, type DataTableColumn } from "@forge-qa/ui/patterns/data-table";
import { Loading } from "@forge-qa/ui/patterns/loading";
import { PageHeader } from "@forge-qa/ui/patterns/page-header";
import { useForm } from "@tanstack/react-form";
import { getRouteApi, Link } from "@tanstack/react-router";
import { useState } from "react";
import { z } from "zod";
import { useCreateVoiceArtifactSource } from "../../../api/voice";
import { ErrorView } from "../../../app/error-view";
import { useSourceRegistry } from "../model/data";
import { findingsFromError } from "../model/lint";
import { VALUE_TYPES, type ArtifactSource } from "../model/types";
import { splitList } from "../model/wire";
import { VoiceGate } from "./voice-gate";
import { VoiceTabs } from "./voice-tabs";

const routeApi = getRouteApi("/qa/voice/artifact-sources");

export function ArtifactSourcesScreen() {
  return (
    <VoiceGate>
      <ArtifactSources />
    </VoiceGate>
  );
}

function ArtifactSources() {
  const search = routeApi.useSearch();
  const navigate = routeApi.useNavigate();
  const { query, sources } = useSourceRegistry();
  const close = () => void navigate({ search: (previous) => ({ ...previous, add: undefined }) });
  const columns: DataTableColumn<ArtifactSource>[] = [
    { id: "source", header: "Source", accessor: (row) => row.source, sortable: true, cell: (row) => <span className="font-mono font-medium">{row.source}</span> },
    { id: "suffix", header: "Object suffix", accessor: (row) => row.objectSuffix, cell: (row) => <span className="font-mono">{row.objectSuffix === "" ? "(none)" : row.objectSuffix}</span> },
    { id: "required", header: "Required", accessor: (row) => (row.required ? "yes" : "no"), sortable: true },
    {
      id: "paths",
      header: "Well-known paths",
      accessor: (row) => row.wellKnownPaths.map((item) => item.path).join(", "),
      cell: (row) => (
        <details>
          <summary className="cursor-pointer">{row.wellKnownPaths.length} paths</summary>
          <ul className="m-0 mt-1 list-none p-0 font-mono text-[11.5px]">
            {row.wellKnownPaths.map((item) => (
              <li key={item.path}>
                {item.path}
                {item.valueType === undefined ? "" : ` : ${item.valueType}`}
              </li>
            ))}
          </ul>
        </details>
      ),
    },
  ];
  return (
    <div className="flex flex-col gap-3.5">
      <PageHeader
        title="Artifact sources"
        description="The outputs twoway writes. Add one entry and the compiler, the linter and the expectation autocomplete pick it up."
        actions={
          <Link to="/qa/voice/artifact-sources" search={{ add: true }} className={buttonVariants()}>
            Add source
          </Link>
        }
      />
      <VoiceTabs current="artifact-sources" />
      {query.isPending ? (
        <Loading label="Loading artifact sources" rows={4} />
      ) : query.isError ? (
        <ErrorView error={query.error} onRetry={() => void query.refetch()} />
      ) : (
        <DataTable
          caption="Artifact registry"
          columns={columns}
          rows={sources ?? []}
          rowId={(row) => row.source}
          labels={{ sortBy: (header) => `Sort by ${header}`, exportCsv: "Export CSV", emptyTitle: "No artifact sources", emptyDescription: "Add the first output the twoway server writes." }}
        />
      )}
      <Dialog open={search.add === true} onOpenChange={(next) => (next ? undefined : close())}>
        <DialogContent closeLabel="Close source editor" aria-label="Add artifact source">
          <SourceForm onDone={close} />
        </DialogContent>
      </Dialog>
    </div>
  );
}

const sourceSchema = z.object({
  source: z.string().regex(/^[A-Z][A-Z0-9_]{0,63}$/, "Use capitals, digits and underscore, for example EMPATHY"),
  objectSuffix: z.string().regex(/^[A-Za-z0-9._-]{0,64}$/, "Use letters, digits, dot, dash or underscore, for example _empathy"),
  required: z.boolean(),
  wellKnownPaths: z.string().refine(
    (text) => splitList(text).every((entry) => !entry.includes(":") || (VALUE_TYPES as readonly string[]).includes(entry.slice(entry.lastIndexOf(":") + 1))),
    `A value type is one of ${VALUE_TYPES.join(", ")}`,
  ),
});

function parsePaths(text: string): { path: string; valueType?: string }[] {
  return splitList(text).map((entry) => {
    const cut = entry.lastIndexOf(":");
    if (cut < 0) return { path: entry };
    return { path: entry.slice(0, cut), valueType: entry.slice(cut + 1) };
  });
}

function SourceForm({ onDone }: { onDone: () => void }) {
  const create = useCreateVoiceArtifactSource();
  const [problem, setProblem] = useState<string | undefined>(undefined);
  const form = useForm({
    defaultValues: { source: "", objectSuffix: "", required: false, wellKnownPaths: "" },
    validators: { onChange: sourceSchema, onSubmit: sourceSchema },
    onSubmit: async ({ value }) => {
      setProblem(undefined);
      try {
        await create.mutateAsync({
          source: value.source,
          objectSuffix: value.objectSuffix,
          required: value.required,
          fieldMap: {},
          wellKnownPaths: parsePaths(value.wellKnownPaths),
        });
        onDone();
      } catch (failure) {
        setProblem(findingsFromError((failure as { details?: unknown }).details)[0]?.message ?? (failure as { message?: string }).message ?? "The source was not added.");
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
        <DialogTitle>Add artifact source</DialogTitle>
        <DialogDescription>Register a twoway output. Paths are comma-separated; add a value type after a colon, for example analysis.empathy.score:int.</DialogDescription>
      </DialogHeader>
      <div className="flex flex-col gap-3">
        <form.Field name="source">{(field) => <TextField field={field} label="Source" required requiredLabel="(required)" placeholder="EMPATHY" />}</form.Field>
        <form.Field name="objectSuffix">{(field) => <TextField field={field} label="Object suffix" description="Appended to the transaction id, for example _empathy." />}</form.Field>
        <form.Field name="required">
          {(field) => (
            <ControlLabel>
              <Checkbox checked={field.state.value} onCheckedChange={(checked) => field.handleChange(checked)} />
              Required: a run without this output is an environment failure
            </ControlLabel>
          )}
        </form.Field>
        <form.Field name="wellKnownPaths">{(field) => <TextField field={field} label="Well-known paths" description="What the expectation autocomplete offers." />}</form.Field>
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
        <Button type="submit" disabled={create.isPending}>
          Add source
        </Button>
      </DialogFooter>
    </form>
  );
}
