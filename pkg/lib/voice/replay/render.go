package replay

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	ttemplate "text/template"

	tmpl "bitbucket.org/ttec-digital-ip/hos-forgeqa/templates/voice"
)

const (
	laneCaller = 14
	laneAgent  = 50
	laneHeight = 24
	svgHeight  = 90
	axisWidth  = 1000
)

var (
	htmlTemplate = template.Must(template.New("replay.html.tmpl").Funcs(template.FuncMap{
		"ms":  formatMs,
		"wer": formatWER,
	}).ParseFS(tmpl.FS, "replay.html.tmpl"))

	summaryTemplate = ttemplate.Must(ttemplate.New("summary.md.tmpl").Funcs(ttemplate.FuncMap{
		"code": mdCode,
		"line": mdLine,
		"wer":  formatWER,
	}).ParseFS(tmpl.FS, "summary.md.tmpl"))
)

// Render builds the replay page and replay.json for one call. wavIn is the
// WAV the call played and wavOut the twoway -out recording; an audio with no
// URL renders as "not produced". A result with no transaction id, a turn with
// a bad party or span, or a URL that is not absolute http(s) returns
// ports.ErrInvalid.
func Render(result VoiceRunResult, art Artifacts, wavIn, wavOut Audio, opts Options) (Output, error) {
	doc, err := build(result, art, wavIn, wavOut)
	if err != nil {
		return Output{}, err
	}
	nonce := opts.Nonce
	if nonce == "" {
		if nonce, err = newNonce(); err != nil {
			return Output{}, err
		}
	}
	csp := contentSecurityPolicy(nonce, doc.Audio.Input.URL, doc.Audio.Output.URL)
	v := newHTMLView(doc, nonce, csp)
	var page bytes.Buffer
	if err := htmlTemplate.Execute(&page, v); err != nil {
		return Output{}, fmt.Errorf("render replay page: %w", err)
	}
	js, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return Output{}, fmt.Errorf("encode replay.json: %w", err)
	}
	return Output{HTML: page.String(), ReplayJSON: append(js, '\n'), CSP: csp, Nonce: nonce}, nil
}

// RenderSummary renders the compact markdown summary for the Jira comment.
func RenderSummary(result VoiceRunResult, art Artifacts, wavIn, wavOut Audio, opts Options) (string, error) {
	doc, err := build(result, art, wavIn, wavOut)
	if err != nil {
		return "", err
	}
	if err := checkURL("replay URL", opts.ReplayURL); err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := summaryTemplate.Execute(&b, summaryView{Document: doc, ReplayURL: opts.ReplayURL, Failures: failures(doc)}); err != nil {
		return "", fmt.Errorf("render summary: %w", err)
	}
	return b.String(), nil
}

// Headers returns the response headers to serve the page with.
func (o Output) Headers() http.Header {
	h := http.Header{}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", o.CSP)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "private, no-store")
	return h
}

func newNonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("draw nonce: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// contentSecurityPolicy allows nothing but the page's own nonce-guarded style
// and script, data: images and media from the origins of the two audio URLs.
func contentSecurityPolicy(nonce string, mediaURLs ...string) string {
	origins := map[string]bool{}
	for _, raw := range mediaURLs {
		if u, err := url.Parse(raw); err == nil && u.Host != "" {
			origins[u.Scheme+"://"+u.Host] = true
		}
	}
	media := "'none'"
	if len(origins) > 0 {
		list := make([]string, 0, len(origins))
		for o := range origins {
			list = append(list, o)
		}
		sort.Strings(list)
		media = strings.Join(list, " ")
	}
	return strings.Join([]string{
		"default-src 'none'",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'self'",
		"img-src data:",
		"media-src " + media,
		"style-src 'nonce-" + nonce + "'",
		"script-src 'nonce-" + nonce + "'",
	}, "; ")
}

// metaCSP is the policy without frame-ancestors, which browsers ignore in a
// meta element.
func metaCSP(csp string) string {
	parts := strings.Split(csp, "; ")
	out := parts[:0]
	for _, p := range parts {
		if !strings.HasPrefix(p, "frame-ancestors") {
			out = append(out, p)
		}
	}
	return strings.Join(out, "; ")
}

func formatMs(ms int) string {
	return fmt.Sprintf("%d:%02d.%03d", ms/60000, ms/1000%60, ms%1000)
}

func formatWER(w *float64) string {
	if w == nil {
		return "n/a"
	}
	return strconv.FormatFloat(*w*100, 'f', 1, 64) + "%"
}

func mdCode(s string) string {
	s = strings.NewReplacer("`", "'", "\r", " ", "\n", " ").Replace(s)
	return "`" + s + "`"
}

func mdLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

type summaryView struct {
	Document
	ReplayURL string
	Failures  []failureLine
}

type failureLine struct{ Line string }

// failures lists every failed assertion, native then agent, with its criterion.
func failures(doc Document) []failureLine {
	ac := func(id string) string {
		if id == "" {
			return "`no AC`"
		}
		return mdCode(id)
	}
	var out []failureLine
	for _, n := range doc.Native {
		if failed(n.Status) {
			out = append(out, failureLine{fmt.Sprintf("%s · twoway native %s (%s %s %s): have %s, expected %s",
				ac(n.ACID), mdCode(n.Name), n.Source, mdLine(n.Location), mdLine(n.Op), mdCode(n.Have), mdCode(n.Expected))})
		}
	}
	for _, a := range doc.Agent {
		if failed(a.Status) {
			out = append(out, failureLine{fmt.Sprintf("%s · agent %s %s: measured %s, threshold %s",
				ac(a.ACID), a.Kind, mdCode(a.Target),
				strconv.FormatFloat(a.Measured, 'f', -1, 64), strconv.FormatFloat(a.Threshold, 'f', -1, 64))})
		}
	}
	return out
}

type barView struct {
	Index, Party string
	X, Y, W, H   int
	Start, End   int
	Title        string
}

type overlapView struct {
	X, W, Start, End int
	Title            string
}

type markView struct {
	AtMs   int
	X, Y   int
	Y2     int
	Points string
	Title  string
	Digits string
}

type tickView struct {
	X     int
	Label string
}

type turnView struct {
	TurnDoc
	Caller, Agent bool
}

type htmlView struct {
	Doc       Document
	Nonce     string
	CSP       string
	MetaCSP   string
	Turns     []turnView
	Bars      []barView
	Overlaps  []overlapView
	Marks     []markView
	Ticks     []tickView
	SVGHeight int
	Axis      int
	LaneCall  int
	LaneAgent int
	Caller    string
	Agent     string
	OverlapH  int
	Players   []playerView
	Panels    []panelView
}

type buttonView struct {
	Mode, Label string
	Pressed     bool
}

type playerView struct {
	ID, Role, Label, URL string
	Buttons              []buttonView
}

type panelView struct {
	ID, Title string
	Panel     Panel
}

func newHTMLView(doc Document, nonce, csp string) htmlView {
	v := htmlView{
		Doc: doc, Nonce: nonce, CSP: csp, MetaCSP: metaCSP(csp),
		OverlapH: svgHeight - 18, SVGHeight: svgHeight, Axis: axisWidth, LaneCall: laneCaller, LaneAgent: laneAgent,
		Caller: doc.Audio.Channels.Caller, Agent: doc.Audio.Channels.Agent,
	}
	dur := doc.Timeline.DurationMs
	x := func(ms int) int { return ms * axisWidth / dur }
	lane := func(party string) int {
		if party == "agent" {
			return laneAgent
		}
		return laneCaller
	}
	for _, t := range doc.Turns {
		v.Turns = append(v.Turns, turnView{TurnDoc: t, Caller: t.Party == "caller", Agent: t.Party == "agent"})
		v.Bars = append(v.Bars, barView{
			Index: strconv.Itoa(t.Index), Party: t.Party,
			X: x(t.StartMs), Y: lane(t.Party), W: max(x(t.EndMs)-x(t.StartMs), 3), H: laneHeight,
			Start: t.StartMs, End: t.EndMs,
			Title: fmt.Sprintf("Turn %d, %s, %s to %s", t.Index, t.Party, formatMs(t.StartMs), formatMs(t.EndMs)),
		})
	}
	for _, o := range doc.Timeline.Overlaps {
		v.Overlaps = append(v.Overlaps, overlapView{
			X: x(o.StartMs), W: max(x(o.EndMs)-x(o.StartMs), 3), Start: o.StartMs, End: o.EndMs,
			Title: fmt.Sprintf("Overlap of turns %d and %d, %s to %s", o.Turns[0], o.Turns[1], formatMs(o.StartMs), formatMs(o.EndMs)),
		})
	}
	for _, m := range doc.Timeline.DTMF {
		px, py := x(m.AtMs), lane(m.Party)
		v.Marks = append(v.Marks, markView{
			AtMs: m.AtMs, X: px, Y: py, Y2: py + laneHeight, Digits: m.Digits,
			Points: fmt.Sprintf("%d,%d %d,%d %d,%d", px-7, py-10, px+7, py-10, px, py),
			Title:  fmt.Sprintf("DTMF %s at %s (turn %d)", m.Digits, formatMs(m.AtMs), m.Turn),
		})
	}
	v.Ticks = ticks(dur, x)
	v.Players = []playerView{
		newPlayer("audio-in", "input", doc.Audio.Input, doc.Audio.Channels),
		newPlayer("audio-out", "output", doc.Audio.Output, doc.Audio.Channels),
	}
	v.Panels = []panelView{
		{ID: "stats", Title: "STATS", Panel: doc.Panels.Stats},
		{ID: "qa", Title: "QA", Panel: doc.Panels.QA},
		{ID: "score", Title: "SCORE", Panel: doc.Panels.Score},
	}
	return v
}

func newPlayer(id, role string, ref AudioRef, ch Channels) playerView {
	label := func(side string) string {
		switch {
		case ch.Caller == side:
			return "Caller (" + side + ")"
		case ch.Agent == side:
			return "Agent (" + side + ")"
		}
		return side
	}
	return playerView{
		ID: id, Role: role, Label: ref.Label, URL: ref.URL,
		Buttons: []buttonView{
			{Mode: "both", Label: "Both", Pressed: true},
			{Mode: "L", Label: label("L")},
			{Mode: "R", Label: label("R")},
		},
	}
}

func ticks(durMs int, x func(int) int) []tickView {
	step := 1000
	for _, s := range []int{1000, 2000, 5000, 10000, 30000, 60000, 120000, 300000, 600000} {
		step = s
		if durMs/s <= 12 {
			break
		}
	}
	var out []tickView
	for ms := 0; ms <= durMs; ms += step {
		out = append(out, tickView{X: x(ms), Label: strconv.Itoa(ms/60000) + ":" + fmt.Sprintf("%02d", ms/1000%60)})
	}
	return out
}
