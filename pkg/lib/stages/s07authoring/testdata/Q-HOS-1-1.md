# Q-HOS-1-1

Author the tests for HOS-1 (run 01HZZZZZZZZZZZZZZZZZZZZZZ0). Skills: gotest-unit.

## Inputs
- plan: run 01HZZZZZZZZZZZZZZZZZZZZZZ0
- steps: revision 2
- case: u1
- case: u2
- case: u3
- case: u4
- case: u5
- case: u6
- case: u7
- case: u8
- case: u9
- skill: gotest-unit (skills/gotest-unit/SKILL.md)

## Outputs
- `u1_test.go`
- `u2_test.go`
- `u3_test.go`
- `u4_test.go`
- `u5_test.go`
- `u6_test.go`
- `u7_test.go`
- `u8_test.go`
- `u9_test.go`

## Acceptance criteria
- [ ] Case u1 has a test named after its AC (AC-1)
- [ ] Case u2 has a test named after its AC (AC-2)
- [ ] Case u3 has a test named after its AC (AC-3)
- [ ] Case u4 has a test named after its AC (AC-4)
- [ ] Case u5 has a test named after its AC (AC-5)
- [ ] Case u6 has a test named after its AC (AC-6)
- [ ] Case u7 has a test named after its AC (AC-7)
- [ ] Case u8 has a test named after its AC (AC-8)
- [ ] Case u9 has a test named after its AC (AC-9)
- [ ] `forge-qa integrity` passes
- [ ] The authored subset is green locally: `go test ./...`
- [ ] Evidence rules are satisfied (gotest-unit: junit)

## Tests
- u1
- u2
- u3
- u4
- u5
- u6
- u7
- u8
- u9

Verify the authoring with `forge-qa integrity`, then run the skills' suites on the files in Outputs.
