import { Button } from "@forge-qa/ui/primitives/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@forge-qa/ui/primitives/table";
import { useId } from "react";
import { useDraft, useDraftStore } from "../model/draft-store";
import { ALL_OPS, expectedText, parseExpected, pathSuggestions } from "../model/expectations";
import { SOURCES, type ArtifactSource, type Expectation } from "../model/types";
import { Pick, TextInput } from "./inputs";

export interface ExpectationsTableProps {
  sources: readonly ArtifactSource[];
  acIds: readonly string[];
}

function inferredType(sources: readonly ArtifactSource[], expectation: Expectation): string | undefined {
  return pathSuggestions(sources, expectation.source).find((suggestion) => suggestion.path === expectation.location)?.valueType;
}

/**
 * Native twoway expectations. The location field completes from the well-known paths of the chosen
 * source in the artifact registry, so a source added there is offered with no code change.
 */
export function ExpectationsTable({ sources, acIds }: ExpectationsTableProps) {
  const store = useDraftStore();
  const expectations = useDraft((state) => state.expectations);
  const base = useId();
  const sourceOptions = [...new Set<string>([...SOURCES, ...sources.map((entry) => entry.source)])].map((value) => ({ value, label: value }));
  return (
    <div className="flex flex-col gap-2">
      {expectations.length === 0 ? (
        <p className="rounded-md bg-muted px-3 py-4 text-[13px] text-muted-foreground">No expectations yet. Add one to prove an acceptance criterion on an output artifact.</p>
      ) : (
        <Table>
          <caption className="sr-only">Expectations</caption>
          <TableHeader>
            <TableRow>
              <TableHead>Source</TableHead>
              <TableHead>Location</TableHead>
              <TableHead>Op</TableHead>
              <TableHead>Expected</TableHead>
              <TableHead>AC</TableHead>
              <TableHead>
                <span className="sr-only">Actions</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {expectations.map((expectation, index) => {
              const listId = `${base}-paths-${index}`;
              const suggestions = pathSuggestions(sources, expectation.source);
              const type = inferredType(sources, expectation);
              const update = (patch: Partial<Expectation>) => store.getState().updateExpectation(index, patch);
              const n = index + 1;
              return (
                <TableRow key={index} data-expectation={index}>
                  <TableCell className="min-w-28">
                    <Pick label={`Expectation ${n} source`} value={expectation.source} options={sourceOptions} onChange={(source) => update({ source })} />
                  </TableCell>
                  <TableCell className="min-w-48">
                    <TextInput hideLabel label={`Expectation ${n} location`} value={expectation.location} list={listId} onChange={(location) => update({ location })} mono />
                    <datalist id={listId} data-source={expectation.source}>
                      {suggestions.map((suggestion) => (
                        <option key={suggestion.path} value={suggestion.path} label={suggestion.valueType} />
                      ))}
                    </datalist>
                  </TableCell>
                  <TableCell className="min-w-32">
                    <TextInput hideLabel label={`Expectation ${n} op`} value={expectation.op} list={`${base}-ops`} onChange={(op) => update({ op })} mono />
                  </TableCell>
                  <TableCell className="min-w-40">
                    <TextInput
                      hideLabel
                      label={`Expectation ${n} expected`}
                      value={expectedText(expectation.expected)}
                      onChange={(text) => update({ expected: parseExpected(text, type) })}
                      {...(type === undefined ? {} : { placeholder: type })}
                    />
                  </TableCell>
                  <TableCell className="min-w-24">
                    <TextInput hideLabel label={`Expectation ${n} AC`} value={expectation.acId ?? ""} list={`${base}-acs`} onChange={(acId) => update({ acId })} />
                  </TableCell>
                  <TableCell>
                    <Button variant="ghost" size="sm" onClick={() => store.getState().removeExpectation(index)}>
                      Remove expectation {n}
                    </Button>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
      <datalist id={`${base}-ops`}>
        {ALL_OPS.map((op) => (
          <option key={op} value={op} />
        ))}
      </datalist>
      <datalist id={`${base}-acs`}>
        {acIds.map((ac) => (
          <option key={ac} value={ac} />
        ))}
      </datalist>
      <div>
        <Button variant="outline" size="sm" onClick={() => store.getState().addExpectation({ source: "TRANSCRIPT", location: "", op: "ContainsI", expected: "", acId: acIds[0] ?? "" })}>
          Add expectation
        </Button>
      </div>
    </div>
  );
}
