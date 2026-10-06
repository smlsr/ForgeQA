package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// BudgetSuite runs the Budget conformance cases.
func BudgetSuite(t T, newBudget func() ports.Budget) {
	t.Helper()
	run(t, "empty_run_id_is_invalid", func(t T) {
		wantErr(t, newBudget().Check(ctx(), ""), ports.ErrInvalid, "Check(\"\")")
	})
	run(t, "a_run_that_spent_nothing_passes", func(t T) {
		fatalIf(t, newBudget().Check(ctx(), "01FRESHRUN"), "Check(fresh run)")
	})
}
