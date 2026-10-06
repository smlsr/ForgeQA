---
area: console
ticket: U-017
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# Generated list schemas drop `nextCursor`, and an SSE event can arrive before the first fetch
**Pattern.** The orval list schemas name only `items` (`zod.object({ items })`), and Zod strips keys a schema does not name, so a page parsed with them lost `nextCursor` and `useInfiniteQuery` could never ask for page two. Separately, a run event that arrived while the stage list was still loading was applied to nothing and the update was lost.
**Rule.** Parse every list answer with `withCursor(schema)` from `apps/web/console/src/api/dashboard.ts`. An event handler that patches a cache in place first checks that the query has data and is not fetching; otherwise it invalidates the key once.
**Check.** A test that serves `{ items, nextCursor: "c2" }` and fetches the next page with `cursor=c2`; a test that sends the event before the query has resolved and expects one refetch.
