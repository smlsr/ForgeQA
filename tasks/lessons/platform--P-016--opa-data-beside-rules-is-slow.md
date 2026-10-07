---
area: platform
ticket: P-016
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Keep OPA base data out of the package that holds the rules, and dispatch by kind

**Pattern.** `data.json` loaded under `data.forge.qa` next to the rules of package `forge.qa` made every `data.forge.qa.<list>` read walk the virtual tree, and evaluating the write, exec and network rules for every input cost about 4000 allocations (over 1 ms under load).

**Rule.** Put base lists under a separate path (`data.forge.qa_data`), give `decision` one branch per input kind so only that kind's rules run, and look names up in objects (`data.x[name]`) instead of scanning arrays or running `glob.match` per entry. Measure with `go test -bench` and allocs/op, not wall time, on a shared runner.

**Check.** `go test ./pkg/lib/policy/ -run NFR1 -v` prints the p95; the benchmark allocs per decision should stay below about 2000.
