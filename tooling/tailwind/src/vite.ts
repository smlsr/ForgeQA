import tailwindcss from "@tailwindcss/vite";
import type { PluginOption } from "vite";

/** Vite plugin that compiles `@forge-qa/tailwind-config/preset.css` and the utilities an app uses. */
export function forgeQaTailwind(): PluginOption {
  return tailwindcss();
}
