export function assertNever(value: never, message?: string): never {
  throw new Error(message ?? `Unexpected value: ${String(value)}`);
}

const MICROS_PER_USD = 1_000_000;

export interface FormatUsdOptions {
  /** Fraction digits shown for amounts of one cent or more. Default 2. */
  digits?: number;
  locale?: string;
}

/** Formats USD micros (1 000 000 = $1). Sub-cent amounts keep four digits so they never show as $0.00. */
export function formatUsdMicros(micros: number, options: FormatUsdOptions = {}): string {
  if (!Number.isFinite(micros)) return "—";
  const usd = micros / MICROS_PER_USD;
  const baseDigits = options.digits ?? 2;
  const digits = usd !== 0 && Math.abs(usd) < 0.01 ? Math.max(baseDigits, 4) : baseDigits;
  return new Intl.NumberFormat(options.locale ?? "en-US", {
    style: "currency",
    currency: "USD",
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  }).format(usd);
}

/** `850 ms`, `12 s`, `2m 05s`, `1h 03m`, `2d 4h`. Negative or non-finite input renders as an em dash. */
export function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 0) return "—";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  const totalSeconds = Math.floor(ms / 1000);
  const days = Math.floor(totalSeconds / 86_400);
  const hours = Math.floor((totalSeconds % 86_400) / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${pad(minutes)}m`;
  if (minutes > 0) return `${minutes}m ${pad(seconds)}s`;
  return `${seconds} s`;
}

export type DateInput = string | number | Date;

export interface FormatDateOptions {
  locale?: string;
  /** IANA zone. Defaults to UTC so output does not depend on the machine. */
  timeZone?: string;
  /** `date` → Oct 6, 2026; `datetime` adds the time. Default `datetime`. */
  style?: "date" | "datetime";
}

export function formatDate(input: DateInput, options: FormatDateOptions = {}): string {
  const date = input instanceof Date ? input : new Date(input);
  if (Number.isNaN(date.getTime())) return "—";
  const style = options.style ?? "datetime";
  const text = new Intl.DateTimeFormat(options.locale ?? "en-US", {
    timeZone: options.timeZone ?? "UTC",
    year: "numeric",
    month: "short",
    day: "numeric",
    ...(style === "datetime" ? { hour: "numeric", minute: "2-digit" } : {}),
  }).format(date);
  // ICU versions disagree on a narrow no-break space before AM/PM.
  return text.replace(/[\u202f\u00a0]/g, " ");
}
