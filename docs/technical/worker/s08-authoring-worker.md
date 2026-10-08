---
title: S08 authoring worker
ticket: W-017
audience: technical
related: [W-001, W-018, W-027, P-018]
updated: 2026-10-07
---
# S08 authoring worker

Stage S08 turns the S06 plan and the S07 authoring tickets into committed tests. `pkg/lib/harness` runs a coding agent (OpenCode, Cursor CLI, Claude Code CLI or Forge's sandbox-agent) inside a sandbox session. `pkg/lib/stages/s08author` wraps that run with the checks and the git work around it: read `RESULT.json`, run the new tests, check integrity, register library candidates, commit on `qa/{ticketRef}/pass{N}`, push and open or update the pull request.

The harness is swappable. Everything the stage needs from it is the `ports.Harness` interface, so a project changes harness with one setting and nothing else moves.

## How it works

```mermaid
flowchart TD
  T[S07 authoring ticket + S06 plan, steps, skills, MEMORY] --> B[harness.BuildTask]
  B --> S[sandbox session at the base ref, write scope = project allow + skill outputPaths]
  S --> H[Harness.Run with a usage Meter]
  H -->|ErrNoResult| F1[fail no_result, cost still ledgered]
  H -->|policy denied| V
  H --> D[session.Diff, drop .qa-task, RESULT.json]
  D --> C[copy changed files into the worker's own checkout]
  C --> X[subset run in the sandbox]
  X --> I[integrity.Check on the checkout, post-hoc diff from git]
  I -->|allowlist or post_hoc_diff fails| V[revert, write_scope_violation, nothing pushed]
  I -->|other check fails| F2[revert, integrity_failed]
  I -->|test_fix: scope fails| R[revert the extra files, RISK]
  I -->|pass| G[branch, commit with trailers, push]
  R --> G
  G --> P[open or update the PR, comment the plan summary]
  P --> L[register library candidates]
```

For each authoring ticket the worker does this, in order:

1. **Scope.** The write scope is the project's `writeScope.allow` plus the selected skills' `outputPaths`; `deny` always wins. An empty scope fails with `no_write_scope`. The sandbox gets that scope plus the adapters' own files (`.qa-task/**`, `RESULT.json`, `.cursor/mcp.json`), so the OPA policy denies every other write at the tool boundary.
2. **Task.** `harness.BuildTask` renders the work order (below) and returns a `common.HarnessTask`. The explicit rules are in `Instructions`; everything the agent reads is under `Files`.
3. **Run.** The harness runs under a `harness.Meter` in the context and reports tokens and cost to it, also when it fails. The stage ledgers one `kind=model`, `model=qa-author`, `stage=S08` entry whatever the outcome, then maps the error: `ErrNoResult` to `no_result`, `ErrBadResult` to `bad_result`, a policy denial to a violation, anything else to `harness_failed`.
4. **Diff.** The session diff is taken and the harness's own files are removed from the file list and the patch.
5. **Checkout.** The worker clones the repository itself (`ports.Git`) and copies each changed file in. A path that leaves the repository, enters `.git` or passes through a symlink is a violation. Every overwritten or created file is remembered so a revert restores the checkout exactly.
6. **Subset.** Unless the change is already out of scope, the tests that were written run in the sandbox, one command per skill by runner (`go test ./dir/...`, `pytest files`, `npx vitest run files`, `npx jest files`, `npx playwright test files`; runners with no subset form add nothing). A failing subset does not fail the stage: it is recorded as a failed `subset_run` check, the outcome is RISK and the tests are still committed, because S09 classifies a failing test as product, environment or test defect.
7. **Integrity.** `integrity.Check` runs on the checkout with `BaseRef` set to the checked-out commit, so `post_hoc_diff` recomputes the change from git. It runs the pre-commit checks (every check except `mutation`); set `Config.Mutation` to add the mutation smoke. In `test_fix` mode the options carry `Mode=test_fix` and `ScopeFiles`.
8. **Decide.** A denied write, or a failed `allowlist` or `post_hoc_diff`, is `write_scope_violation`: every applied file is reverted and nothing is pushed. In `test_fix` mode a failure of `scope` alone reverts only the files outside the named scope, keeps the rest and ends RISK with reason `scope_violation_reverted`. A risk-severity failure (mutation) ends RISK. Any other failed check is `integrity_failed` with a full revert.
9. **Publish.** Standalone: create the branch on the SCM from the base branch (`Scm.CreateBranch`), branch locally, `git add`, commit with the trailers `Forge-Ticket: {ref}` and `Forge-QA-Pass: {N}`, push, then `Scm.OpenPR` titled `QA: {ref} pass {N}` and `UpsertPRComment` with the plan summary and the integrity table (marker `forge-qa:s08:{ref}`, so a rerun updates it). Forge: commit on the run branch, push, comment on the run's PR, open nothing. A second authoring ticket of the same run (`Continue`) adds its commit to the pass branch.
10. **Library.** After the push each new or amended test file is registered as a candidate (`origin=run`, `approval=candidate`) with provenance (run, ticket, steps revision, ACs). A registration error is logged; the tests are already pushed.

`diff.patch` goes to the run bundle (`BundleWriter.PutFile`) and the evidence store (`Evidence.Save`); `diffKey` is the evidence key. The stage output is `AuthoringResult`, which satisfies `schemas/stage-S08.json` and adds `outcome` (`pass`, `risk`, `fail`), `reason`, `detail`, `summary`, `branch`, `commit`, `prUrl`, `reverted` and `openQuestions`. Outcome `pass` and `risk` are stage status `ok`; `fail` is stage status `fail`.

### The task bundle

`BuildTask` puts these files in `HarnessTask.Files`, all under `.qa-task/`:

| File | Content |
|---|---|
| `TASK.md` | The ticket, the plan cases with their steps, and the rules |
| `skills/<key>/SKILL.md`, `templates/**`, `examples/**` | One folder per selected skill. An unselected skill is never present |
| `MEMORY.md` | Active entries of the sections the selected skills name in `memorySections` |
| `CONVENTIONS.md` | The repository's test conventions |
| `mcp.json` | The MCP servers the selected skills list in `mcpTools` (`playwright-mcp`, `openapi`, `serena`); an unknown name is an error |
| `RESULT.schema.json` | The shape of `RESULT.json` |

The rules tell the agent to write only under the allowed paths, to name tests after their criterion (`Test<Area>_AC<n>_<slug>`), to add `@ac` and `@area` annotations, never to skip, disable or delete a test, to run the subset, and to write `RESULT.json` `{summary, filesChanged[], testsAdded[], testsAmended[], openQuestions[]}`. In `test_fix` mode they also name the instruction and the only files that may change.

### Adapters

| Kind | What it does |
|---|---|
| `opencode-local` | Stages `.qa-task/opencode.json` (the proxy as an OpenAI-compatible provider, MCP servers, edit and bash allowed) and runs `opencode run --model qa-proxy/qa-author --format json --file .qa-task/TASK.md ...` |
| `cursor-cli` | Stages `.cursor/mcp.json` and runs `cursor-agent -p ... --output-format json --force --approve-mcps --model qa-author` |
| `claude-code-cli` | Stages `.qa-task/claude-settings.json` (proxy base URL, key helper printing a placeholder) and runs `claude -p ... --output-format json --permission-mode acceptEdits --mcp-config .qa-task/mcp.json --settings ...` |
| `forge` | Stages the bundle and calls `AgentClient.RunAgent` (Forge's sandbox-agent with its OpenCode harness, F-001) |
| `fake` | Writes scripted files through the session, reports scripted usage, writes or withholds `RESULT.json`; a write the policy denies is skipped and returned at the end as a `DeniedWritesError` |

Every adapter returns the parsed `RESULT.json`. The CLI adapters read token and cost usage from the JSON the CLI prints (`usage.input_tokens`, `usage.output_tokens`, `total_cost_usd` and close variants).

**Credentials.** No adapter passes a provider API key. The agent gets `QA_MODEL_PROXY_URL`, `ANTHROPIC_BASE_URL` and `OPENAI_BASE_URL` pointing at the model proxy inside the sandbox; the proxy injects the credential and ledgers each call. The sandbox refuses key-like environment variables, so the placeholder `qa-model-proxy` lives in the CLIs' config files. `harness.New` also refuses any `Options.Env` name that looks like a credential.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `harness.Harness` (= `ports.Harness`) | `Run(ctx, session, task) (HarnessResult, error)` |
| Go | `harness.New(kind, Options)` | `opencode-local`, `cursor-cli`, `claude-code-cli`, `forge`, `fake` |
| Go | `harness.BuildTask(TaskInput)` | Task assembly; `harness.MCPConfig(names)` renders `mcp.json` |
| Go | `harness.ReadResult`, `ParseResult` | `ErrNoResult` when the file is missing, `ErrBadResult` when it is invalid |
| Go | `harness.WithMeter`, `harness.Report` | Usage reporting from adapter to stage |
| Go | `s08author.NewWorker(Deps, Config)`, `Worker.Author(ctx, Input)` | One authoring ticket; returns an error only when it cannot work at all |
| Go | `s08author.NewStage(worker, StageOptions)` | The `pipeline.Stage` for S08; reads S06 and S07 outputs |
| Go | `s08author.SubsetCommands(skills, tests)` | The subset command per skill |
| Go | `s08author.FSSkills` | `SkillSource` over a `<key>/SKILL.md` folder tree |

`Worker` uses `ports.Sandbox`, `ports.Harness`, `ports.Git`, `ports.Scm` and, when set, `ports.Library`, `ports.LedgerSink`, `ports.Evidence` and `ports.BundleWriter`. It calls `integrity.Check` and `library.Fingerprint` directly: S08 needs the package's own options (mode, scope files, base ref) that `ports.Integrity` cannot carry, and the library fingerprint must equal the one W-027 computes.

## Data

No tables and no migration. The checkout lives under `Config.WorkDir` for the length of the stage and is removed by `Worker.Cleanup`. The only stored artifacts are `diff.patch` and the stage output.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `harness.Options.ProxyURL` | none, required by the CLI adapters; also exported to the sandbox as `QA_MODEL_PROXY_URL` | composition root | no |
| Harness kind passed to `harness.New` | none: the composition root picks `opencode-local` standalone and `forge` under Forge | composition root | no |
| `Config.TimeoutMin` (sandbox limit) | 30 | code default | no |
| `Config.SubsetTimeoutSec` | 900 | code default | no |
| `Config.Thresholds` (assertion density, mutation) | integrity defaults | project `thresholds.yaml` | no |

The ticket adds no key to `CONFIG-KEYS.md`: the harness kind and the proxy URL are constructor arguments, and the process wiring that reads them from the environment belongs to the worker's composition root.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| Harness exits without `RESULT.json` | Stage fails, cost ledgered | reason `no_result` |
| `RESULT.json` is not valid | Stage fails, cost ledgered | reason `bad_result` |
| Agent process exits non-zero or errors | Stage fails, cost ledgered | reason `harness_failed` with the stderr tail |
| A write outside the scope (denied at the tool boundary, or found by the post-hoc diff) | Everything is reverted, no branch, no push, no PR | reason `write_scope_violation`; integrity shows `tool_boundary`, `allowlist` or `post_hoc_diff` failed |
| `test_fix` changes a file outside the instruction's scope | The file is reverted, the rest is committed | outcome RISK, reason `scope_violation_reverted`, `scope` check failed naming the file |
| Another integrity check fails (deleted or skipped test, thin assertions, snapshot update) | Full revert, nothing pushed | reason `integrity_failed` and the failed check names |
| The new tests fail in the sandbox | Committed anyway, outcome RISK | `subset_run` check failed, reason `subset_failed` |
| The harness changed nothing | Stage fails | reason `no_changes` |
| Push or PR call fails | Stage fails; the commit sha is kept | reason `push_failed`, `commit_failed` or `pr_failed` |
| Library registration fails | Logged, stage unaffected | log line `s08_register_failed` |
| Sandbox cannot start, git clone fails or the context is cancelled | `Author` returns an error; the runner retries or fails the stage | the error |

## Observability

Log lines carry `service`, `module=s08author`, `run_id`, `project_id` and `ticket_ref`. They name paths, counts and reasons; prompt text, completion text and artifact bytes are never logged, and the agent's stderr is cut to its last 400 characters. Counter `forgeqa_integrity_failures_total{check}` counts each failed integrity entry. Cost lands in the ledger as a `kind=model` entry per authoring ticket and in the stage row's cost.

## Run and test locally

```bash
go test ./pkg/lib/harness/... ./pkg/lib/stages/s08author/...
```

The stage tests are end to end over real parts: the host sandbox, a real bare git repository built from `fixtures/qa/go-service`, the real `integrity.Check` and a real `go test` in the sandbox. Only the harness (`harness.Fake`), the SCM, the library, the ledger and the bundle are fakes. The tests need `git` and `go` on `PATH`.
