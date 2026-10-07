package scenario

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/ids"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/schemas"
	voicescenario "bitbucket.org/ttec-digital-ip/hos-forgeqa/skills/roles/qa/voice-scenario"
)

const (
	// VoiceSkillKey is the skill whose steps become voice cases.
	VoiceSkillKey = "twoway-voice-e2e"
	// ModelLogical is the logical model the writer calls.
	ModelLogical = "qa-voice-writer"

	defaultGapMs          = 600
	defaultHangupOffsetMs = 500
)

// ErrInvalidDraft means the model's scenario is unusable: it did not parse, or
// the scenario built from it fails Validate or the schema.
var ErrInvalidDraft = errors.New("scenario: invalid draft from the model")

// Case is one voice case: the criteria it proves and its English steps.
type Case struct {
	ID    string
	ACIDs []string
	Steps []common.Step
}

// CasesFromSteps groups the steps proved by the twoway-voice-e2e skill into
// voice cases. A step id of the form <case>.<n> belongs to case <case>; a step
// id without a dot is its own case. Cases keep the order of their first step.
func CasesFromSteps(set common.TestStepSet) []Case {
	var order []string
	byID := map[string]*Case{}
	for _, st := range set.Steps {
		if !provedByVoice(st) {
			continue
		}
		id := st.ID
		if i := strings.LastIndex(id, "."); i > 0 {
			id = id[:i]
		}
		c, ok := byID[id]
		if !ok {
			c = &Case{ID: id}
			byID[id] = c
			order = append(order, id)
		}
		c.Steps = append(c.Steps, st)
		if st.ACID != "" && !contains(c.ACIDs, st.ACID) {
			c.ACIDs = append(c.ACIDs, st.ACID)
		}
	}
	out := make([]Case, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out
}

func provedByVoice(st common.Step) bool {
	return contains(st.ProvedBy, VoiceSkillKey)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// Writer produces scenarios from voice cases. Models, ProjectID and Store are
// the only required fields besides the routes passed to Write.
type Writer struct {
	Models ports.Models
	// Store persists each scenario; nil skips persistence.
	Store Store
	// ProjectID owns the persisted scenarios.
	ProjectID string
	// RunID is passed to the model router for the ledger.
	RunID string
	// Prompt overrides the embedded qa-voice-writer prompt.
	Prompt string
	// Env is the environment routes must be enabled in; empty means ci.
	Env string
	// AllowCostly admits high-cost routes.
	AllowCostly bool
}

// Write writes one scenario per voice case. For each case it asks qa-voice-writer
// for turns and expectations, hardens the expectations for ASR variation,
// selects a route offering the features and languages the case implies, and
// saves the scenario as a draft. When no route fits, the scenario has status
// needs_route and a route request, and the writer leaves it uncompiled.
// memory entries outside the active voice section are ignored. The returned
// scenarios are in the order of cases.
func (w *Writer) Write(ctx context.Context, ticket common.Ticket, cases []Case, brief common.CodeBrief, memory []common.MemoryEntry, routes []Route) ([]VoiceScenario, error) {
	if w.Models == nil {
		return nil, fmt.Errorf("%w: writer has no models", ports.ErrInvalid)
	}
	if w.Store != nil && w.ProjectID == "" {
		return nil, fmt.Errorf("%w: writer has a store but no project id", ports.ErrInvalid)
	}
	out := make([]VoiceScenario, 0, len(cases))
	for _, c := range cases {
		s, err := w.writeCase(ctx, ticket, c, brief, memory, routes)
		if err != nil {
			return out, fmt.Errorf("voice case %s: %w", c.ID, err)
		}
		out = append(out, s)
	}
	return out, nil
}

func (w *Writer) writeCase(ctx context.Context, ticket common.Ticket, c Case, brief common.CodeBrief, memory []common.MemoryEntry, routes []Route) (VoiceScenario, error) {
	req, err := w.Request(ticket, c, brief, memory, routes)
	if err != nil {
		return VoiceScenario{}, err
	}
	resp, err := w.Models.Complete(ctx, req)
	if err != nil {
		return VoiceScenario{}, fmt.Errorf("qa-voice-writer: %w", err)
	}
	d, err := parseDraft(resp)
	if err != nil {
		return VoiceScenario{}, err
	}
	s := w.build(ticket, c, d)
	if err := w.chooseRoute(&s, ticket, c, d, routes); err != nil {
		return VoiceScenario{}, err
	}
	if rep := Validate(s); !rep.OK() {
		return VoiceScenario{}, fmt.Errorf("%w: %v", ErrInvalidDraft, rep.Err())
	}
	if err := ValidateSchema(s.Timeline()); err != nil {
		return VoiceScenario{}, fmt.Errorf("%w: %v", ErrInvalidDraft, err)
	}
	if err := w.save(ctx, s); err != nil {
		return VoiceScenario{}, err
	}
	return s, nil
}

// draft is what the model returns: a scenario body plus the route features it needs.
type draft struct {
	common.VoiceScenario
	Features []string `json:"features,omitempty"`
}

var fence = regexp.MustCompile("(?s)^```[a-zA-Z]*\\s*(.*?)\\s*```$")

func parseDraft(resp common.ModelResponse) (draft, error) {
	raw := resp.JSON
	if len(raw) == 0 {
		raw = json.RawMessage(strings.TrimSpace(resp.Text))
		if m := fence.FindSubmatch(raw); m != nil {
			raw = m[1]
		}
	}
	var d draft
	if err := json.Unmarshal(raw, &d); err != nil {
		return draft{}, fmt.Errorf("%w: %v", ErrInvalidDraft, err)
	}
	if len(d.Turns) == 0 {
		return draft{}, fmt.Errorf("%w: no turns", ErrInvalidDraft)
	}
	return d, nil
}

// build turns a draft into a scenario body. Everything the writer owns (id,
// acIds, route, audio, defaults) is set here; the model's route is ignored.
func (w *Writer) build(ticket common.Ticket, c Case, d draft) VoiceScenario {
	tl := d.VoiceScenario
	tl.ID = ids.New()
	tl.Route = ""
	tl.ACIDs = sortedUnique(c.ACIDs)
	if strings.TrimSpace(tl.Name) == "" {
		tl.Name = strings.ToLower(strings.TrimSpace(ticket.Key + "-" + c.ID))
	}
	for i := range tl.Turns {
		t := &tl.Turns[i]
		t.Party = strings.ToLower(strings.TrimSpace(t.Party))
		t.Lang = strings.TrimSpace(t.Lang)
		t.Text = strings.TrimSpace(t.Text)
		if t.GapMs == 0 && t.StartMs == 0 && i > 0 && !t.Overlap {
			t.GapMs = defaultGapMs
		}
	}
	if tl.Languages == nil {
		tl.Languages = &common.VoiceLanguages{Caller: firstLang(tl.Turns, "caller"), Agent: firstLang(tl.Turns, "agent")}
	}
	tl.Expectations = w.expectations(c, tl.Expectations)
	return VoiceScenario{VoiceScenario: tl, Status: StatusDraft}
}

func firstLang(turns []common.VoiceTurn, party string) string {
	for _, t := range turns {
		if t.Party == party {
			return t.Lang
		}
	}
	return ""
}

// expectations hardens the model's TRANSCRIPT expectations, fills a missing
// acId when the case proves exactly one criterion, and adds a ContainsAnyI
// expectation for every amount named in an expected result that has none.
func (w *Writer) expectations(c Case, in []common.VoiceExpectation) []common.VoiceExpectation {
	out := make([]common.VoiceExpectation, 0, len(in))
	for _, e := range in {
		if e.ACID == "" && len(c.ACIDs) == 1 {
			e.ACID = c.ACIDs[0]
		}
		out = append(out, hardenTranscript(e))
	}
	for _, st := range c.Steps {
		for _, amount := range amountRe.FindAllString(st.Expected, -1) {
			if coversAmount(out, st.ACID, amount) {
				continue
			}
			out = append(out, amountExpectations(st.ACID, amount)...)
		}
	}
	return out
}

// chooseRoute sets Route and RouteReason, or the needs_route status and request.
func (w *Writer) chooseRoute(s *VoiceScenario, ticket common.Ticket, c Case, d draft, routes []Route) error {
	need := Need{
		Features:  mergeSorted(DetectFeatures(caseText(ticket, c)...), d.Features),
		Languages: turnLanguages(s.Turns),
	}
	route, reason, err := SelectRoute(routes, need, SelectOptions{Env: w.Env, AllowCostly: w.AllowCostly})
	if err == nil {
		s.Route = route.Dest
		s.RouteReason = reason
		s.Audio = defaultAudio(route)
		return nil
	}
	if !errors.Is(err, ports.ErrNoRoute) {
		return err
	}
	s.Status = StatusNeedsRoute
	s.RouteReason = reason
	s.Audio = defaultAudio(Route{})
	s.RouteRequest = &RouteRequest{
		Dest:      requestDest(need.Features),
		Features:  need.Features,
		Languages: need.Languages,
		Reason:    reason,
	}
	return nil
}

func defaultAudio(r Route) *common.VoiceAudio {
	lead := r.GreetingLeadInMs
	if lead <= 0 {
		lead = DefaultLeadInMs
	}
	return &common.VoiceAudio{
		SampleRate:     8000,
		Channels:       common.VoiceChannels{Caller: "L", Agent: "R"},
		Codec:          "pcmu",
		LeadInMs:       lead,
		HangupOffsetMs: defaultHangupOffsetMs,
	}
}

func requestDest(features []string) string {
	if len(features) == 0 {
		return "12345"
	}
	return "12345-" + strings.Join(features, "-")
}

// caseText is every text a feature may be named in: the ticket summary, the
// criteria of this case and its steps.
func caseText(ticket common.Ticket, c Case) []string {
	texts := []string{ticket.Summary}
	for _, ac := range ticket.AcceptanceCriteria {
		if contains(c.ACIDs, ac.ID) {
			texts = append(texts, ac.Text)
		}
	}
	for _, st := range c.Steps {
		texts = append(texts, st.Action, st.Expected, st.Data)
	}
	return texts
}

func turnLanguages(turns []common.VoiceTurn) []string {
	set := map[string]bool{}
	for _, t := range turns {
		if p := primaryLang(t.Lang); p != "" {
			set[p] = true
		}
	}
	return sortedKeys(set)
}

func sortedUnique(in []string) []string {
	set := map[string]bool{}
	for _, s := range in {
		set[s] = true
	}
	return sortedKeys(set)
}

func (w *Writer) save(ctx context.Context, s VoiceScenario) error {
	if w.Store == nil {
		return nil
	}
	body, err := json.Marshal(s.Timeline())
	if err != nil {
		return fmt.Errorf("scenario: marshal timeline: %w", err)
	}
	return w.Store.Save(ctx, Record{
		ID:        s.ID,
		ProjectID: w.ProjectID,
		Name:      s.Name,
		Route:     s.Route,
		Status:    s.Status,
		Timeline:  body,
	})
}

// Request builds the model request for one case. It is exported so tests and
// the eval runner can compute the prompt hash of a mock reply.
func (w *Writer) Request(ticket common.Ticket, c Case, brief common.CodeBrief, memory []common.MemoryEntry, routes []Route) (common.ModelRequest, error) {
	prompt := w.Prompt
	if prompt == "" {
		prompt = voicescenario.Prompt
	}
	msg, err := json.Marshal(promptInput(ticket, c, brief, memory, routes))
	if err != nil {
		return common.ModelRequest{}, fmt.Errorf("scenario: marshal prompt input: %w", err)
	}
	schemaBody, err := schemas.FS.ReadFile(SchemaName + ".json")
	if err != nil {
		return common.ModelRequest{}, fmt.Errorf("scenario: read schema: %w", err)
	}
	schema := string(schemaBody)
	return common.ModelRequest{
		Logical:    ModelLogical,
		System:     prompt,
		Messages:   []common.ModelMessage{{Role: "user", Content: string(msg)}},
		JSONSchema: &schema,
		RunID:      w.RunID,
		Stage:      common.StageS06,
	}, nil
}

type routeView struct {
	Dest      string   `json:"dest"`
	Features  []string `json:"features"`
	Languages []string `json:"languages"`
	CostClass string   `json:"costClass"`
}

type stepView struct {
	ID       string `json:"id"`
	ACID     string `json:"acId"`
	Action   string `json:"action"`
	Expected string `json:"expected"`
	Data     string `json:"data,omitempty"`
}

func promptInput(ticket common.Ticket, c Case, brief common.CodeBrief, memory []common.MemoryEntry, routes []Route) map[string]any {
	var acs []map[string]string
	for _, ac := range ticket.AcceptanceCriteria {
		if contains(c.ACIDs, ac.ID) {
			acs = append(acs, map[string]string{"id": ac.ID, "text": ac.Text})
		}
	}
	steps := make([]stepView, len(c.Steps))
	for i, st := range c.Steps {
		steps[i] = stepView{ID: st.ID, ACID: st.ACID, Action: st.Action, Expected: st.Expected, Data: st.Data}
	}
	var facts []string
	for _, m := range memory {
		if m.Section == common.MemorySectionVoice && m.Status == common.MemoryStatusActive {
			facts = append(facts, m.Body)
		}
	}
	views := make([]routeView, len(routes))
	for i, r := range routes {
		views[i] = routeView{Dest: r.Dest, Features: r.Features, Languages: r.Languages, CostClass: r.CostClass}
	}
	return map[string]any{
		"ticket": map[string]any{"key": ticket.Key, "summary": ticket.Summary, "acceptanceCriteria": acs},
		"case":   map[string]any{"id": c.ID, "steps": steps},
		"brief":  map[string]any{"integrations": brief.Integrations, "testingRisks": brief.TestingRisks},
		"memory": facts,
		"routes": views,
	}
}
