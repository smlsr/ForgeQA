import axe from "axe-core";

/**
 * Base UI (rc.0) places unnamed, clipped, focusable sentinel spans around every modal and popup to
 * hand focus back when Tab leaves it. axe reports them as unnamed buttons. They are library internals
 * outside our control, so they are the one thing excluded; any other node still fails the audit.
 */
export const BASE_UI_FOCUS_GUARD = "[data-base-ui-focus-guard]";

export interface AxeFinding {
  id: string;
  impact: string;
  help: string;
  targets: string[];
}

/**
 * Runs axe-core over `root` and returns the serious and critical violations.
 * jsdom has no layout, so colour contrast is not computable here; tests/visual/a11y.spec.ts runs the
 * same rules in Chromium, where contrast is checked in both themes.
 */
export async function seriousViolations(root: Element = document.body): Promise<AxeFinding[]> {
  const results = await axe.run({ include: [root], exclude: [[BASE_UI_FOCUS_GUARD]] }, {
    resultTypes: ["violations"],
    rules: { "color-contrast": { enabled: false } },
  });
  return results.violations
    .filter((violation) => violation.impact === "serious" || violation.impact === "critical")
    .map((violation) => ({
      id: violation.id,
      impact: violation.impact ?? "",
      help: violation.help,
      targets: violation.nodes.map((node) => node.target.join(" ")),
    }));
}
