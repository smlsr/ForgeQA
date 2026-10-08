package assert

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ErrMissingArtifact means a required artifact is absent or empty.
var ErrMissingArtifact = errors.New("assert: missing artifact")

type transcriptDoc struct {
	CallID   string `json:"callid"`
	StartTS  string `json:"startts"`
	Elements []struct {
		Participant string `json:"participant"`
		IsAgent     *bool  `json:"is_agent"`
		Timestamp   string `json:"timestamp"`
		Text        string `json:"text"`
		Translated  string `json:"translated"`
		Source      string `json:"source"`
		Target      string `json:"target"`
		Index       *int   `json:"index"`
	} `json:"elements"`
}

// Normalize turns the artifacts of one call into Observations. The TRANSCRIPT
// is required: without it the error wraps ErrMissingArtifact and the returned
// Observations still carry the STATS and QA metrics. A transcript element's
// party comes from participant, or from is_agent when participant is empty.
// RelMs is the element's timestamp minus the answer time of the inbound
// session in STATS, or the transcript start when STATS has none.
func Normalize(a Artifacts) (Observations, error) {
	statsAnswer, metrics, err := parseStats(a.Stats)
	if err != nil {
		return Observations{}, err
	}
	qa, err := parseQA(a.QA)
	if err != nil {
		return Observations{}, err
	}
	for k, v := range qa {
		metrics[k] = append(metrics[k], v...)
	}
	p, err := readTranscript(a.Transcript)
	if err != nil {
		return Observations{Metrics: metrics}, err
	}
	out := p.Observations
	out.Metrics = metrics
	switch {
	case !statsAnswer.IsZero():
		out.AnswerTime = statsAnswer
	case !p.start.IsZero():
		out.AnswerTime = p.start
	case len(p.abs) > 0:
		out.AnswerTime = p.abs[0]
	}
	for i := range out.Turns {
		out.Turns[i].RelMs = p.abs[i].Sub(out.AnswerTime).Milliseconds()
	}
	return out, nil
}

type parsedTranscript struct {
	Observations
	start time.Time
	abs   []time.Time
}

func readTranscript(raw []byte) (parsedTranscript, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return parsedTranscript{}, fmt.Errorf("%w: %s", ErrMissingArtifact, SourceTranscript)
	}
	var doc transcriptDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return parsedTranscript{}, fmt.Errorf("assert: parse %s: %w", SourceTranscript, err)
	}
	var p parsedTranscript
	p.CallID = doc.CallID
	if doc.StartTS != "" {
		t, err := time.Parse(time.RFC3339Nano, doc.StartTS)
		if err != nil {
			return parsedTranscript{}, fmt.Errorf("assert: %s startts: %w", SourceTranscript, err)
		}
		p.start = t
	}
	for i, e := range doc.Elements {
		party, err := partyOf(e.Participant, e.IsAgent)
		if err != nil {
			return parsedTranscript{}, fmt.Errorf("assert: %s element %d: %w", SourceTranscript, i, err)
		}
		ts, err := time.Parse(time.RFC3339Nano, e.Timestamp)
		if err != nil {
			return parsedTranscript{}, fmt.Errorf("assert: %s element %d timestamp: %w", SourceTranscript, i, err)
		}
		idx := i
		if e.Index != nil {
			idx = *e.Index
		}
		p.abs = append(p.abs, ts)
		p.Turns = append(p.Turns, Observation{
			Index: idx, Party: party, Text: e.Text, Translated: e.Translated, Source: e.Source, Target: e.Target,
		})
	}
	return p, nil
}

func partyOf(participant string, isAgent *bool) (Party, error) {
	switch strings.ToLower(strings.TrimSpace(participant)) {
	case "agent":
		return PartyAgent, nil
	case "caller":
		return PartyCaller, nil
	case "":
		if isAgent != nil {
			if *isAgent {
				return PartyAgent, nil
			}
			return PartyCaller, nil
		}
		return "", errors.New("no participant or is_agent")
	}
	return "", fmt.Errorf("unknown participant %q", participant)
}

// parseStats returns the answer time of the inbound (non-agent) session, or of
// any answered session when none is inbound, and every numeric field found at
// the top level and directly under each session.
func parseStats(raw []byte) (time.Time, map[string][]float64, error) {
	metrics := map[string][]float64{}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return time.Time{}, metrics, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return time.Time{}, nil, fmt.Errorf("assert: parse %s: %w", SourceStats, err)
	}
	addNumbers(metrics, doc)
	sessions, _ := doc["sessions"].(map[string]any)
	ids := make([]string, 0, len(sessions))
	for id := range sessions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var inbound, anyAnswered time.Time
	for _, id := range ids {
		s, _ := sessions[id].(map[string]any)
		addNumbers(metrics, s)
		tel, _ := s["telephony"].(map[string]any)
		at := answerTime(tel)
		if at.IsZero() {
			continue
		}
		if isAgent, _ := tel["is_agent"].(bool); !isAgent && (inbound.IsZero() || at.Before(inbound)) {
			inbound = at
		}
		if anyAnswered.IsZero() || at.Before(anyAnswered) {
			anyAnswered = at
		}
	}
	if inbound.IsZero() {
		inbound = anyAnswered
	}
	return inbound, metrics, nil
}

func answerTime(telephony map[string]any) time.Time {
	s, _ := telephony["answer_time"].(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() <= 1 {
		return time.Time{}
	}
	return t
}

func parseQA(raw []byte) (map[string][]float64, error) {
	out := map[string][]float64{}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return out, nil
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("assert: parse %s: %w", SourceQA, err)
	}
	addNumbers(out, doc)
	return out, nil
}

func addNumbers(into map[string][]float64, from map[string]any) {
	keys := make([]string, 0, len(from))
	for k := range from {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v, ok := from[k].(float64); ok {
			into[k] = append(into[k], v)
		}
	}
}

// Max returns the largest value of a metric, and false when the metric is absent.
func (o Observations) Max(metric string) (float64, bool) {
	vals := o.Metrics[metric]
	if len(vals) == 0 {
		return 0, false
	}
	m := vals[0]
	for _, v := range vals[1:] {
		if v > m {
			m = v
		}
	}
	return m, true
}
