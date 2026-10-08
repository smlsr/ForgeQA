import type { Expectation, LintFinding, Timeline } from "./types";

/** What to do about each compiler rule; the compiler's own message says what is wrong. */
export const LINT_HINTS: Record<string, string> = {
  no_numeric_not_equal: 'There is no numeric !=. Use Range("min,max") or two tests (< and >).',
  value_type_required: "Set valueType (int, int32, int64, string or bool) on the expectation; only ISNULL and NOTNULL may omit it.",
  unique_test_names: "Give every native test its own name.",
  unexpressible: "No artifact source can carry this expectation. Register the output under Artifact sources or ask for it in the E2E suite.",
  qa_scoring_required: "The route needs qa_scoring or translation_scoring enabled for STATS, QA and SCORE expectations. Pick another route or send a route request.",
  invalid_scenario: "Fix the field named in the message, then compile again.",
  lint: "Fix the expectation or turn named in the message, then compile again.",
};

export function hintFor(rule: string): string {
  return LINT_HINTS[rule] ?? "Fix the expectation named in the message, then compile again.";
}

export function hasErrors(findings: readonly LintFinding[]): boolean {
  return findings.some((finding) => finding.level === "error");
}

function isNumericExpectation(expectation: Expectation, numericPaths: ReadonlySet<string>): boolean {
  if (typeof expectation.expected === "number") return true;
  return numericPaths.has(`${expectation.source}:${expectation.location}`);
}

/** The checks of the compiler that need no server: shown by Validate and before a save. */
export function validateDraft(draft: Timeline, numericPaths: ReadonlySet<string> = new Set()): LintFinding[] {
  const findings: LintFinding[] = [];
  const error = (rule: string, message: string) => findings.push({ level: "error", rule, message });
  if (draft.name.trim() === "") error("invalid_scenario", "name is required");
  if (draft.route.trim() === "") error("invalid_scenario", "route is required: pick a route or send a route request");
  if (draft.turns.length === 0) error("invalid_scenario", "turns: at least one turn is required");
  draft.turns.forEach((turn, index) => {
    if (turn.dtmf !== undefined && turn.dtmf !== "" && !/^[0-9A-D*#]+$/.test(turn.dtmf)) {
      error("invalid_scenario", `turns[${index}].dtmf: use digits 0-9, A-D, * and #`);
    }
    if (turn.overlap === true && turn.startMs === undefined) {
      error("invalid_scenario", `turns[${index}].startMs: an overlapping turn needs a start offset`);
    }
  });
  draft.expectations.forEach((expectation, index) => {
    if (expectation.op === "!=" && isNumericExpectation(expectation, numericPaths)) {
      error("no_numeric_not_equal", `${expectation.source} ${expectation.location} uses != on a numeric value (expectations[${index}])`);
    }
    if (expectation.location.trim() === "") error("invalid_scenario", `expectations[${index}].location: a location is required`);
  });
  return findings;
}

interface ApiIssue {
  path?: unknown;
  message?: unknown;
}

function ruleOf(message: string): string {
  return /no numeric !=/.test(message) ? "no_numeric_not_equal" : "invalid_scenario";
}

/** Findings out of a failed save or compile: the 422 `lint_failed` list, or the `invalid_scenario` issues. */
export function findingsFromError(details: unknown): LintFinding[] {
  const body = (typeof details === "object" && details !== null ? details : {}) as { lint?: unknown; issues?: unknown; message?: unknown };
  if (Array.isArray(body.lint)) {
    return body.lint.flatMap((item) => {
      const finding = item as Partial<LintFinding>;
      return typeof finding.rule === "string" && typeof finding.message === "string"
        ? [{ level: finding.level ?? "error", rule: finding.rule, message: finding.message }]
        : [];
    });
  }
  if (Array.isArray(body.issues)) {
    return (body.issues as ApiIssue[]).map((issue) => {
      const message = typeof issue.message === "string" ? issue.message : "invalid";
      const path = typeof issue.path === "string" && issue.path !== "" ? `${issue.path}: ` : "";
      return { level: "error", rule: ruleOf(message), message: `${path}${message}` };
    });
  }
  return typeof body.message === "string" ? [{ level: "error", rule: "lint", message: body.message }] : [];
}
