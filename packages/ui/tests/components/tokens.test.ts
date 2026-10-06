import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { brand, cssVarName, fonts, statuses, themeVars, themes, type SemanticTokens, type ThemeName } from "../../src/tokens/tokens";

const css = readFileSync(resolve(import.meta.dirname, "../../src/tokens/tokens.css"), "utf8");

function declarations(selector: RegExp): Record<string, string> {
  const block = selector.exec(css)?.[1] ?? "";
  return Object.fromEntries(Array.from(block.matchAll(/(--fqa-[\w-]+):\s*([^;]+);/g), (match) => [match[1], match[2]?.trim()]));
}

const cssByTheme: Record<ThemeName, Record<string, string | undefined>> = {
  light: declarations(/:root,\s*:host\s*\{([^}]*)\}/),
  dark: declarations(/\.dark,\s*:host\(\.dark\)\s*\{([^}]*)\}/),
};

function luminance(hex: string): number {
  const channel = (offset: number) => {
    const value = Number.parseInt(hex.slice(offset, offset + 2), 16) / 255;
    return value <= 0.03928 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4;
  };
  return 0.2126 * channel(1) + 0.7152 * channel(3) + 0.0722 * channel(5);
}

function contrast(a: string, b: string): number {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x) as [number, number];
  return (hi + 0.05) / (lo + 0.05);
}

function mix(foreground: string, background: string, alpha: number): string {
  const part = (offset: number) =>
    Math.round(Number.parseInt(foreground.slice(offset, offset + 2), 16) * alpha + Number.parseInt(background.slice(offset, offset + 2), 16) * (1 - alpha));
  return `#${[1, 3, 5].map((offset) => part(offset).toString(16).padStart(2, "0")).join("")}`;
}

describe("tokens", () => {
  it("brand palette matches CURSOR_PREAMBLE section 12", () => {
    expect(brand).toEqual({
      ink: "#182A2E",
      paper: "#F7FAFA",
      teal: "#0B6E6E",
      ground: "#0E1719",
      mint: "#43B3AD",
      line: "#D5DEDE",
      fail: "#8B2E2E",
      risk: "#9A6212",
    });
  });

  it("fonts are IBM Plex Sans and Mono", () => {
    expect(fonts.sans).toMatch(/^"IBM Plex Sans"/);
    expect(fonts.mono).toMatch(/^"IBM Plex Mono"/);
    expect(css).toContain('--font-sans: "IBM Plex Sans"');
    expect(css).toContain('--font-mono: "IBM Plex Mono"');
  });

  for (const theme of ["light", "dark"] as const) {
    it(`the TS export and tokens.css agree on every ${theme} token`, () => {
      const fromTs = Object.fromEntries(Object.entries(themeVars(theme)).map(([name, value]) => [name, value.toUpperCase()]));
      const fromCss = Object.fromEntries(Object.entries(cssByTheme[theme]).map(([name, value]) => [name, value?.toUpperCase()]));
      expect(fromCss).toEqual(fromTs);
    });

    it(`every ${theme} token is exposed to Tailwind through @theme`, () => {
      for (const key of Object.keys(themes[theme]) as (keyof SemanticTokens)[]) {
        const utility = key === "ring" ? "ring" : key;
        expect(css, `--color-${utility} for ${cssVarName(key)}`).toContain(`var(${cssVarName(key)})`);
      }
    });
  }

  it("light uses brand ink on paper and dark uses paper-range text on ground", () => {
    expect(themes.light.foreground).toBe(brand.ink);
    expect(themes.light.background).toBe(brand.paper);
    expect(themes.light.primary).toBe(brand.teal);
    expect(themes.dark.background).toBe(brand.ground);
    expect(themes.dark.primary).toBe(brand.mint);
  });

  it("no token is purple or neon", () => {
    for (const theme of Object.values(themes)) {
      for (const value of Object.values(theme)) {
        const [r, g, b] = [1, 3, 5].map((offset) => Number.parseInt(value.slice(offset, offset + 2), 16));
        const purple = (r as number) > 90 && (b as number) > (g as number) + 40 && (r as number) > (g as number) + 20;
        const neon = Math.max(r as number, g as number, b as number) > 240 && Math.min(r as number, g as number, b as number) < 40;
        expect(purple || neon, value).toBe(false);
      }
    }
  });

  for (const theme of ["light", "dark"] as const) {
    const t = themes[theme];

    it(`${theme}: body text pairs reach 4.5:1`, () => {
      const pairs: [keyof SemanticTokens, keyof SemanticTokens][] = [
        ["foreground", "background"],
        ["foreground", "card"],
        ["muted-foreground", "background"],
        ["muted-foreground", "card"],
        ["muted-foreground", "muted"],
        ["primary-foreground", "primary"],
        ["primary", "card"],
        ["ground-foreground", "ground"],
        ["ground-muted", "ground"],
        ["accent", "ground"],
        ["fail", "fail-soft"],
      ];
      for (const [fg, bg] of pairs) expect(contrast(t[fg], t[bg]), `${fg} on ${bg}`).toBeGreaterThanOrEqual(4.5);
    });

    it(`${theme}: every status colour reads on card, page and its own 5% tint (outline chip)`, () => {
      const keys = ["pass", "fail", "risk", "awaiting", "kicked-back", "untested", "info"] as const;
      for (const key of keys) {
        expect(contrast(t[key], t.card), `${key} on card`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(t[key], t.background), `${key} on background`).toBeGreaterThanOrEqual(4.5);
        expect(contrast(t[key], mix(t[key], t.card, 0.05)), `${key} on tint`).toBeGreaterThanOrEqual(4.5);
      }
    });

    it(`${theme}: solid status chips keep 4.5:1 for their label`, () => {
      const label = theme === "light" ? "#FFFFFF" : t.ground;
      for (const key of ["pass", "fail", "risk", "awaiting", "kicked-back", "untested"] as const) {
        expect(contrast(label, t[key]), key).toBeGreaterThanOrEqual(4.5);
      }
    });

    it(`${theme}: control borders reach 3:1 against their surface`, () => {
      expect(contrast(t.control, t.card)).toBeGreaterThanOrEqual(3);
      expect(contrast(t.control, t.background)).toBeGreaterThanOrEqual(3);
    });
  }

  it("every status has a colour token in both themes", () => {
    for (const status of statuses) {
      const key = status.replace("_", "-") as keyof SemanticTokens;
      expect(themes.light[key]).toMatch(/^#[0-9A-F]{6}$/i);
      expect(themes.dark[key]).toMatch(/^#[0-9A-F]{6}$/i);
    }
  });
});
