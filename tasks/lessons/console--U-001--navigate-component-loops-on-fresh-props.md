---
area: console
ticket: U-001
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# A TanStack Router `<Navigate>` inside a layout re-fires on every render and can loop forever

**Pattern.** The `/qa` layout rendered `<Navigate to="/qa/login" search={{ redirect: location.href }} />` once the session was signed out. `Navigate` runs its navigation whenever its props object changes, and the layout re-rendered with the new location, so each render built a longer `redirect` value that held the previous one. Vitest workers ran out of memory (4 GB heap) inside a regexp over the growing string, with no error message.

**Rule.** In a layout that reacts to session state, navigate from `useEffect` with primitive dependencies (`router.navigate(...)` keyed on the signed-out flag) and read the return target once (`useState(() => router.state.location.href)`). Never put `location.href` into the props of a component that is still mounted while the location changes.

**Check.** The sign-out test (`src/app/login.test.tsx`, "signing out returns to the login route…") and the 401 test (`src/app/states.test.tsx`, AC-2) finish in under a second; run them with `NODE_OPTIONS=--max-old-space-size=500` to turn a loop into a fast failure.
