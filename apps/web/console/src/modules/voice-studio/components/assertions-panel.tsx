import { Button } from "@forge-qa/ui/primitives/button";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@forge-qa/ui/primitives/table";
import { useDraft, useDraftStore } from "../model/draft-store";
import { ASSERTION_KINDS } from "../model/types";
import { Pick, TextInput } from "./inputs";

/** Agent-side assertions: WER, chrF, judge, timing or trend against a threshold. */
export function AssertionsPanel() {
  const store = useDraftStore();
  const assertions = useDraft((state) => state.agentAssertions);
  return (
    <div className="flex flex-col gap-2">
      {assertions.length === 0 ? (
        <p className="text-[13px] text-muted-foreground">No agent assertions. The gates in voice.yaml still apply.</p>
      ) : (
        <Table>
          <caption className="sr-only">Agent assertions</caption>
          <TableHeader>
            <TableRow>
              <TableHead>Kind</TableHead>
              <TableHead>Target</TableHead>
              <TableHead>Threshold</TableHead>
              <TableHead>
                <span className="sr-only">Actions</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {assertions.map((assertion, index) => {
              const n = index + 1;
              return (
                <TableRow key={index}>
                  <TableCell className="min-w-24">
                    <Pick
                      label={`Assertion ${n} kind`}
                      value={assertion.kind}
                      options={ASSERTION_KINDS.map((kind) => ({ value: kind, label: kind }))}
                      onChange={(kind) => store.getState().updateAssertion(index, { kind })}
                    />
                  </TableCell>
                  <TableCell>
                    <TextInput hideLabel label={`Assertion ${n} target`} value={assertion.target} onChange={(target) => store.getState().updateAssertion(index, { target })} />
                  </TableCell>
                  <TableCell className="w-24">
                    <TextInput
                      hideLabel
                      label={`Assertion ${n} threshold`}
                      type="number"
                      value={String(assertion.threshold)}
                      onChange={(text) => store.getState().updateAssertion(index, { threshold: Number.isFinite(Number(text)) ? Number(text) : 0 })}
                    />
                  </TableCell>
                  <TableCell>
                    <Button variant="ghost" size="sm" onClick={() => store.getState().removeAssertion(index)}>
                      Remove assertion {n}
                    </Button>
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
      <div>
        <Button variant="outline" size="sm" onClick={() => store.getState().addAssertion({ kind: "wer", target: "caller turns", threshold: 0.15 })}>
          Add assertion
        </Button>
      </div>
    </div>
  );
}
