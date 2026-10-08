package s06plan

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Threshold is one numeric limit parsed from the text of a criterion or NFR.
type Threshold struct {
	// Source is the id of the criterion or NFR the number came from.
	Source string `json:"source"`
	// Metric is latency_p<n>, error_rate or throughput.
	Metric string  `json:"metric"`
	Op     string  `json:"op"`
	Value  float64 `json:"value"`
	Unit   string  `json:"unit"`
}

// Criterion renders the threshold as an exit criterion.
func (t Threshold) Criterion() string {
	name := map[string]string{"error_rate": "error rate", "throughput": "throughput"}[t.Metric]
	if name == "" {
		name = "p" + strings.TrimPrefix(t.Metric, "latency_p") + " latency"
	}
	return fmt.Sprintf("%s %s %s %s (%s)", name, t.Op, trimFloat(t.Value), t.Unit, t.Source)
}

func trimFloat(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

var (
	latencyRe = regexp.MustCompile(`(?i)\bp(50|75|90|95|99)\b[^.;\n]{0,40}?(\d+(?:\.\d+)?)\s*(ms|milliseconds?|s|secs?|seconds?)\b`)
	errorRe   = regexp.MustCompile(`(?i)\berror(?:s| rate)?\b[^.;\n%\d]{0,30}?(\d+(?:\.\d+)?)\s*%`)
	rpsRe     = regexp.MustCompile(`(?i)(\d[\d,]*(?:\.\d+)?)\s*(?:rps|req/s|requests?\s*(?:/|per)\s*(?:s|sec|second)\b)`)
)

// ParseThresholds reads the p95/p99 latency, error rate and requests per
// second limits out of text. The same metric is reported once per source.
func ParseThresholds(source, text string) []Threshold {
	var out []Threshold
	seen := map[string]bool{}
	add := func(t Threshold) {
		if !seen[t.Metric] {
			seen[t.Metric] = true
			out = append(out, t)
		}
	}
	for _, m := range latencyRe.FindAllStringSubmatch(text, -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		unit := strings.ToLower(m[3])
		if !strings.HasPrefix(unit, "m") {
			v *= 1000
		}
		add(Threshold{Source: source, Metric: "latency_p" + m[1], Op: "<=", Value: v, Unit: "ms"})
	}
	for _, m := range errorRe.FindAllStringSubmatch(text, -1) {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			add(Threshold{Source: source, Metric: "error_rate", Op: "<=", Value: v, Unit: "%"})
		}
	}
	for _, m := range rpsRe.FindAllStringSubmatch(text, -1) {
		if v, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", ""), 64); err == nil {
			add(Threshold{Source: source, Metric: "throughput", Op: ">=", Value: v, Unit: "rps"})
		}
	}
	return out
}

// thresholdsOf collects the thresholds of every criterion and NFR of a ticket.
func thresholdsOf(acs []common.AcceptanceCriterion, nfrs []common.NFR) []Threshold {
	var out []Threshold
	for _, ac := range acs {
		out = append(out, ParseThresholds(ac.ID, ac.Text)...)
	}
	for _, n := range nfrs {
		out = append(out, ParseThresholds(n.ID, n.Text)...)
	}
	return out
}
