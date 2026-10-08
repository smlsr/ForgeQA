export interface ShotArgs {
  /** Screen ids to shoot; null means every screen. */
  only: string[] | null;
  /** Re-capture to a temp folder and fail on any difference from the committed files. */
  check: boolean;
}

/** `docs:shots -- --only 00,01 [--check]`. A bare `--` (pnpm forwards it) is ignored. */
export function parseShotArgs(argv: readonly string[]): ShotArgs {
  const args: ShotArgs = { only: null, check: false };
  const rest = argv.filter((word) => word !== "--");
  for (let index = 0; index < rest.length; index += 1) {
    const word = rest[index] ?? "";
    if (word === "--check") {
      args.check = true;
    } else if (word === "--only" || word.startsWith("--only=")) {
      const value = word === "--only" ? rest[(index += 1)] : word.slice("--only=".length);
      const ids = (value ?? "").split(",").map((id) => id.trim()).filter((id) => id !== "");
      if (ids.length === 0) throw new Error("--only needs one or more screen ids, for example --only 00,01");
      args.only = [...(args.only ?? []), ...ids];
    } else {
      throw new Error(`unknown argument: ${word}. Use --only <id>[,<id>] and --check.`);
    }
  }
  return args;
}
