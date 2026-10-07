package voice

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
)

const (
	voiceSampleRate = 8000
	packetMs        = 20
	ticketPrefix    = "voice:"
)

// Lint levels in the compile response.
const (
	levelError   = "error"
	levelWarning = "warning"
)

type lintItem struct {
	Level   string `json:"level"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type compileResponse struct {
	WavKey       string     `json:"wavKey"`
	TemplateKey  string     `json:"templateKey"`
	Lint         []lintItem `json:"lint"`
	AudioLength  float64    `json:"audioLength"`
	AudioPackets int        `json:"audioPackets"`
}

type lintBody struct {
	Code    string     `json:"code"`
	Message string     `json:"message"`
	Lint    []lintItem `json:"lint"`
}

// compileScenario renders the turns to speech, mixes the call WAV, compiles and
// lints the twoway template and stores both under the project. A template with
// lint errors is not stored.
func (h *handlers) compileScenario(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	s, err := h.scenario(r)
	if err != nil {
		return err
	}
	if s.Status == string(scenario.StatusNeedsRoute) {
		return apiErr(http.StatusUnprocessableEntity, CodeNeedsRoute, "the scenario has no route yet; answer its route request first")
	}
	if err := h.requireRoute(r, s.ProjectID, s.Route); err != nil {
		return err
	}
	c := h.cfg
	if c.Synthesizer == nil || c.Mixer == nil || c.Compiler == nil || c.Objects == nil {
		return notImplemented("compile")
	}

	wav, err := h.mix(ctx, s)
	if err != nil {
		return err
	}
	meta := common.WavMeta{
		Filename:  s.ID + ".wav",
		LengthSec: float64(wav.DurationMs) / 1000,
		Packets:   int(math.Ceil(float64(wav.DurationMs) / packetMs)),
	}
	sources, err := h.store.ListSources(ctx, s.ProjectID)
	if err != nil {
		return err
	}
	registry := make([]common.ArtifactSource, 0, len(sources))
	for _, src := range sources {
		registry = append(registry, common.ArtifactSource{Name: src.Source, WellKnownPaths: src.WellKnownPaths})
	}
	tl := s.Timeline
	tl.ID = s.ID
	tpl, report, err := c.Compiler.Compile(ctx, tl, meta, registry)
	if err != nil {
		return fmt.Errorf("compile scenario %s: %w", s.ID, err)
	}
	lint := lintItems(report)
	if hasError(lint) {
		return &bodyError{status: http.StatusUnprocessableEntity, body: lintBody{
			Code: CodeLintFailed, Message: "the compiled template has lint errors", Lint: lint,
		}}
	}

	rawTpl, err := json.MarshalIndent(tpl, "", "  ")
	if err != nil {
		return fmt.Errorf("encode template of %s: %w", s.ID, err)
	}
	wavKey := objectKey(s, "scenario.wav")
	tplKey := objectKey(s, "template.json")
	if _, err := c.Objects.Put(ctx, wavKey, bytes.NewReader(wav.Data), int64(len(wav.Data)), "audio/wav"); err != nil {
		return fmt.Errorf("store WAV of %s: %w", s.ID, err)
	}
	if _, err := c.Objects.Put(ctx, tplKey, bytes.NewReader(rawTpl), int64(len(rawTpl)), "application/json"); err != nil {
		return fmt.Errorf("store template of %s: %w", s.ID, err)
	}
	s.WavKey, s.TemplateKey, s.Status = wavKey, tplKey, StatusCompiled
	if err := h.store.UpdateScenario(ctx, s); err != nil {
		return storeErr(err, "scenario")
	}
	return httpx.WriteJSON(w, http.StatusOK, compileResponse{
		WavKey: wavKey, TemplateKey: tplKey, Lint: lint, AudioLength: meta.LengthSec, AudioPackets: meta.Packets,
	})
}

// mix synthesizes every turn that has text and lays the clips out on the call WAV.
func (h *handlers) mix(ctx context.Context, s Scenario) (common.AudioClip, error) {
	clips := make([]common.AudioClip, 0, len(s.Timeline.Turns))
	for i, t := range s.Timeline.Turns {
		if strings.TrimSpace(t.Text) == "" {
			clips = append(clips, common.AudioClip{SampleRate: voiceSampleRate})
			continue
		}
		clip, err := h.cfg.Synthesizer.Synthesize(ctx, common.SynthRequest{Text: t.Text, Language: t.Lang, Voice: t.Voice, SampleRate: voiceSampleRate})
		if err != nil {
			return common.AudioClip{}, fmt.Errorf("synthesize turn %d of %s: %w", i+1, s.ID, err)
		}
		clips = append(clips, clip)
	}
	wav, err := h.cfg.Mixer.Build(ctx, s.Timeline, clips)
	if err != nil {
		return common.AudioClip{}, fmt.Errorf("mix scenario %s: %w", s.ID, err)
	}
	return wav, nil
}

func objectKey(s Scenario, name string) string {
	return "voice/" + s.ProjectID + "/" + s.ID + "/" + name
}

var ruleCode = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// lintItems turns the port's report into response items. A finding the real
// compiler wrote reads "rule: message"; one without a leading rule code is
// reported under the rule "lint".
func lintItems(rep common.LintReport) []lintItem {
	out := []lintItem{}
	add := func(level string, lines []string) {
		for _, line := range lines {
			rule, msg, ok := strings.Cut(line, ": ")
			if !ok || !ruleCode.MatchString(rule) {
				rule, msg = "lint", line
			}
			out = append(out, lintItem{Level: level, Rule: rule, Message: msg})
		}
	}
	add(levelError, rep.Errors)
	add(levelWarning, rep.Warnings)
	for _, u := range rep.Unexpressible {
		out = append(out, lintItem{Level: levelWarning, Rule: "unexpressible", Message: u})
	}
	return out
}

func hasError(items []lintItem) bool {
	for _, it := range items {
		if it.Level == levelError {
			return true
		}
	}
	return false
}

type runBody struct {
	RunID     string `json:"runId"`
	TicketRef string `json:"ticketRef"`
}

type runResponse struct {
	RunID      string `json:"runId"`
	ScenarioID string `json:"scenarioId"`
	TicketRef  string `json:"ticketRef"`
	Status     string `json:"status"`
}

// runScenario starts a fresh run for the compiled scenario, or with a body
// {runId, ticketRef} attaches the scenario to a run of that ticket that
// already exists. The run's ticket is voice:<scenarioId> unless attaching.
func (h *handlers) runScenario(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	s, err := h.scenario(r)
	if err != nil {
		return err
	}
	if h.cfg.Runs == nil {
		return notImplemented("run")
	}
	body, err := readOptionalBody(r)
	if err != nil {
		return err
	}
	if s.WavKey == "" || s.TemplateKey == "" {
		return apiErr(http.StatusConflict, CodeNotCompiled, "compile the scenario before running it")
	}

	var run common.Run
	if body.RunID != "" {
		run, err = h.attach(r, s, body)
	} else {
		run, err = h.cfg.Runs.Start(ctx, s.ProjectID, common.RunRequest{
			TicketRef: ticketPrefix + s.ID, Trigger: common.TriggerManual, Mode: common.RunModeFresh,
			Caller: common.CallerServer, IdempotencyKey: r.Header.Get("Idempotency-Key"),
		})
	}
	switch {
	case errors.Is(err, ports.ErrLocked):
		return apiErr(http.StatusConflict, CodeRunLocked, "the scenario already has a run in flight")
	case errors.Is(err, ports.ErrConflict):
		return httpx.Conflict(err.Error())
	case errors.Is(err, ports.ErrInvalid):
		return httpx.BadRequest(err.Error())
	case err != nil:
		return err
	}

	s.LastRunID, s.Status = run.ID, StatusRun
	if err := h.store.UpdateScenario(ctx, s); err != nil {
		return storeErr(err, "scenario")
	}
	return httpx.WriteJSON(w, http.StatusAccepted, runResponse{RunID: run.ID, ScenarioID: s.ID, TicketRef: run.TicketRef, Status: string(run.Status)})
}

// attach finds body.RunID among the runs of body.TicketRef.
func (h *handlers) attach(r *http.Request, s Scenario, body runBody) (common.Run, error) {
	if body.TicketRef == "" {
		return common.Run{}, httpx.BadRequest("ticketRef is required with runId")
	}
	runs, err := h.cfg.Runs.History(r.Context(), s.ProjectID, body.TicketRef)
	if err != nil {
		return common.Run{}, err
	}
	for _, run := range runs {
		if run.ID == body.RunID {
			return run, nil
		}
	}
	return common.Run{}, apiErr(http.StatusNotFound, CodeRunNotFound, "run "+body.RunID+" is not a run of "+body.TicketRef)
}

// readOptionalBody decodes a JSON body that may be absent.
func readOptionalBody(r *http.Request) (runBody, error) {
	var body runBody
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil || len(raw) > maxBodyBytes {
		return body, httpx.BadRequest("request body could not be read")
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return body, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		return body, httpx.BadRequest("request body must be {runId, ticketRef} or empty")
	}
	return body, nil
}

// replayScenario serves the replay page of the last run with the content
// security policy and nonce the renderer chose.
func (h *handlers) replayScenario(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scenario(r)
	if err != nil {
		return err
	}
	if h.cfg.Replay == nil {
		return notImplemented("replay")
	}
	out, err := h.cfg.Replay.Replay(r.Context(), s.ProjectID, s)
	switch {
	case errors.Is(err, ports.ErrNotFound):
		return apiErr(http.StatusNotFound, CodeNoReplay, "the scenario has no finished run to replay")
	case err != nil:
		return err
	}
	for k, vs := range out.Headers() {
		w.Header()[k] = vs
	}
	w.WriteHeader(http.StatusOK)
	_, err = io.WriteString(w, out.HTML)
	return err
}

type promoteResponse struct {
	PRURL string `json:"prUrl"`
}

// promoteScenario opens the suite-promotion pull request for a compiled scenario.
func (h *handlers) promoteScenario(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	s, err := h.scenario(r)
	if err != nil {
		return err
	}
	if h.cfg.Promoter == nil {
		return notImplemented("promote")
	}
	if s.WavKey == "" || s.TemplateKey == "" {
		return apiErr(http.StatusConflict, CodeNotCompiled, "compile the scenario before promoting it")
	}
	url, err := h.cfg.Promoter.Promote(ctx, Promotion{ProjectID: s.ProjectID, Scenario: s, WavKey: s.WavKey, TemplateKey: s.TemplateKey})
	if err != nil {
		return err
	}
	s.Status = StatusPromoted
	if err := h.store.UpdateScenario(ctx, s); err != nil {
		return storeErr(err, "scenario")
	}
	return httpx.WriteJSON(w, http.StatusCreated, promoteResponse{PRURL: url})
}
