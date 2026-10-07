## Acceptance criteria are not testable yet

FORGE-QA scored every acceptance criterion from 0 to 5 on five dimensions. A criterion passes when every dimension is at least {{.Min}} and the mean of the whole set is at least {{.MeanMin}}. This set scored a mean of {{.Mean}}.

| AC | Problem | Proposed rewrite |
|---|---|---|
{{range .Rows}}| {{.ID}} | {{.Problem}} | {{.Rewrite}} |
{{end}}{{if .SetIssues}}
### Problems with the set

{{range .SetIssues}}- `{{.Code}}`: {{.Text}}
{{end}}{{end}}{{if .Proposed}}
### Proposed new criteria

Paste the ones you want into the description and remove the `(proposed)` tag.

{{range .Proposed}}{{.}}
{{end}}{{end}}
Fix the criteria in the description and move the ticket back to Ready for QA.
