---
area: console
ticket: U-010
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# A test that expects "Coming soon" for a real route fails the ticket that builds that route

**Pattern.** U-001 asserts `Coming soon · /qa/voice` in `src/app/coming-soon.test.tsx` and in `e2e/smoke.spec.ts` to prove that an unbuilt route still renders inside the shell. `/qa/voice` is the first route a page ticket (U-010) builds, so adding the page turned both assertions red, and neither file is in the page ticket's locks.

**Rule.** A shell test that needs an unbuilt route must use a path no page ticket owns (`/qa/does-not-exist`), never a route listed in `FORGEQA/ui/screens/screens.json`. A page ticket that lands a route lists the placeholder assertions for that route as lock escapes in its PLAN.md instead of editing them silently.

**Check.** `grep -rn "Coming soon · /qa/" apps/web/console` lists only paths that have no route file under `src/routes/`.
