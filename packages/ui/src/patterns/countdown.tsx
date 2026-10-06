import { useEffect, useState } from "react";
import { cn } from "../lib/cn";

export interface CountdownProps {
  /** Epoch milliseconds the countdown ends at. */
  until: number;
  /** Accessible name of the timer, for example "Time to SLA breach". */
  label: string;
  /** Renders the remaining milliseconds. Defaults to h:mm:ss. */
  format?: (remainingMs: number) => string;
  /** Shown once the time has run out. */
  expiredLabel: string;
  /** Clock source, injectable for tests and stories. */
  now?: () => number;
  className?: string;
}

export function formatClock(remainingMs: number): string {
  const total = Math.max(0, Math.floor(remainingMs / 1000));
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = total % 60;
  return `${hours}:${String(minutes).padStart(2, "0")}:${String(seconds).padStart(2, "0")}`;
}

/** Ticks once a second. role="timer" is not announced on every tick; the expiry flips to the fail colour and text. */
export function Countdown({ until, label, format = formatClock, expiredLabel, now = Date.now, className }: CountdownProps) {
  const [current, setCurrent] = useState(now);
  useEffect(() => {
    const id = setInterval(() => setCurrent(now()), 1000);
    return () => clearInterval(id);
  }, [now]);
  const remaining = until - current;
  const expired = remaining <= 0;
  return (
    <span
      role="timer"
      aria-label={label}
      data-expired={expired}
      className={cn("font-mono text-[13px] tabular-nums", expired ? "font-semibold text-fail" : "text-foreground", className)}
    >
      {expired ? expiredLabel : format(remaining)}
    </span>
  );
}
