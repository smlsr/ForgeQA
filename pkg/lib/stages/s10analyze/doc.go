// Package s10analyze is stage S10, analyze to verdict. It reads the S06 plan,
// the S08 integrity report and the S09 execution result, classifies every
// failed test (deterministic rules first, qa-analyst for the rest), hands the
// facts to pkg/lib/verdict, then persists qa_verdicts, qa_run_cases.status and
// the bundle file 10-verdict.json.
//
// Everything the stage needs that no port covers (thresholds, measurements,
// approved risks, the previous pass) comes through Source; persistence goes
// through Store. The tickets that own those data register implementations.
package s10analyze
