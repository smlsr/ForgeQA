import { err, ok, type Result } from "@forge-qa/platform/result";
import { type z, type ZodType } from "zod";

export interface ContractIssue {
  /** Dotted path of the offending field, e.g. `overall` or `stages.0.status`; `(root)` for the body itself. */
  path: string;
  message: string;
  code: string;
}

export interface ContractError {
  kind: "Contract";
  message: string;
  issues: ContractIssue[];
}

function pathToString(path: readonly PropertyKey[]): string {
  return path.length === 0 ? "(root)" : path.map(String).join(".");
}

function contractError(issues: ContractIssue[], message?: string): ContractError {
  return {
    kind: "Contract",
    message: message ?? issues.map((issue) => `${issue.path}: ${issue.message}`).join("; "),
    issues,
  };
}

/**
 * Parses `data` with `schema` and never throws. A mismatch is `err(ContractError)` listing every
 * offending path, so a server change fails at the HTTP boundary with a precise location.
 */
export function parse<S extends ZodType>(schema: S, data: unknown): Result<z.output<S>, ContractError> {
  try {
    const parsed = schema.safeParse(data);
    if (parsed.success) return ok(parsed.data);
    return err(
      contractError(
        parsed.error.issues.map((issue) => ({
          path: pathToString(issue.path),
          message: issue.message,
          code: issue.code,
        })),
      ),
    );
  } catch (thrown) {
    const reason = thrown instanceof Error ? thrown.message : "unknown failure";
    return err(contractError([], `schema threw while parsing: ${reason}`));
  }
}
