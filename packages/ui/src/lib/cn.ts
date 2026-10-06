import { clsx, type ClassValue } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs));
}

/** Base UI parts accept a class string or a function of their state; this merges a base class into either. */
export type StateClassName<S> = string | ((state: S) => string | undefined) | undefined;

export function withClass<S>(base: string, className: StateClassName<S>): string | ((state: S) => string) {
  if (typeof className === "function") return (state: S) => cn(base, className(state));
  return cn(base, className);
}
