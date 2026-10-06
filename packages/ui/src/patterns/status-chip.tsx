import type { ComponentProps, ReactNode } from "react";
import { cn } from "../lib/cn";
import type { Status } from "../tokens/tokens";

const tones: Record<Status, { outline: string; solid: string }> = {
  pass: { outline: "border-pass bg-pass/10 text-pass", solid: "border-pass bg-pass text-white dark:text-ground" },
  fail: { outline: "border-fail bg-fail/10 text-fail", solid: "border-fail bg-fail text-white dark:text-ground" },
  risk: { outline: "border-risk bg-risk/10 text-risk", solid: "border-risk bg-risk text-white dark:text-ground" },
  kicked_back: {
    outline: "border-kicked-back bg-kicked-back/10 text-kicked-back",
    solid: "border-kicked-back bg-kicked-back text-white dark:text-ground",
  },
  awaiting: {
    outline: "border-awaiting bg-awaiting/10 text-awaiting",
    solid: "border-awaiting bg-awaiting text-white dark:text-ground",
  },
  untested: {
    outline: "border-untested border-dashed bg-transparent text-untested",
    solid: "border-untested bg-untested text-white dark:text-ground",
  },
};

const icons: Record<Status, ReactNode> = {
  pass: <path d="M2.5 6.5l2.5 2.5 4.5-5.5" />,
  fail: <path d="M3 3l6 6M9 3l-6 6" />,
  risk: <path d="M6 2.2L10.4 10H1.6L6 2.2zM6 5.2v2.3M6 8.8v.1" />,
  kicked_back: <path d="M4.5 3L2 5.5 4.5 8M2 5.5h5a2.5 2.5 0 010 5H5.5" />,
  awaiting: <path d="M6 1.8a4.2 4.2 0 100 8.4 4.2 4.2 0 000-8.4zM6 3.6V6l1.6 1" />,
  untested: <path d="M3 6h6" />,
};

export interface StatusChipProps extends Omit<ComponentProps<"span">, "children"> {
  status: Status;
  /** Visible text. The icon and the text carry the meaning, never the colour alone. */
  label: string;
  variant?: "outline" | "solid";
}

export function StatusChip({ status, label, variant = "outline", className, ...props }: StatusChipProps) {
  return (
    <span
      data-status={status}
      data-variant={variant}
      className={cn(
        "inline-flex items-center gap-1 whitespace-nowrap rounded-full border px-2 py-px text-[11.5px] font-semibold tracking-[.02em]",
        tones[status][variant],
        className,
      )}
      {...props}
    >
      <svg
        aria-hidden="true"
        viewBox="0 0 12 12"
        className="size-3 shrink-0"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        {icons[status]}
      </svg>
      {label}
    </span>
  );
}
