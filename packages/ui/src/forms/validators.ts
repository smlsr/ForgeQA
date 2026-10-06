import { parse, YAMLParseError } from "yaml";
import { z } from "zod";

/** Required, trimmed, non-empty text. The message is passed in so it can be translated. */
export function requiredText(message: string): z.ZodString {
  return z.string().trim().min(1, { message });
}

export interface YamlErrorDetail {
  reason: string;
  line: number | undefined;
  column: number | undefined;
}

/** A string that must be a valid YAML document. `message` builds the text from the parser's reason and position. */
export function yamlText(message: (detail: YamlErrorDetail) => string) {
  return z.string().superRefine((value, ctx) => {
    try {
      parse(value);
    } catch (error) {
      const detail: YamlErrorDetail =
        error instanceof YAMLParseError
          ? { reason: (error.message.split("\n")[0] ?? error.message).replace(/ at line \d+, column \d+:?$/, ""), line: error.linePos?.[0].line, column: error.linePos?.[0].col }
          : { reason: error instanceof Error ? error.message : String(error), line: undefined, column: undefined };
      ctx.addIssue({ code: "custom", message: message(detail) });
    }
  });
}

/** Zero or more picks out of a fixed list. */
export function oneOfMany(options: readonly string[], message: string) {
  return z.array(z.enum(options as [string, ...string[]], { message })).min(1, { message });
}
