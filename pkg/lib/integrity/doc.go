// Package integrity decides, without a model, whether an authored change stayed
// inside its write scope and never weakened a test. Check runs eight checks
// (allowlist, test_removed, assertion_density, snapshots, anti_patterns, scope,
// mutation, post_hoc_diff) and fails closed: whatever cannot be read or
// computed counts as a failure. S08 calls it, the `forge-qa integrity` CLI and
// scripts/hooks/pre-commit call it, and its Report feeds Verdict.integrity[].
//
// Checker adapts Check to the ports.Integrity interface.
package integrity
