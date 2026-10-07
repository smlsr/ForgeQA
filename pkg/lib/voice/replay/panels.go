package replay

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

// notProduced is the text a panel shows when its artifact is absent. QA, SCORE
// and STATS all come from the route's scoring outputs (VOICE-TWOWAY.md: they
// are required by templateload and need qa_scoring on the route).
func notProduced(source, route string) string {
	if source == SourceTranscript {
		return fmt.Sprintf("not produced — check the transcript output of route %s", route)
	}
	return fmt.Sprintf("not produced — enable qa_scoring on route %s", route)
}

func decodeObject(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("not a JSON object")
	}
	return m, nil
}

func scalar(v any) (string, bool) {
	switch x := v.(type) {
	case json.Number:
		return x.String(), true
	case string:
		return x, true
	case bool:
		if x {
			return "true", true
		}
		return "false", true
	}
	return "", false
}

func lookup(m map[string]any, path ...string) (any, bool) {
	var cur any = m
	for _, p := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		if cur, ok = obj[p]; !ok {
			return nil, false
		}
	}
	return cur, true
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// latencyRows returns every numeric leaf whose key ends in _ms, with a dotted path.
func latencyRows(prefix string, m map[string]any) []Row {
	var rows []Row
	for _, k := range sortedKeys(m) {
		switch v := m[k].(type) {
		case map[string]any:
			rows = append(rows, latencyRows(prefix+k+".", v)...)
		case json.Number:
			if strings.HasSuffix(k, "_ms") {
				rows = append(rows, Row{Label: prefix + k, Value: v.String() + " ms"})
			}
		}
	}
	return rows
}

func shortID(id string) string {
	if i := strings.IndexByte(id, '@'); i >= 0 {
		id = id[:i]
	}
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

func statsRows(m map[string]any) []Row {
	var rows []Row
	for _, k := range []string{"legs", "errors"} {
		if v, ok := lookup(m, k); ok {
			if s, ok := scalar(v); ok {
				rows = append(rows, Row{Label: k, Value: s})
			}
		}
	}
	rows = append(rows, latencyRows("", filterTop(m))...)
	sessions, _ := lookup(m, "sessions")
	sm, _ := sessions.(map[string]any)
	for _, id := range sortedKeys(sm) {
		sess, ok := sm[id].(map[string]any)
		if !ok {
			continue
		}
		label := "session " + shortID(id)
		for _, k := range []string{"rtp_rx", "rtp_tx", "dtmf_count"} {
			if v, ok := lookup(sess, "telephony", k); ok {
				if s, ok := scalar(v); ok {
					rows = append(rows, Row{Label: label + " " + k, Value: s})
				}
			}
		}
		for _, r := range latencyRows("", sess) {
			rows = append(rows, Row{Label: label + " " + r.Label, Value: r.Value})
		}
	}
	return rows
}

func filterTop(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		if k != "sessions" {
			out[k] = v
		}
	}
	return out
}

var qaKeys = []string{
	"dead_air_time", "hold_time", "hold_time_excessive", "non_responsive",
	"intent_primary", "resolved_primary", "greeting", "transferred", "disconnected",
}

func qaRows(m map[string]any) []Row {
	var rows []Row
	for _, k := range qaKeys {
		if v, ok := lookup(m, k); ok {
			if s, ok := scalar(v); ok {
				rows = append(rows, Row{Label: k, Value: s})
			}
		}
	}
	return rows
}

func scoreRows(m map[string]any) []Row {
	var rows []Row
	for _, k := range []string{"ttec_pq_score", "csat_score", "cr_score"} {
		if v, ok := lookup(m, "analysis", k, "score"); ok {
			s, _ := scalar(v)
			note, _ := scalarAt(m, "analysis", k, "rationale")
			rows = append(rows, Row{Label: k, Value: s, Note: note})
		}
	}
	if v, ok := lookup(m, "analysis", "sentiment_scores", "caller_sentiment"); ok {
		s, _ := scalar(v)
		note, _ := scalarAt(m, "analysis", "sentiment_scores", "rationale")
		rows = append(rows, Row{Label: "caller_sentiment", Value: s, Note: note})
	}
	for _, k := range []string{"sentence_error_analysis", "word_error_analysis"} {
		if v, ok := lookup(m, "analysis", k, "error_rate_percentage"); ok {
			s, _ := scalar(v)
			rows = append(rows, Row{Label: k + " error rate", Value: s})
		}
	}
	return rows
}

func scalarAt(m map[string]any, path ...string) (string, bool) {
	v, ok := lookup(m, path...)
	if !ok {
		return "", false
	}
	return scalar(v)
}

// buildPanel reads one artifact. The bool reports whether the source counts as
// missing: no body, or a body that is not a JSON object.
func buildPanel(source, route string, art Artifact, rows func(map[string]any) []Row) (Panel, bool) {
	p := Panel{Source: source, Rows: []Row{}}
	if len(art.Body) == 0 {
		p.Message = notProduced(source, route)
		return p, true
	}
	m, err := decodeObject(art.Body)
	if err != nil {
		p.Message = "unreadable — " + redact.String(err.Error())
		return p, true
	}
	p.Produced = true
	p.Rows = rows(m)
	for i := range p.Rows {
		p.Rows[i].Value = redact.String(p.Rows[i].Value)
		p.Rows[i].Note = redact.String(p.Rows[i].Note)
	}
	if p.Rows == nil {
		p.Rows = []Row{}
	}
	return p, false
}
