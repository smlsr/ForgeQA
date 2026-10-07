// Package verdict turns the classified results of a run into the S10 Verdict:
// the status of every acceptance criterion, the quality gates, the overall
// outcome, the risks a person accepted, the difference from the previous pass
// and the analyst notes. Compute is pure and deterministic; Store persists the
// result in qa_verdicts and qa_run_cases.
//
// The rules are those of FORGEQA/spec/PIPELINE.md, section S10:
//
//   - an AC is PASS only when every mapped case ran, passed and has the
//     evidence its skill requires; FAIL when a mapped test failed as a product
//     defect; RISK otherwise (environment, flaky, infra, test_defect, missing
//     evidence, skipped or no executed tests);
//   - the overall is FAIL when an AC is FAIL or a gate with severity fail
//     failed; RISK when an AC is RISK and not accepted, a risk gate failed, the
//     budget stopped the run or an assumption was recorded; PASS otherwise.
package verdict
