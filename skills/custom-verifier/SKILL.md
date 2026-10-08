# Skill: custom-verifier

Use when an acceptance criterion needs a bespoke check that no other skill covers: diffing SIP headers, comparing two exports, replaying a queue and counting what came out. You write a small tool and its manifest under `tests/tools/<name>/`. The runner executes it in the sandbox and treats what it writes as evidence.

Do not use it for something a skill already proves (unit, API, UI, perf). A verifier that re-implements `gotest-unit` is rejected in review.

## Author

1. Name the tool after what it checks, in kebab-case. The folder name equals `name` in `verifier.json`.
2. Write `tests/tools/<name>/verifier.json` (template `templates/verifier.json.tmpl`):
   - `language`: `python`, `go`, `node` or `bash`. The runner starts `python3 <entry>`, `go run <entry>`, `node <entry>` or `bash <entry>` inside the folder.
   - `inputs[]`: `file` and `artifact` are paths in the workspace, `url` is a URL, `env` is a plain value. The tool reads them from `VERIFIER_INPUT_<NAME>`; a file path arrives relative to the tool folder.
   - `outputs[]`: write `junit` when you can, one test case per thing you check. Write `json` plus an `assert` block when the tool measures something: `[{"path": "$.mismatches", "op": "=", "expected": 0}]`. Operators: `=`, `==`, `!=`, `<`, `<=`, `>`, `>=`, `contains`, `exists`. Paths: `$.a.b`, `$.a[0]`, `$['a b']`. Use `text` for logs. The tool finds its output paths in `VERIFIER_OUTPUT_<NAME>`.
   - `needs.network`: every host the tool contacts. The project egress allow-list must contain each one, otherwise the run is an `error` with reason `network_denied`. Prefer no network at all.
   - `needs.tools`: binaries the tool calls.
   - `timeoutSeconds`: default 60, at most 3600.
3. Write the tool (`templates/check.py.tmpl`). Exit 0 when the check passed and 1 when it found a difference. Any other exit code is a crash, reported as `tool_failed`, not as a product failure.
4. Put every file the tool needs inside its folder. Write results only under `out/` or the declared output paths; everything else in the folder is part of the fingerprint.
5. Add a case that proves the tool can fail: run it on a deliberately wrong input and expect the failure. A verifier that cannot fail proves nothing.

## What happens next

- The runner registers the verifier in `qa_custom_verifiers` with `approved=false`.
- While it is unapproved its result is **RISK** with reason `unapproved_verifier`, even if the tool passed. A human approves it in the console; the next pass then yields PASS.
- Editing any file in the folder changes the fingerprint and removes the approval. Do not edit an approved verifier unless the AC changed.
- Repeated use of the same verifier is reported to the learner, which proposes turning it into a skill.

## Assert

- One junit test case per expectation, with a message that shows expected and observed values.
- A json report with `mismatches`-style counters is better than a text blob.

## Anti-patterns

- Printing "OK" and exiting 0 without checking anything.
- Network calls to hosts you did not declare, or to production systems.
- Reading secrets, writing outside the folder, long sleeps instead of a timeout.
- Putting results next to the source files: they change the fingerprint of the next run.
- Setting `approved` or `fingerprint` in the manifest. They are ignored.

## Example

`examples/sip-header-diff/`: compares the SIP INVITE headers captured by an E2E run with the expected header set. Run its self-test with `go test ./pkg/lib/verifiers/... -run AC1`.
