# tasks/lessons/ — what agents learned from corrections

One file per lesson, named `<area>--<TEMP_ID>--<slug>.md` (areas: general, platform, api, worker, skills, voice,
connectors, console, install, forge, quality). Template: `_TEMPLATE.md`.

- **Read** at the start of every session: `ls tasks/lessons | grep -E '^(general|<your area>)--'` and
  `.cursor/rules/forge-qa-lessons/*.mdc`.
- **Write** one after any correction: a PR review comment, a `Rework` or `Fix` prompt, red CI you caused, a re-plan.
- **Never edit** another agent's lesson; if yours repeats one, name it in `seen-before`.
- **Promotion:** the daily `Sweep lessons` prompt turns repeated or high-severity lessons into rules in
  `.cursor/rules/forge-qa-lessons/<area>.mdc` and sets `status: promoted` on the files it used.
