---
area: console
ticket: U-016
trigger: re-plan
severity: low
status: new
seen-before: []
date: 2026-10-06
---
# Run a code generator once per process and compare its output across processes

**Pattern.** orval keeps module-level state, so a second `generate()` call in the same process renamed constants (`...Max` became `...MaxOne`). The first drift test passed and the next one, which generated again in the same Vitest worker, reported a file that had not changed.

**Rule.** A generator whose output is checked in must produce identical bytes for identical input no matter how many times it ran before. Run each generation in a child process (`execFile(process.execPath, [script, ...])`) and never import the generator's `generate()` into a test and call it twice. Generate the baseline for a drift test the same way as the file under test.

**Check.** Run the generator twice in one process and diff the outputs, or run the drift test with the generation test repeated; both runs must be byte-identical.
