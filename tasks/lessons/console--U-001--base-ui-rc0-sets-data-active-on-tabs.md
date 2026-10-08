---
area: console
ticket: U-001
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# The vendored Tabs style `data-[selected]`, but Base UI 1.0.0-rc.0 marks the active tab `data-active`

**Pattern.** `packages/ui/src/primitives/tabs.tsx` styles the active tab with `data-[selected]:…`. The pinned Base UI release sets `data-active` and `aria-selected="true"`, so the active tab had no visible mark on the sign-in page. The gallery tests did not notice because they check roles, not the selected style.

**Rule.** Style Base UI state with the ARIA attribute (`aria-selected:`) or check the data attribute in the browser before relying on it. A fix in `packages/ui` belongs to the owner of U-015; until then a screen passes `aria-selected:` classes to `TabsTrigger` (done in `src/app/login.tsx`).

**Check.** Open the screen, read `outerHTML` of the active tab, and screenshot it: the active tab must differ from the others without relying on colour alone.
