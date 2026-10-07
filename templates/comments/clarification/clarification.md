{{- define "requested" -}}
**FORGE-QA needs {{len .Questions}} answer{{if gt (len .Questions) 1}}s{{end}} before it can continue.**

{{range .Questions}}{{.N}}. {{.Text}}{{if .Why}}
   _Why it matters:_ {{.Why}}{{end}}
{{end}}
Answer with /forge-qa answer <n> "…"
{{- if .ExpiresAt}}

This request expires {{.ExpiresAt}}.{{end}}
{{- end -}}

{{- define "expired" -}}
**FORGE-QA stopped waiting: the clarification request expired with {{len .Questions}} unanswered question{{if gt (len .Questions) 1}}s{{end}}.**

{{range .Questions}}{{.N}}. {{.Text}}
{{end}}
The run was sent back. Answer the questions and start the run again.
{{- end -}}
