package replay

import (
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func checkURL(what, raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%w: %s must be an absolute http or https URL", ports.ErrInvalid, what)
	}
	return nil
}

func rs(s string) string { return redact.String(s) }

// build merges the run, the artifacts and the recordings into the document.
func build(result VoiceRunResult, art Artifacts, wavIn, wavOut Audio) (Document, error) {
	if result.TransactionID == "" {
		return Document{}, fmt.Errorf("%w: the call has no transaction id", ports.ErrInvalid)
	}
	if err := checkURL("input audio URL", wavIn.URL); err != nil {
		return Document{}, err
	}
	if err := checkURL("output audio URL", wavOut.URL); err != nil {
		return Document{}, err
	}
	for _, s := range Sources {
		if err := checkURL(s+" artifact URL", art[s].URL); err != nil {
			return Document{}, err
		}
	}
	ordered, err := orderedTurns(result.Turns)
	if err != nil {
		return Document{}, err
	}
	sc := result.Scenario
	route := rs(sc.Route)
	turns := buildTurnDocs(ordered)

	native := make([]NativeResult, len(result.Native))
	for i, n := range result.Native {
		n.Name, n.Location, n.Op = rs(n.Name), rs(n.Location), rs(n.Op)
		n.Expected, n.Have = rs(n.Expected), rs(n.Have)
		native[i] = n
	}
	agent := make([]AgentResult, len(result.Agent))
	for i, a := range result.Agent {
		a.Target, a.Rationale = rs(a.Target), rs(a.Rationale)
		agent[i] = a
	}

	panels := Panels{}
	unreadable := map[string]bool{}
	var missing bool
	panels.Stats, missing = buildPanel(SourceStats, route, art[SourceStats], statsRows)
	unreadable[SourceStats] = missing
	panels.QA, missing = buildPanel(SourceQA, route, art[SourceQA], qaRows)
	unreadable[SourceQA] = missing
	panels.Score, missing = buildPanel(SourceScore, route, art[SourceScore], scoreRows)
	unreadable[SourceScore] = missing
	unreadable[SourceTranscript] = len(art[SourceTranscript].Body) == 0

	missingSources := missingSet(result.Missing, native, unreadable)

	ch := Channels{Caller: "L", Agent: "R"}
	if sc.Audio != nil {
		if c := sc.Audio.Channels; c.Caller != "" && c.Agent != "" {
			ch = Channels{Caller: c.Caller, Agent: c.Agent}
		}
	}
	acIDs := append([]string{}, sc.ACIDs...)
	doc := Document{
		Version: DocumentVersion,
		Scenario: ScenarioInfo{
			ID: sc.ID, Name: rs(sc.Name), Route: route, ACIDs: acIDs,
		},
		IDs: IDs{
			RunID: result.RunID, TransactionID: result.TransactionID,
			ServerCID: result.ServerCID, ClientCID: result.ClientCID,
		},
		Verdicts: verdicts(sc.ACIDs, sc.Expectations, native, agent, missingSources),
		Audio: AudioInfo{
			Input:    AudioRef{Label: "Input WAV (what the call played)", URL: wavIn.URL, DurationMs: wavIn.DurationMs},
			Output:   AudioRef{Label: "twoway recording (-out)", URL: wavOut.URL, DurationMs: wavOut.DurationMs},
			Channels: ch,
		},
		Turns:  turns,
		Native: native,
		Agent:  agent,
		Panels: panels,
	}
	doc.Timeline = buildTimeline(turns, max(wavIn.DurationMs, wavOut.DurationMs))
	doc.Classification = classify(result, route, missingSources, native, agent)
	doc.Overall = overall(doc)
	for _, s := range Sources {
		doc.Artifacts = append(doc.Artifacts, ArtifactLink{Source: s, URL: art[s].URL, Produced: len(art[s].Body) > 0})
	}
	return doc, nil
}

// missingSet lists, in display order, the sources the driver reported missing
// plus the ones whose artifact is absent while a native test reads them.
func missingSet(reported []string, native []NativeResult, absent map[string]bool) []string {
	set := map[string]bool{}
	for _, s := range reported {
		set[strings.ToUpper(s)] = true
	}
	for _, n := range native {
		if absent[n.Source] {
			set[n.Source] = true
		}
	}
	var out []string
	for _, s := range Sources {
		if set[s] {
			out = append(out, s)
			delete(set, s)
		}
	}
	rest := make([]string, 0, len(set))
	for s := range set {
		rest = append(rest, s)
	}
	sort.Strings(rest)
	return append(out, rest...)
}

func classify(result VoiceRunResult, route string, missing []string, native []NativeResult, agent []AgentResult) Classification {
	if len(missing) > 0 {
		parts := make([]string, len(missing))
		for i, s := range missing {
			parts[i] = s + " " + notProduced(s, route)
		}
		return Classification{Class: ClassEnvironment, Reason: strings.Join(parts, "; ")}
	}
	if result.Classification != "" {
		return Classification{Class: rs(result.Classification)}
	}
	for _, n := range native {
		if failed(n.Status) {
			return Classification{Class: ClassProduct, Reason: "assertion failed with every artifact present"}
		}
	}
	for _, a := range agent {
		if failed(a.Status) {
			return Classification{Class: ClassProduct, Reason: "assertion failed with every artifact present"}
		}
	}
	return Classification{Class: ClassPass}
}

func failed(status string) bool { return status == StatusFail || status == StatusErr }

// verdicts derives one status per acceptance criterion from the results that
// carry its id: any failure fails it, any skipped test or a criterion no test
// reached makes it a risk, otherwise it passes. A native test that reads a
// source that was never produced cannot fail the criterion; it is a risk.
func verdicts(scenarioACs []string, exps []common.VoiceExpectation, native []NativeResult, agent []AgentResult, missing []string) []Verdict {
	type tally struct{ tests, failed, notPassed int }
	by := map[string]*tally{}
	var order []string
	touch := func(id string) *tally {
		if by[id] == nil {
			by[id] = &tally{}
			order = append(order, id)
		}
		return by[id]
	}
	for _, id := range scenarioACs {
		touch(id)
	}
	add := func(id, status string) {
		if id == "" {
			return
		}
		t := touch(id)
		t.tests++
		switch {
		case failed(status):
			t.failed++
		case status != StatusPass:
			t.notPassed++
		}
	}
	for _, n := range native {
		status := n.Status
		if failed(status) && slices.Contains(missing, n.Source) {
			status = StatusSkip
		}
		add(n.ACID, status)
	}
	for _, a := range agent {
		add(a.ACID, a.Status)
	}
	for _, e := range exps {
		if e.ACID != "" {
			touch(e.ACID)
		}
	}
	out := make([]Verdict, 0, len(order))
	for _, id := range order {
		t := by[id]
		status := StatusPass
		switch {
		case t.failed > 0:
			status = StatusFail
		case t.tests == 0 || t.notPassed > 0:
			status = StatusRisk
		}
		out = append(out, Verdict{ACID: id, Status: status, Tests: t.tests, Failed: t.failed})
	}
	return out
}

// overall is fail when a criterion failed or the run is a product failure,
// risk when it is an environment problem or a criterion is unproven, else pass.
func overall(d Document) string {
	status := StatusPass
	if d.Classification.Class == ClassEnvironment {
		status = StatusRisk
	}
	for _, v := range d.Verdicts {
		switch v.Status {
		case StatusFail:
			return StatusFail
		case StatusRisk:
			status = StatusRisk
		}
	}
	if d.Classification.Class == ClassProduct {
		return StatusFail
	}
	return status
}
