# tasks/ — agent working state (one folder per ticket, no shared files)

Up to 18 Cloud Agents work this repo at once. A single shared `todo.md` would conflict on every PR, so task state is
split by owner:

```
tasks/
  _TEMPLATE/PLAN.md          copy to tasks/<TEMP_ID>/PLAN.md as the first commit of a ticket
  _TEMPLATE/RESULT.json      copy to tasks/<TEMP_ID>/RESULT.json and fill before opening the PR
  <TEMP_ID>/PLAN.md          plan, checklist, decisions, blockers, re-plans, verification, review — owned by that ticket
  <TEMP_ID>/RESULT.json      machine-readable result (ACs, tests, evidence, commands) — owned by that ticket
  lessons/<area>--<TEMP_ID>--<slug>.md   one file per lesson (new files only, never edited by another agent)
```

- Only the agent working `<TEMP_ID>` writes `tasks/<TEMP_ID>/`. `Fix <TEMP_ID>` and `Rework <TEMP_ID>` prompts add a
  section to the same PLAN.md.
- The board is Jira plus `FORGEQA/plan/BUILD_PLAN.md`; there is no todo list for the whole repo.
- Lessons are promoted into `.cursor/rules/forge-qa-lessons/` by the daily `Sweep lessons` prompt.
- Rules: `.cursor/rules/forge-qa/15-forge-qa-workflow.mdc`.
