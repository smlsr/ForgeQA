---
area: general
ticket: P-002
trigger: re-plan
severity: medium
status: new
seen-before: []
date: 2026-10-06
---
# GNU make runs the prerequisites of the recipe rule before those of other rules

**Pattern.** The root Makefile says `ci: check` with no recipe. A fragment that adds `ci: step-a step-b` and a recipe made `step-a` and `step-b` run before `check`, because GNU make lists the prerequisites of the rule that carries the recipe first. The gate order was silently reversed and nothing failed.

**Rule.** When a `mk/*.mk` file extends a target the Makefile already declares, do not rely on the order of two prerequisite lists. Run the later steps from the recipe (`$(MAKE) --no-print-directory step-a step-b`) so they start after every prerequisite, and assert the order with `make -n <target>` in a test.

**Check.** `make -n ci` prints the `check` commands before the first step of the fragment.
