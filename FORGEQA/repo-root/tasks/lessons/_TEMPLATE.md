---
area: <general|platform|api|worker|skills|voice|connectors|console|install|forge|quality>
ticket: <TEMP_ID>
trigger: <review comment | Rework | Fix | red CI | re-plan>
severity: <low|high>        # high = wrong output, data/tenant leak, broken Main, security
status: new                 # new | promoted
seen-before: []             # other lesson files with the same pattern
date: <YYYY-MM-DD>
---
# <short imperative rule, e.g. "Parse every console response with @forge-qa/contracts">

**Pattern.** What went wrong, in one or two sentences.

**Rule.** The instruction that prevents it, written so an agent can follow it without context.

**Check.** How to detect it before the PR (a command, a grep, a test).
