---
title: Integrity checks
ticket: W-018
audience: technical
related: [P-018]
updated: 2026-10-06
---
# Integrity checks

`pkg/lib/integrity` decides, with no model involved, whether the tests an agent wrote stayed inside the project's write scope and were not weakened to go green. Stage S08 (author tests) runs it after the worker writes files. The `forge-qa integrity` command and the git `pre-commit` hook call the same code. Its report becomes `Verdict.integrity[]` in S10.

It is the second and third layer of the write-scope defence. The first layer is the OPA policy at the sandbox tool boundary. Integrity never trusts the first layer: it recomputes the diff from git and judges it again.

## How it works

```mermaid
flowchart TD
  W[worker writes files in the sandbox] --> P[OPA denies out-of-scope writes at the tool boundary]
  P --> L[(session log: denied writes)]
  W --> C[Check: diff, workspace, options]
  C --> A[allowlist]
  C --> R[test_removed]
  C --> D[assertion_density]
  C --> S[snapshots]
  C --> X[anti_patterns]
  C --> O[scope]
  C --> M[mutation]
  C --> H[post_hoc_diff: diff recomputed from git]
  L -->|denied_writes| REP[Report]
  A & R & D & S & X & O & M & H --> REP
  REP --> V[Verdict.integrity]
  REP -->|any check failed| REV[revert the authored change, RISK or FAIL]
```

`Check(ctx, workspace, diff, opts)` runs the checks in this order and returns a `Report`. The report has one entry per check (`name`, `passed`, `details[]`, and `severity` when it failed) and `denied_writes[]`. `Report.Passed` is true only when every selected check passed.

The package fails closed. A file that cannot be read, a base ref that is missing, a mutation tool that crashes or times out, an unknown option: each is a failed check with the reason in `details`, never a pass. `Check` itself returns an `error` only for a cancelled context or invalid options (empty workspace, unknown check name).

| Check | Fails when | Severity |
|---|---|---|
| `allowlist` | A changed path, or the old path of a rename, resolves outside `writeScope.allow` plus the selected skills' `outputPaths`, matches `writeScope.deny`, sits inside `.git`, contains `..`, or is absolute. The realpath is judged, so a symlink in the scope that points out is outside, and one outside that points in is inside. | fail |
| `test_removed` | A test or group was deleted, renamed, skipped, or focused. See the kinds below. An `Amendment` with a reason excuses a finding; one without a reason does not. | fail |
| `assertion_density` | A new or changed test has no assertion, or fewer than one assertion per `thresholds.assertionDensityLines` (12) body lines. | fail |
| `snapshots` | A stored baseline (`__snapshots__/`, `*.snap`, `*-snapshots/`, `*.golden`) was modified, deleted or renamed; an added line carries an update flag (`--update-snapshots`, `-u` after a test runner, `UPDATE_SNAPSHOTS`); an added test line calls `toMatchSnapshot` or `toMatchInlineSnapshot`. Allowed when the case kind is `visual` and the approval is recorded. | fail |
| `anti_patterns` | An added test line waits for a fixed time longer than 5 s. Over 2 s (`waitForTimeout`, Go `time.Sleep`) and every bare `sleep(` is a warning in `details` and still passes. | fail above 5 s |
| `scope` | `test_fix` mode only: a changed file is outside the scope, or a test other than `OnlyTests` changed. Other modes report "not applicable". | fail |
| `mutation` | The smoke run kills fewer than `thresholds.mutationScore` percent (60) of at most `mutationSample` (20) mutants, produces none, errors, exceeds `mutationMinutesCap` (10) minutes, or no runner or production file is available for a changed test. | risk |
| `post_hoc_diff` | The diff recomputed from git (`BaseRef`..`HeadRef` or working tree, or the index with `Staged`) leaves the write scope, or names a path the supplied diff omits. Needs `BaseRef` or `Staged`. | fail |

**Test removal kinds.** `deleted` (gone from the file, unless an identical test with the same name now sits in another changed file), `renamed` (same body under another name), `skipped` (more skip markers than before; for a brand-new test only an unconditional skip counts, so `if testing.Short() { t.Skip() }` on arrival is fine), `focused` (`.only`, `fit`, `fdescribe`). Skip markers per language: `t.Skip/Skipf/SkipNow` (Go), `.skip`, `.todo`, `.fixme`, `x`-prefixed `xit`/`xdescribe`/`xtest`, `this.skip()` (TypeScript and JavaScript), `@pytest.mark.skip`, `@unittest.skip`, `pytest.skip()`, `self.skipTest()` (Python), `@Disabled`, `@Ignore` (Java).

**Assertions.** Counted per test body, after comments and string literals are blanked: Go `assert.X(`, `require.X(`, `assertX(`, `requireX(`, `t.Error/Errorf/Fatal/Fatalf/Fail/FailNow`; TypeScript and JavaScript `expect(`, `expect.soft(`, `assert(`, `assert.x(`, `expectX(`, `assertX(`, `.should`; Python `assert` statements, `self.assert*(`, `pytest.raises/warns`, `assert_*(`; Java `Assertions.x(`, `Assert.x(`, `assertX(`, the `assert` keyword, `verify(`. Density is assertions divided by non-blank, non-comment body lines. A helper whose name starts with `assert` or `expect` counts as one assertion: the check cannot see inside it.

