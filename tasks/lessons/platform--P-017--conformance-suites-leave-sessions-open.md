---
area: platform
ticket: P-017
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Close every session a portstest suite opens when the implementation holds real resources

**Pattern.** `portstest.SandboxSuite` starts a session per case and only one case closes it. Run against the docker sandbox it left five running containers, five proxies and five networks per run; killed test runs left more. A pile of stale networks then made the next runs flaky.

**Rule.** When a conformance suite runs against an implementation that owns containers, processes or directories, wrap the port in a test helper that registers `t.Cleanup(session.Close)` for every `Start`. After an integration run, assert nothing is left: `docker ps -a --filter label=...`, `docker network ls`, temp dirs.

**Check.** `docker ps -aq --filter label=forge-qa.role | wc -l` and `docker network ls | grep -c qa-sandbox` print 0 after `go test -tags integration ./pkg/lib/sandbox/...`.
