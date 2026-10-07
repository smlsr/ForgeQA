// Package approvals is the generic approval inbox (qa_approvals) and the plan
// approval of a run (qa_plan_approvals).
//
// A process asks for a decision with Service.Request; a person decides with
// Service.Decide, once. The effect of a decision belongs to the kind: the
// package that owns the subject registers a [Handler] with [Register] (or on a
// [Registry]) and the service calls it exactly once after the decision is
// stored. Registering instead of importing keeps the packages that own the
// effects (steps, memory, strategies, verdicts) free of an import cycle.
//
// Decide stores the decision first, so a second caller loses with
// ports.ErrAlreadyDecided, then runs the handler. A handler that fails puts the
// approval back to pending, so the decision can be repeated, and no event is
// published. A decided approval publishes com.forgeqa.approval.decided.
//
// [Plans] assembles the plan of a run from the S05 and S06 stage outputs and
// decides the plan approval; [Service.Sweep] expires approvals that waited
// longer than approvals.ttlHours.
package approvals
