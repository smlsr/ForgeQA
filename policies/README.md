# policies

`qa.rego` is the sandbox policy of FORGE-QA: the first of the three enforcement layers (policy at the tool boundary, then the integrity check, then review). It runs inside `pkg/lib/policy` with embedded OPA, and the same file is appended to F-181 inside Forge. `data.json` holds the base lists, `qa_test.rego` the rule tests, `embed.go` embeds the two runtime files for Go.

```bash
opa check --strict policies/
opa test policies/ -v        # 57 cases; make check runs this as rego-test
go test ./pkg/lib/policy/... # the Go wrapper, plus the same rego suite in process
```

## Input

| Field | Meaning |
|---|---|
| `kind` | `write`, `exec`, `network` or `delete`. Anything else is denied (`unknown_kind`). |
| `realpath` | Repository-relative real path (the caller resolves symlinks with `fsx.RealPath`). `path` is used only when `realpath` is empty. A path that is still absolute or starts with `..` is outside the repository. |
| `argv`, `command` | Program and arguments. `argv` wins; without it `command` is split on whitespace. Shell metacharacters (`; & \| < > $` backtick, newline, parentheses) in `command` are denied. |
| `host` | Host or `host:port` for `network`. |
| `scope` | The merged overlay for this run (below). `pkg/lib/policy` builds it; a missing scope denies every write, exec extension and network call. |

## Output

`data.forge.qa.decision` is `{"allow": bool, "reasons": [string]}`. A denial lists stable reason codes first, then detail lines (`realpath: …`, `command: …`, `host: …`). An allow lists what allowed it (`write_scope_allow: <glob>`, `command_allowed: <program>`, `host_allowed: <entry>`). Nothing is allowed unless a rule says so.

| Reason | Meaning |
|---|---|
| `outside_write_scope` | The real path matches no allow glob, or is outside the repository. |
| `write_scope_denied` | The real path matches a deny glob; deny always wins. |
| `git_dir_is_read_only` | Any path segment is `.git`. |
| `ci_config_protected` | `.github/`, `.circleci/`, `.buildkite/`, or a CI file such as `bitbucket-pipelines.yml`, unless `scope.ci_config_allow` names it. |
| `lockfile_protected` | A lockfile (`pnpm-lock.yaml`, `go.sum`, …) unless a selected skill's `outputPaths` names it. |
| `delete_of_test_file` | Deleting a test file; never allowed. |
| `command_not_allowed` | The program is not in `base_commands` or `scope.commands`. |
| `git_push_forbidden` | `git push` outside the harness commit step. |
| `git_subcommand_forbidden` | A git subcommand outside `git_readonly_subcommands`. |
| `rm_rf_outside_sandbox`, `rm_outside_sandbox`, `rm_needs_target` | `rm` may only touch `/tmp/qa-*`. |
| `shell_syntax_forbidden` | Chaining or redirection in `command`. |
| `host_not_allowed`, `missing_host` | Network host not in `scope.hosts`. |
| `missing_path`, `missing_command`, `unknown_kind` | Malformed input. |
| `policy_error` | Never produced by the rego; the Go engine returns it when evaluation fails. |

## Overlay format

The rego never reads qa.yaml or skill manifests. `pkg/lib/policy` merges them into `input.scope` for each evaluation:

| `scope` key | Built from |
|---|---|
| `allow` | `writeScope.allow` of qa.yaml plus `outputPaths` (all languages) of the skills named in `run.skillKeys` |
| `deny` | `writeScope.deny` of qa.yaml |
| `declared` | `outputPaths` of the selected skills; lets those skills write the lockfiles they name |
| `ci_config_allow` | `Overlay.CIConfigAllow` |
| `commands` | `Overlay.Commands`, plus each selected skill's `execution.command` program and `requires.tools` |
| `hosts` | `sandbox.egressAllow` of qa.yaml plus `requires.network` of the selected skills. Entries are globs split on `.` (`*.example.com`); an entry without a port matches any port. |
| `harness_commit` | `true` only for a context marked with `policy.WithHarnessCommit` |

Extend the base lists by editing `data.json` (all under `data.forge.qa_data`, kept apart from the rules so lookups stay fast): `base_commands` (program → why), `git_readonly_subcommands`, `sandbox_tmp_globs`, `ci_config_dirs`, `ci_config_names`, `lockfile_names`, `test_file_globs`. Add a rego case in `qa_test.rego` for every change.
