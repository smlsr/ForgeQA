---
area: platform
ticket: P-013
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-07
---
# Bus event data cannot carry a `tokensIn` or `tokensOut` key

**Pattern.** A ledger or cost event naturally wants token counts, but `pkg/lib/bus` refuses any data key matching `authorization|secret|token|prompt|completion|bytes` (case-insensitive), so `tokensIn` makes `Publish` fail with `ErrForbiddenKey`.

**Rule.** Put only ids, kinds and money (`costUsdMicros`) on the bus; token counts live in the ledger row. Do not rename the key to dodge the regex (`tokensIn` to `tin`): it exists so prompts and credentials never travel.

**Check.** `bus.NewFakeBus(...).Publish` with your payload in a unit test: it returns the same refusal the Dapr publisher would.
