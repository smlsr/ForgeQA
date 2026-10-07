import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@forge-qa/ui/primitives/table";
import { StatusChip } from "@forge-qa/ui/patterns/status-chip";
import { hasErrors, hintFor } from "../model/lint";
import type { LintFinding } from "../model/types";

export interface LintPanelProps {
  findings: readonly LintFinding[];
  /** Where the findings came from: shown in the summary. */
  origin: "validate" | "compile" | "save";
}

/** Rule, level, message and fix hint of every finding. Errors block Run; the summary is a live region. */
export function LintPanel({ findings, origin }: LintPanelProps) {
  const errors = findings.filter((finding) => finding.level === "error").length;
  const warnings = findings.length - errors;
  const verb = origin === "compile" ? "Compile" : origin === "save" ? "Save" : "Validate";
  const summary =
    findings.length === 0
      ? `${verb}: no lint findings.`
      : `${verb}: ${errors} ${errors === 1 ? "error" : "errors"}, ${warnings} ${warnings === 1 ? "warning" : "warnings"}.${hasErrors(findings) ? " Run is blocked until the errors are fixed." : ""}`;
  return (
    <section aria-label="Lint results" data-state={hasErrors(findings) ? "lint-errors" : "lint-clean"} className="flex flex-col gap-2">
      <p role="status" aria-live="polite" className="text-[13px] font-medium">
        {summary}
      </p>
      {findings.length === 0 ? null : (
        <Table>
          <caption className="sr-only">Lint findings</caption>
          <TableHeader>
            <TableRow>
              <TableHead>Rule</TableHead>
              <TableHead>Level</TableHead>
              <TableHead>Message</TableHead>
              <TableHead>Fix hint</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {findings.map((finding, index) => (
              <TableRow key={`${finding.rule}-${index}`}>
                <TableCell className="font-mono">{finding.rule}</TableCell>
                <TableCell>
                  <StatusChip status={finding.level === "error" ? "fail" : "risk"} label={finding.level} />
                </TableCell>
                <TableCell>{finding.message}</TableCell>
                <TableCell>{hintFor(finding.rule)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
    </section>
  );
}
