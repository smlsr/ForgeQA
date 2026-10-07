package reports

import (
	"fmt"
	htmltemplate "html/template"
	"strings"
	texttemplate "text/template"
	"time"

	reporttpl "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/reports"
)

type templates struct {
	monthly       *htmltemplate.Template
	changelogHTML *htmltemplate.Template
	changelogMD   *texttemplate.Template
}

func parseTemplates() (templates, error) {
	funcs := map[string]any{
		"date":       func(t time.Time) string { return t.Format("2 Jan 2006") },
		"dateBefore": func(t time.Time) string { return t.AddDate(0, 0, -1).Format("2 Jan 2006") },
		"pct":        func(v float64) string { return fmt.Sprintf("%.1f%%", v*100) },
		"dur":        formatDuration,
		"dict": func(kv ...any) (map[string]any, error) {
			if len(kv)%2 != 0 {
				return nil, fmt.Errorf("dict needs key and value pairs")
			}
			m := make(map[string]any, len(kv)/2)
			for i := 0; i < len(kv); i += 2 {
				k, ok := kv[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict key %v is not a string", kv[i])
				}
				m[k] = kv[i+1]
			}
			return m, nil
		},
	}
	var t templates
	var err error
	if t.monthly, err = htmltemplate.New("monthly.html.tmpl").Funcs(funcs).ParseFS(reporttpl.FS, "monthly.html.tmpl"); err != nil {
		return t, fmt.Errorf("reports: parse monthly template: %w", err)
	}
	if t.changelogHTML, err = htmltemplate.New("changelog.html.tmpl").ParseFS(reporttpl.FS, "changelog.html.tmpl"); err != nil {
		return t, fmt.Errorf("reports: parse changelog html template: %w", err)
	}
	if t.changelogMD, err = texttemplate.New("changelog.md.tmpl").ParseFS(reporttpl.FS, "changelog.md.tmpl"); err != nil {
		return t, fmt.Errorf("reports: parse changelog markdown template: %w", err)
	}
	return t, nil
}

// formatDuration writes milliseconds as "1h 02m", "3m 05s" or "12.5s"; zero is "n/a".
func formatDuration(ms int64) string {
	if ms <= 0 {
		return "n/a"
	}
	d := time.Duration(ms) * time.Millisecond
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh %02dm", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm %02ds", int(d.Minutes()), int(d.Seconds())%60)
	default:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", d.Seconds()), ".0") + "s"
	}
}
