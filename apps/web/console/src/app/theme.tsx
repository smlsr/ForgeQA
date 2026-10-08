import { useEffect, type ReactNode } from "react";

const DARK_QUERY = "(prefers-color-scheme: dark)";

/** Follows the operating-system theme by toggling the `dark` class the tokens key off. */
export function ThemeProvider({ children }: { children: ReactNode }) {
  useEffect(() => {
    if (typeof window.matchMedia !== "function") return undefined;
    const query = window.matchMedia(DARK_QUERY);
    const apply = () => document.documentElement.classList.toggle("dark", query.matches);
    apply();
    query.addEventListener("change", apply);
    return () => query.removeEventListener("change", apply);
  }, []);
  return children;
}
