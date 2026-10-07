// Package s06plan is the plan half of stage S06. It assembles the planner
// input from the outputs of S03 to S05, asks qa-planner for a test plan,
// validates it (schema, applicability, requirement traceability), selects the
// skill of every case, writes the plan to the tracker and parks the run when
// the project wants the plan approved. The English test steps are the second
// half of S06 (W-014) and plug in through [Options.Steps].
package s06plan
