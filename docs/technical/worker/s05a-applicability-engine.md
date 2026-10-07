---
title: S05a applicability engine
ticket: W-011
audience: technical
related: [P-018, P-003, W-010]
updated: 2026-10-06
---
# S05a applicability engine

`pkg/lib/applicability` decides, for one run, which kinds of test apply and writes down why. It is the answer to acceptance query Q8: a logger-service change never loads a browser or a SIP stack, and a UI change never fuzzes an API it does not touch. Nothing is mandatory except what the rules say. Voice is strictly opt-in.

The package is pure. It reads no file, opens no connection and keeps no state between calls. It implements the `ports.Applicability` port, so a stage calls it through `ports.Deps` and tests with the same contract the fake satisfies. W-010 calls it at the end of S05, before S06.

## How it works

```mermaid
flowchart TD
  in[Input: ImpactSet, Ticket, ProjectConfig, AreaTags, RepoFacts, Policy, Overrides] --> kind{for each of the 16 kinds}
  kind --> pd{project default}
  pd -->|never| never[not applicable, source project_default]
  pd -->|always| always[applicable, source project_default]
  pd -->|auto| rule[rule table]
  rule -->|yes or no| ruled[source rule]
  rule -->|maybe| planner{qa-planner confirms?}
  planner -->|yes or no| modeled[source model]
  planner -->|no planner or error| ruled
  never --> human{human override?}
  always --> human
  ruled --> human
  modeled --> human
  human -->|yes| overridden[source human, actor recorded]
  human -->|no| out[Decision]
  overridden --> out
```

Precedence, weakest to strongest: rules, model tie-break, project default over both, human override over everything. A project default of `never` beats every rule and the planner. Only a person can turn the kind back on, and the decision then records the actor.

`Evaluate` returns one `Decision` per `common.TestKind`, always in declaration order: unit, integration, api, contract, ui, visual, a11y, perf, security, ai, observability, voice, data, cli, custom, manual. Every decision has a reason, a source and `overridable: true`.

## Rules

| Kind | Applies when |
|---|---|
| unit, integration | always (not applicable only when the project default is `never`) |
| api | the impact set has API operations, or an OpenAPI document is present, or the ticket layer is backend and the service has HTTP integrations |
| contract | an OpenAPI document is present and the API change is breaking (an operation marked `breaking`, or `technicalDetails.apiContract` starting with "breaking") or consumer tests exist |
| ui | the impact set has UI routes, or the ticket layer is `ui` or `full_stack` |
| visual | ui applies and a visual baseline is configured (repo facts or `userInterface.visualBaseline`) |
| a11y | ui applies |
| perf | an NFR has a number and a unit (ms, s, rps, qps, tps, req/s, MB/s and similar), or an acceptance criterion mentions load, latency or throughput |
| security | an impacted integration is auth or payment, or an acceptance criterion mentions security, authentication, authorization, injection, XSS, CSRF or encryption |
| ai | the repository has `evals/`, or an acceptance criterion mentions a model or prompt ("data model" and similar do not count) |
| observability | an acceptance criterion mentions logs, metrics, alerts or dashboards, or the service kind is logger, collector or pipeline, or the ticket has log events or metrics |
| voice | see below |
| data | the impact set has schema entities, or `technicalDetails.dataMigration` is not none |
| cli | the impact set reaches a `cmd/*` main package that defines flags |
| custom | verifier manifests exist |
| manual | the test steps include a manual step |

`visual` and `a11y` read the `ui` decision after the project default and before the model and human steps. A project that sets `ui: never` therefore also keeps visual and a11y out; a human enabling `ui` does not silently enable them.

Proposed and declined acceptance criteria do not count, as at the S01 gate.

### Voice

Voice applies only when one of these is true, and for no other reason:

