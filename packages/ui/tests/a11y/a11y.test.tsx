import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { createCatalog } from "../../src/fixtures/catalog";
import { seriousViolations } from "../axe";

const never = () => new Promise<never>(() => undefined);
const catalog = createCatalog({ monacoLoader: never });
const themes = ["light", "dark"] as const;

describe("AC-1 every primitive and pattern has zero serious or critical axe violations", () => {
  for (const entry of catalog) {
    for (const theme of themes) {
      it(`AC-1 ${entry.title} (${entry.kind}) renders its fixture in the ${theme} theme without violations`, async () => {
        render(<div className={theme === "dark" ? "dark" : undefined}>{entry.render()}</div>);
        expect(await seriousViolations()).toEqual([]);
      });

      const { renderOpen, opened } = entry;
      if (renderOpen && opened) {
        it(`AC-1 ${entry.title} (${entry.kind}) with its popup open in the ${theme} theme has no violations`, async () => {
          render(<div className={theme === "dark" ? "dark" : undefined}>{renderOpen()}</div>);
          if ("role" in opened) await screen.findByRole(opened.role, {}, { timeout: 3000 });
          else await screen.findByText(opened.text, {}, { timeout: 3000 });
          expect(await seriousViolations()).toEqual([]);
        });
      }
    }
  }
});
