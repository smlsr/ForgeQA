# Q-HOS-1-2

Author the tests for HOS-1 (run 01HZZZZZZZZZZZZZZZZZZZZZZ0). Skills: playwright-ui.

## Inputs
- plan: run 01HZZZZZZZZZZZZZZZZZZZZZZ0
- steps: revision 2
- case: ui1
- case: ui2
- case: ui3
- case: ui4
- case: ui5
- skill: playwright-ui (skills/playwright-ui/SKILL.md)

## Outputs
- `tests/ui/ui1.spec.ts`
- `tests/ui/ui2.spec.ts`
- `tests/ui/ui3.spec.ts`
- `tests/ui/ui4.spec.ts`
- `tests/ui/ui5.spec.ts`

## Acceptance criteria
- [ ] Case ui1 has a test named after its AC (AC-10)
- [ ] Case ui2 has a test named after its AC (AC-11)
- [ ] Case ui3 has a test named after its AC (AC-12)
- [ ] Case ui4 has a test named after its AC (AC-13)
- [ ] Case ui5 has a test named after its AC (AC-14)
- [ ] `forge-qa integrity` passes
- [ ] The authored subset is green locally: `npx playwright test`
- [ ] Evidence rules are satisfied (playwright-ui: junit, video)

## Tests
- ui1
- ui2
- ui3
- ui4
- ui5

Verify the authoring with `forge-qa integrity`, then run the skills' suites on the files in Outputs.