1. The impact set has a voice surface. The reason names the surface and the `voice.paths` entry that covers it.
2. An area applied by S03 is in `voice.areaLabels`. A proposed area does not count.
3. An area of the ticket is flagged voice (`RepoFacts.AreaVoice`).
4. The ticket text explicitly asks for voice or end-to-end call validation ("validate end-to-end with a real call", "voice e2e", "two-way voice") and the `qa-planner` model confirms. The decision source is `model` and the reason quotes the phrase. Without a planner, with a planner error, or when the planner says no, voice stays off and the reason says the ticket asked and why it was not enough. A request that a clause negates ("no real call is needed") is never raised.
5. A human override, or a project default of `always`.

Otherwise the reason is exactly `no voice surfaces, no voice area, not requested`.

## Interfaces

```go
engine := applicability.New(
    applicability.WithPlanner(applicability.NewModelPlanner(models)), // optional
    applicability.WithContext(extrasForRun),                          // for Decide
)

// Full input, richest result.
decisions, err := engine.Evaluate(ctx, applicability.Input{ /* ... */ })

// ports.Applicability: shared contract, project_default reported as rule.
shared, err := engine.Decide(ctx, run, impact, ticket, cfg)
```

| Piece | Purpose |
|---|---|
| `Input` | run, impact set, ticket, project config, area tags, `RepoFacts`, `Policy`, human `Overrides` |
| `RepoFacts` | facts the impact set does not carry: OpenAPI present, consumer tests, HTTP integrations, visual baseline, `evals/`, verifier manifests, manual steps, service kind, CLI packages with flags, area voice flag. The caller reads them from the code index |
| `Policy` | project default per kind: `auto` (default), `always` or `never`. JSON: `{"voice":"never"}` |
| `Override` | a human decision with a required actor, recorded before S06. The last override of a kind wins |
| `Planner` | confirms a `maybe`. `NewModelPlanner` asks the `qa-planner` logical model through `ports.Models`; the prompt holds the kind, the quoted phrase and the ticket title only |
| `ContextFunc` | supplies area tags, repo facts, policy and overrides to `Decide`, whose signature has no room for them |
| `PlanLines` | plan text, one line per kind, for example `Voice E2E: not applicable — no voice surfaces, no voice area, not requested` |
| `Rows`, `BundleJSON`, `PutBundle` | `qa_applicability` rows and the `05-applicability.json` body |

## Data

Rows map to `qa_applicability` (`run_id`, `kind`, `applicable`, `reason`, `source`, `actor`, unique on `(run_id, kind)`). `Rows` builds them; the insert is W-010's wiring because this package holds no database code. `PutBundle` writes `05-applicability.json`, a JSON array of decisions that each validate against `schemas/applicability.json`, through `ports.BundleWriter`.

`common.DecisionSource` and the schema allow `rule`, `model` and `human`. A project-default decision has the package's own source `project_default` in `Decision`, and becomes `rule` with a reason that starts `project default:` in `Decide`, `Rows` and the bundle file.

## Config keys

The project default is `applicability.<kind>: auto|always|never`. `ProjectConfig` does not carry it yet, so the caller builds the `Policy`. `security.always` is `Policy[security] = always`. `voice.paths` and `voice.areaLabels` are read from `ProjectConfig.Voice`.

## Failure modes

| Failure | Result |
|---|---|
| Planner unavailable or its answer is not valid JSON | voice stays off; the reason says the planner was unavailable; the run goes on |
| Context cancelled while the planner runs | `Evaluate` returns the context error |
| Override with an unknown kind or no actor | `ErrInvalidOverride`; nothing is returned |
| `ContextFunc` fails | `Decide` returns the error, wrapped with the run id |
| Policy JSON with an unknown kind or mode | `UnmarshalJSON` error naming the value |

## Observability

The package logs nothing. The decision reasons are the audit trail: they are persisted in `qa_applicability`, shown in the plan text and written to the bundle. Planner calls are ledgered by `ports.Models` against the run budget.

## How to run it

```bash
go test ./pkg/lib/applicability/...
```

The suite has a table of more than 25 fixtures that covers every kind's rules, precedence, and the Q8 guarantee (the logger fixture plans no `playwright-ui` or `twoway-voice-e2e` case), and runs `portstest.ApplicabilitySuite` against the engine.
