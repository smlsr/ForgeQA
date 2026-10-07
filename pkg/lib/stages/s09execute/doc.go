// Package s09execute is stage S09 of the pipeline: it runs every planned case
// with the runner of its skill inside a sandbox and keeps the evidence that
// proves the result.
//
// The stage groups the plan's cases (and the regression selection) by skill
// and environment, probes the environment around each suite, starts the
// skill's image on the workspace at the run's commit, runs the skill's command
// with per-runner parameters (pkg/lib/runners), collects the files the
// skill's evidenceRules name, turns junit into per-case TestResults, re-runs
// failing tests in isolation, measures coverage of the changed lines, stores
// everything through ports.Evidence and writes the ExecutionResult. A result is
// never proof without its evidence: a suite that misses a required artifact is
// an error with reason evidence_missing, whatever its tests said.
package s09execute
