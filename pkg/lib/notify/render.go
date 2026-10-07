package notify

import (
	"bytes"
	"encoding/json"
	"fmt"
	htmltemplate "html/template"
	"io/fs"
	"math"
	"net/url"
	"strconv"
	"strings"
	texttemplate "text/template"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// templateChannel is the channel part of a template file name. Email has an
// HTML and a text template.
const (
	tmplEmailHTML = "email"
	tmplEmailText = "email-text"
)

const maxValueRunes = 300

// executor renders one template with the prepared data.
type executor interface {
	Execute(w *bytes.Buffer, data any) error
}

type textExec struct{ t *texttemplate.Template }

func (e textExec) Execute(w *bytes.Buffer, data any) error { return e.t.Execute(w, data) }

type htmlExec struct{ t *htmltemplate.Template }

func (e htmlExec) Execute(w *bytes.Buffer, data any) error { return e.t.Execute(w, data) }

// renderer turns prepared data into channel bodies.
type renderer struct {
	templates map[string]executor
	baseURL   string
}

func templateKey(event, channel string) string { return event + "|" + channel }

func templateFuncs() texttemplate.FuncMap {
	return texttemplate.FuncMap{
		"json":  jsonValue,
		"str":   display,
		"usd":   usd,
		"slack": slackEscape,
	}
}

// newRenderer parses every <event>.<channel>.tmpl in fsys and checks that
// each event has a template for every channel.
func newRenderer(fsys fs.FS, baseURL string) (*renderer, error) {
	r := &renderer{templates: map[string]executor{}, baseURL: strings.TrimRight(baseURL, "/")}
	files, err := fs.Glob(fsys, "*.tmpl")
	if err != nil {
		return nil, fmt.Errorf("notify: list templates: %w", err)
	}
	for _, name := range files {
		event, channel, ok := splitTemplateName(name)
		if !ok {
			return nil, fmt.Errorf("notify: template %q is not named <event>.<channel>.tmpl", name)
		}
		src, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("notify: read template %s: %w", name, err)
		}
		var ex executor
		if channel == tmplEmailHTML {
			t, err := htmltemplate.New(name).Funcs(htmltemplate.FuncMap(templateFuncs())).Option("missingkey=error").Parse(string(src))
			if err != nil {
				return nil, fmt.Errorf("notify: parse template %s: %w", name, err)
			}
			ex = htmlExec{t}
		} else {
			t, err := texttemplate.New(name).Funcs(templateFuncs()).Option("missingkey=error").Parse(string(src))
			if err != nil {
				return nil, fmt.Errorf("notify: parse template %s: %w", name, err)
			}
			ex = textExec{t}
		}
		r.templates[templateKey(event, channel)] = ex
	}
	for event := range allowed {
		for _, ch := range []string{ChannelSlack, ChannelTeams, ChannelWebhook, tmplEmailHTML, tmplEmailText} {
			if r.templates[templateKey(event, ch)] == nil {
				return nil, fmt.Errorf("notify: missing template %s.%s.tmpl", event, ch)
			}
		}
	}
	return r, nil
}

func splitTemplateName(name string) (event, channel string, ok bool) {
	base := strings.TrimSuffix(name, ".tmpl")
	i := strings.LastIndexByte(base, '.')
	if i <= 0 || i == len(base)-1 || base == name {
		return "", "", false
	}
	return base[:i], base[i+1:], true
}

// prepare builds the data a template sees: the allow-listed payload keys,
// redacted, plus event, title, project and the console link. Keys the payload
// lacks are empty strings, so a template never fails on an optional key.
func (r *renderer) prepare(event, projectID string, payload map[string]any, titlePrefix string) map[string]any {
	clean := redact.Map(payload)
	data := make(map[string]any, len(allowed[event])+4)
	for _, k := range allowed[event] {
		if v, ok := clean[k]; ok && v != nil {
			data[k] = v
		} else {
			data[k] = ""
		}
	}
	data["event"] = event
	data["title"] = titlePrefix + titles[event]
	data["project"] = redact.String(projectID)
	data["link"] = r.baseURL + linkPath(event, data)
	return data
}

// render executes the template of (event, channel). JSON channels are
// compacted and checked; every body passes through redact.String once more so
// a template cannot reintroduce what prepare removed.
func (r *renderer) render(event, channel string, data map[string]any) ([]byte, error) {
	ex := r.templates[templateKey(event, channel)]
	if ex == nil {
		return nil, fmt.Errorf("notify: no template %s.%s", event, channel)
	}
	var buf bytes.Buffer
	if err := ex.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("notify: render %s.%s: %w", event, channel, err)
	}
	body := []byte(redact.String(buf.String()))
	switch channel {
	case ChannelSlack, ChannelTeams, ChannelWebhook:
		var compact bytes.Buffer
		if err := json.Compact(&compact, body); err != nil {
			return nil, fmt.Errorf("notify: render %s.%s: invalid JSON: %w", event, channel, err)
		}
		return compact.Bytes(), nil
	}
	return body, nil
}

func jsonValue(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimSuffix(buf.String(), "\n"), nil
}

// display formats a payload value for a human: "-" for empty, lists joined,
// whole numbers without a decimal point, long text cut, line breaks flattened.
func display(v any) string {
	s := displayRaw(v)
	if s == "" {
		return "-"
	}
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxValueRunes {
		s = string(r[:maxValueRunes]) + "…"
	}
	return s
}

func displayRaw(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []string:
		return strings.Join(x, ", ")
	case []any:
		parts := make([]string, 0, len(x))
		for _, e := range x {
			if s := displayRaw(e); s != "" {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, ", ")
	case float64:
		if x == math.Trunc(x) && math.Abs(x) < 1e15 {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

// usd formats micro-dollars as dollars.
func usd(v any) string {
	var micros float64
	switch x := v.(type) {
	case int:
		micros = float64(x)
	case int64:
		micros = float64(x)
	case float64:
		micros = x
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return "-"
		}
		micros = f
	case string:
		f, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return "-"
		}
		micros = f
	default:
		return "-"
	}
	return fmt.Sprintf("$%.2f", micros/1e6)
}

// slackEscape escapes the three characters Slack treats as control syntax.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

func validHTTPURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("target is not an http(s) URL")
	}
	return nil
}
