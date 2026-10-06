/** Brand palette of FORGEQA/spec/CURSOR_PREAMBLE.md section 12. */
export const brand = {
  ink: "#182A2E",
  paper: "#F7FAFA",
  teal: "#0B6E6E",
  ground: "#0E1719",
  mint: "#43B3AD",
  line: "#D5DEDE",
  fail: "#8B2E2E",
  risk: "#9A6212",
} as const;

export const fonts = {
  sans: '"IBM Plex Sans", system-ui, -apple-system, "Segoe UI", Arial, sans-serif',
  mono: '"IBM Plex Mono", ui-monospace, Menlo, monospace',
} as const;

export type ThemeName = "light" | "dark";

/** Semantic tokens. Each key becomes the CSS variable `--fqa-<key>`. */
export interface SemanticTokens {
  background: string;
  foreground: string;
  card: string;
  muted: string;
  "muted-foreground": string;
  border: string;
  control: string;
  primary: string;
  "primary-foreground": string;
  accent: string;
  ground: string;
  "ground-foreground": string;
  "ground-muted": string;
  ring: string;
  pass: string;
  fail: string;
  risk: string;
  info: string;
  awaiting: string;
  "kicked-back": string;
  untested: string;
  "fail-soft": string;
}

export const themes: Record<ThemeName, SemanticTokens> = {
  light: {
    background: brand.paper,
    foreground: brand.ink,
    card: "#FFFFFF",
    muted: "#EAF1F1",
    "muted-foreground": "#52666A",
    border: brand.line,
    control: "#6F8589",
    primary: brand.teal,
    "primary-foreground": "#FFFFFF",
    accent: brand.mint,
    ground: brand.ground,
    "ground-foreground": "#C9D4D4",
    "ground-muted": "#9DB0B3",
    ring: brand.teal,
    pass: brand.teal,
    fail: brand.fail,
    risk: brand.risk,
    info: "#245E9A",
    awaiting: "#3F5B7A",
    "kicked-back": "#A03A1C",
    untested: "#52666A",
    "fail-soft": "#F8ECEA",
  },
  dark: {
    background: brand.ground,
    foreground: "#E8F0F0",
    card: "#152225",
    muted: "#1C2D30",
    "muted-foreground": "#9DB2B4",
    border: "#2B3F43",
    control: "#7F9699",
    primary: brand.mint,
    "primary-foreground": brand.ground,
    accent: brand.mint,
    ground: "#0A1113",
    "ground-foreground": "#C9D4D4",
    "ground-muted": "#9DB0B3",
    ring: brand.mint,
    pass: "#5BC8C1",
    fail: "#EC9A9A",
    risk: "#E3AE55",
    info: "#86B9EC",
    awaiting: "#A3B9D8",
    "kicked-back": "#F29A7C",
    untested: "#9DB2B4",
    "fail-soft": "#2D1B1D",
  },
};

export const statuses = ["pass", "fail", "risk", "kicked_back", "awaiting", "untested"] as const;
export type Status = (typeof statuses)[number];

export function cssVarName(key: keyof SemanticTokens): string {
  return `--fqa-${key}`;
}

/** The CSS custom properties of one theme, for code that must set them inline (for example inside a shadow root). */
export function themeVars(theme: ThemeName): Record<string, string> {
  const tokens = themes[theme];
  return Object.fromEntries(
    (Object.keys(tokens) as (keyof SemanticTokens)[]).map((key) => [cssVarName(key), tokens[key]]),
  );
}
