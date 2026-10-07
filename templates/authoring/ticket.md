# {{.ID}}

Author the tests for {{.TicketRef}}{{if .RunID}} (run {{.RunID}}){{end}}.{{if .SkillKeys}} Skills: {{join .SkillKeys ", "}}.{{end}}

## Inputs
{{range .Inputs}}- {{.}}
{{end}}
## Outputs
{{range .Outputs}}- `{{.}}`
{{end}}{{if not .Outputs}}- none
{{end}}
## Acceptance criteria
{{range .ACs}}- [ ] {{.}}
{{end}}
## Tests
{{range .Tests}}- {{.}}
{{end}}{{if not .Tests}}- none
{{end}}
Verify the authoring with `forge-qa integrity`, then run the skills' suites on the files in Outputs.