**Languages.** Go, TypeScript and JavaScript, Python, Java. The scanners in `langs.go` blank comments and strings (`mask.go`) and then read tests with bracket and indent matching. They are an internal seam (`parseTests`); a tree-sitter backend can replace them without touching the checks.

## Interfaces

| Kind | Name | Notes |
|---|---|---|
| Go | `integrity.Check(ctx, workspace, diff, opts) (Report, error)` | The full report. `opts.Checks` selects a subset; empty runs all eight. |
| Port | `integrity.Checker` (`ports.Integrity`) | `NewChecker(defaults)` fixes thresholds, base ref and mutation runner; the port call supplies the write scope. Details are joined with `; `, and a failed mutation check starts with `risk: `. |
| Go | `integrity.DiffFromGit(ctx, workspace, base, head, staged)` | Rename-aware diff from git, used by `post_hoc_diff` and by callers that need a diff. |
| Go | `integrity.MutationRunner`, `integrity.ExecRunner` | The seam to the mutation tools. |
| Go | `integrity.PreCommitChecks()` | Every check except `mutation`. |
| CLI | `forge-qa integrity --staged` | Subcommand owned by I-001; it calls `Check` with `Staged` and `PreCommitChecks()`. |
| Hook | `scripts/hooks/pre-commit` | Runs `forge-qa integrity --staged` from the repository root. `FORGE_QA_BIN` overrides the binary. A missing binary blocks the commit. |

Install the hook in the repository under test with `cp scripts/hooks/pre-commit .git/hooks/pre-commit`, or `git config core.hooksPath scripts/hooks`.

**Options.** `WriteScope` and `OnlyTests` come from the port options. The rest is `integrity.Options`: `SkillOutputPaths`, `Thresholds`, `Mode` (`test_fix`), `ScopeFiles`, `Amend`, `CaseKind` with `SnapshotApproval`, `BaseRef`, `HeadRef`, `Staged`, `Mutation`, `MutationTargets`, `SessionLog`, `Checks`, and `Files` (a `FileSource` for tests; by default git `show` for the previous version and the workspace or index for the new one).

**Mutation.** The mutation tools (gremlins for Go, Stryker for TypeScript and JavaScript, mutmut for Python) live in the `images/skill-*` images, not in the worker image. `ExecRunner` runs the command configured for the tool inside the workspace, passes `FORGE_QA_MUTATION_FILES` (one path per line), `FORGE_QA_MUTATION_MAX` and `FORGE_QA_MUTATION_TOOL`, and reads a last output line `{"killed":N,"total":M}`. The skill image wraps its tool to print that line. The child process group is killed when the cap ends. Production files come from `MutationTargets`, else the file beside each changed test (`a_test.go` to `a.go`, `a.test.ts` to `a.ts`, `test_a.py` or `a_test.py` to `a.py`). Java has no listed tool, so its tests report "not applicable".

**Denied writes.** With `SessionLog` set, every line that is JSON with `"decision":"deny"` and `"action":"write"` is listed in `denied_writes[]` (`path`, `tool`, `reason`). A denied write does not fail the check: the sandbox already stopped it. Prompt and completion bodies in the log are never decoded.

## Data

No tables and no migration. The report is the JSON shape above and is stored inside the S08 `AuthoringResult.integrity[]` and the S10 `Verdict.integrity[]`. `common.IntegrityCheck` carries `check`, `passed` and one `details` string; `Report.Common()` fills it.

## Configuration

| Key | Default | Scope | Secret |
|---|---|---|---|
| `thresholds.assertionDensityLines` | 12 | project | no |
| `thresholds.mutationScore` | 60 | project | no |
| `thresholds.mutationMinutesCap` | 10 | project | no |
| Mutation sample (`Thresholds.MutationSample`) | 20 | code default | no |
| Sleep limits | warn above 2 s, fail above 5 s | code constants | no |

The keys already exist in `CONFIG-KEYS.md`; this ticket adds none.

## Failure modes

| What fails | What the system does | What the operator sees |
|---|---|---|
| A changed file cannot be read, or the previous version is not in git | The check that needs it fails | `cannot read <path>` or `cannot read the previous version of <path>` |
| No `BaseRef` and not staged | `post_hoc_diff` fails | `a base ref is required to recompute the diff from git` |
| Workspace is not a git repository | `post_hoc_diff` fails; with the default file source the other checks fail on unreadable previous versions | `cannot recompute the diff from git: ...` |
| Mutation runner missing, crashing, over the cap, or no mutants | `mutation` fails with severity `risk` | The reason in `details` |
| Session log missing | The report still returns; `allowlist` gets a warning | `warning: session log not read: ...` |
| `forge-qa` missing when the hook runs | The commit is blocked | `integrity check unavailable: 'forge-qa' not found` |
| A diff names more than the supplied file list | The patch's files are added to the list | The extra file is judged like any other |

## Observability

The package logs nothing and holds no secrets. Details name paths and test names only; an added line that matches a snapshot flag is reported by the flag, never by the line. The caller (S08) owns the metric `forgeqa_integrity_failures_total{check}` and puts the report on the run bundle.

## Run and test locally

```bash
go test ./pkg/lib/integrity/...
go test -tags integration ./pkg/lib/integrity/...
```

The `integration` tag adds the tests that need `git` and `sh`: all eight checks over a real repository, the post-hoc check against a sandbox diff that omits a file, committed symlinks, and the pre-commit hook driven through `git commit` with a small stand-in for `forge-qa` (`testdata/forgeqa-shim`).
