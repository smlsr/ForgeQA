package voice

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

// Lint levels in the compile response.
const (
	LevelError   = "error"
	LevelWarning = "warning"
)

const (
	sampleRate  = 8000
	packetMs    = 20
	ruleLint    = "lint"
	ruleUnexpr  = "unexpressible"
	runTicketNS = "voice:"
)

// LintFinding is one entry of the compile response's lint list.
type LintFinding struct {
	Level   string `json:"level"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

// CompileResult is the body of a successful compile.
type CompileResult struct {
	WavKey       string        `json:"wavKey"`
	TemplateKey  string        `json:"templateKey"`
	Lint         []LintFinding `json:"lint"`
	AudioLength  float64       `json:"audioLength"`
	AudioPackets int           `json:"audioPackets"`
}

type lintFailedBody struct {
	Code    string        `json:"code"`
	Message string        `json:"message"`
	Lint    []LintFinding `json:"lint"`
}

var ruleShape = regexp.MustCompile(`^([a-z][a-z0-9_]*): (.*)$`)

// lintFindings flattens the compiler's report. The twoway compiler writes a
// finding as "rule: message (hint)"; text without a rule prefix is filed under
// the rule "lint".
func lintFindings(rep common.LintReport) []LintFinding {
	out := []LintFinding{}
	add := func(level string, texts []string, defaultRule string) {
		for _, t := range texts {
			rule, msg := defaultRule, t
			if m := ruleShape.FindStringSubmatch(t); m != nil {
				rule, msg = m[1], m[2]
			}
			out = append(out, LintFinding{Level: level, Rule: rule, Message: msg})
		}
	}
	add(LevelError, rep.Errors, ruleLint)
	add(LevelWarning, rep.Warnings, ruleLint)
	for _, u := range rep.Unexpressible {
		out = append(out, LintFinding{Level: LevelWarning, Rule: ruleUnexpr, Message: u})
	}
	return out
}

func objectKey(projectID, scenarioID, name string) string {
	return "voice/" + projectID + "/" + scenarioID + "/" + name
}

func (a *API) compileScenario(w http.ResponseWriter, r *http.Request) error {
	c := a.cfg
	if c.Compiler == nil || c.Synthesizer == nil || c.Mixer == nil || c.Objects == nil {
		return notImplemented("compile")
	}
	sc, err := a.load(r)
	if err != nil {
		return err
	}
	ctx, projectID := r.Context(), c.Project(r.Context())
	routes, err := c.Store.ListRoutes(ctx, projectID)
	if err != nil {
		return err
	}
	if !hasRoute(routes, sc.Route) {
		return unknownRoute(sc.Route)
	}
	sources, err := c.Store.ListArtifactSources(ctx, projectID)
	if err != nil {
		return err
	}
	registry := make([]common.ArtifactSource, len(sources))
	for i, s := range sources {
		paths := make([]string, len(s.WellKnownPaths))
		for j, p := range s.WellKnownPaths {
			paths[j] = p.Path
		}
		registry[i] = common.ArtifactSource{Name: s.Source, WellKnownPaths: paths}
	}

	wav, err := a.mix(ctx, sc.Timeline)
	if err != nil {
		return err
	}
	meta := common.WavMeta{Filename: sc.ID + ".wav", LengthSec: float64(wav.DurationMs) / 1000, Packets: int(wav.DurationMs / packetMs)}
	tpl, rep, err := c.Compiler.Compile(ctx, sc.Timeline, meta, registry)
	if err != nil {
		return a.portErr(err)
	}
	lint := lintFindings(rep)
	if len(rep.Errors) > 0 {
		return httpx.WriteJSON(w, http.StatusUnprocessableEntity, lintFailedBody{
			Code: CodeLintFailed, Message: "the compiled template has lint errors", Lint: lint,
		})
	}

	tplBytes, err := json.MarshalIndent(tpl, "", "  ")
	if err != nil {
		return err
	}
	wavKey := objectKey(projectID, sc.ID, sc.ID+".wav")
	tplKey := objectKey(projectID, sc.ID, sc.ID+".template.json")
	if _, err := c.Objects.Put(ctx, wavKey, bytes.NewReader(wav.Data), int64(len(wav.Data)), "audio/wav"); err != nil {
		return err
	}
	if _, err := c.Objects.Put(ctx, tplKey, bytes.NewReader(tplBytes), int64(len(tplBytes)), "application/json"); err != nil {
		return err
	}
	sc.Status, sc.WavKey, sc.TemplateKey = StatusCompiled, wavKey, tplKey
	if err := c.Store.UpdateScenario(ctx, projectID, sc); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return httpx.NotFound("scenario not found")
		}
		return err
	}
	l := log.FromCtx(ctx)
	l.Info().Str("module", "voice").Str("scenario_id", sc.ID).Int("lint_findings", len(lint)).Msg("voice_scenario_compiled")
	return httpx.WriteJSON(w, http.StatusOK, CompileResult{
		WavKey: wavKey, TemplateKey: tplKey, Lint: lint, AudioLength: meta.LengthSec, AudioPackets: meta.Packets,
	})
}

// mix speaks every turn and lays the clips out on the two channels.
func (a *API) mix(ctx context.Context, tl common.VoiceScenario) (common.AudioClip, error) {
	clips := make([]common.AudioClip, 0, len(tl.Turns))
	for _, t := range tl.Turns {
		clip, err := a.cfg.Synthesizer.Synthesize(ctx, common.SynthRequest{Text: t.Text, Language: t.Lang, Voice: t.Voice, SampleRate: sampleRate})
		if err != nil {
			return common.AudioClip{}, a.portErr(err)
		}
		clips = append(clips, clip)
	}
	wav, err := a.cfg.Mixer.Build(ctx, tl, clips)
	if err != nil {
		return common.AudioClip{}, a.portErr(err)
	}
	return wav, nil
}

// portErr maps the errors every port shares onto API errors; anything else is
// an internal error.
func (a *API) portErr(err error) error {
	switch {
	case errors.Is(err, ports.ErrInvalid):
		return httpx.Unprocessable(err.Error())
	case errors.Is(err, ports.ErrNotFound):
		return httpx.NotFound("not found")
	case errors.Is(err, ports.ErrConflict), errors.Is(err, ports.ErrLocked):
		return httpx.Conflict(err.Error())
	}
	return err
}

type runBody struct {
	RunID string `json:"runId"`
}

type runReply struct {
	RunID      string `json:"runId"`
	Status     string `json:"status"`
	ScenarioID string `json:"scenarioId"`
}

// runScenario starts a fresh run for the scenario, or attaches the scenario to
// the run named in the body. common.RunOptions has no voiceScenarioId, so the
// run's ticket reference is "voice:<scenario id>", which the pipeline reads.
func (a *API) runScenario(w http.ResponseWriter, r *http.Request) error {
	c := a.cfg
	if c.Runs == nil {
		return notImplemented("run")
	}
	sc, err := a.load(r)
	if err != nil {
		return err
	}
	var body runBody
	if r.ContentLength != 0 {
		if err := httpx.DecodeJSON(r, &body, maxBodyBytes, httpx.Strict()); err != nil {
			return err
		}
	}
	if sc.Status == StatusDraft || sc.TemplateKey == "" {
		return apiErr(http.StatusConflict, CodeNotCompiled, "compile the scenario before running it")
	}
	ctx, projectID := r.Context(), c.Project(r.Context())
	reply := runReply{ScenarioID: sc.ID}
	if body.RunID != "" {
		reply.RunID, reply.Status = body.RunID, "attached"
	} else {
		claims, _ := c.Claims(ctx)
		run, err := c.Runs.Start(ctx, projectID, common.RunRequest{
			TicketRef: runTicketNS + sc.ID, Trigger: common.TriggerManual, Mode: common.RunModeFresh, Caller: common.CallerServer,
			IdempotencyKey: idempotencyKey(r),
		})
		if err != nil {
			return a.portErr(err)
		}
		reply.RunID, reply.Status = run.ID, string(run.Status)
		l := log.FromCtx(ctx)
		l.Info().Str("module", "voice").Str("scenario_id", sc.ID).Str("run_id", run.ID).Str("actor", claims.Subject).Msg("voice_run_started")
	}
	sc.LastRunID = reply.RunID
	if sc.Status != StatusPromoted {
		sc.Status = StatusRun
	}
	if err := c.Store.UpdateScenario(ctx, projectID, sc); err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusAccepted, reply)
}

func idempotencyKey(r *http.Request) string {
	return strings.TrimSpace(r.Header.Get("Idempotency-Key"))
}

// replayScenario serves the replay page of the scenario's last call with a
// strict Content-Security-Policy: scripts and styles run only with the
// per-response nonce, which renderers read with NonceFrom.
func (a *API) replayScenario(w http.ResponseWriter, r *http.Request) error {
	c := a.cfg
	if c.Replay == nil || c.Results == nil {
		return notImplemented("replay")
	}
	sc, err := a.load(r)
	if err != nil {
		return err
	}
	ctx := r.Context()
	result, err := c.Results.Result(ctx, c.Project(ctx), sc.ID)
	if errors.Is(err, ports.ErrNotFound) {
		return apiErr(http.StatusNotFound, CodeNoResult, "the scenario has no call to replay yet")
	}
	if err != nil {
		return err
	}
	nonce, err := newNonce()
	if err != nil {
		return err
	}
	page, err := c.Replay.Render(WithNonce(ctx, nonce), result)
	if err != nil {
		return a.portErr(err)
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", contentSecurityPolicy(nonce))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(page))
	return nil
}

type nonceKey struct{}

// WithNonce returns ctx carrying the CSP nonce of the replay response.
func WithNonce(ctx context.Context, nonce string) context.Context {
	return context.WithValue(ctx, nonceKey{}, nonce)
}

// NonceFrom returns the CSP nonce of the response being rendered, or "".
func NonceFrom(ctx context.Context) string {
	n, _ := ctx.Value(nonceKey{}).(string)
	return n
}

func newNonce() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("voice: draw nonce: %w", err)
	}
	return base64.RawStdEncoding.EncodeToString(b[:]), nil
}

func contentSecurityPolicy(nonce string) string {
	return "default-src 'none'; script-src 'nonce-" + nonce + "'; style-src 'nonce-" + nonce +
		"'; img-src data:; media-src https: blob:; connect-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}

type promoteReply struct {
	PRURL string `json:"prUrl"`
}

// promoteScenario opens the pull request that adds the compiled template and
// WAV to the repository under test.
func (a *API) promoteScenario(w http.ResponseWriter, r *http.Request) error {
	c := a.cfg
	if c.Promoter == nil {
		return notImplemented("promote")
	}
	sc, err := a.load(r)
	if err != nil {
		return err
	}
	if sc.TemplateKey == "" || sc.WavKey == "" {
		return apiErr(http.StatusConflict, CodeNotCompiled, "compile the scenario before promoting it")
	}
	ctx, projectID := r.Context(), c.Project(r.Context())
	url, err := c.Promoter.Promote(ctx, PromoteRequest{ProjectID: projectID, Scenario: sc})
	if err != nil {
		return a.portErr(err)
	}
	sc.Status = StatusPromoted
	if err := c.Store.UpdateScenario(ctx, projectID, sc); err != nil {
		return err
	}
	l := log.FromCtx(ctx)
	l.Info().Str("module", "voice").Str("scenario_id", sc.ID).Msg("voice_scenario_promoted")
	return httpx.WriteJSON(w, http.StatusCreated, promoteReply{PRURL: url})
}

// ObjectResults reads the twoway result of a scenario's last call from the
// object store, where the voice stage writes it as
// voice/<project>/<scenario>/result.json.
type ObjectResults struct{ Objects ports.ObjectStore }

var _ ResultSource = ObjectResults{}

// Result implements ResultSource.
func (o ObjectResults) Result(ctx context.Context, projectID, scenarioID string) (common.TwowayRunResult, error) {
	rc, _, err := o.Objects.Get(ctx, objectKey(projectID, scenarioID, "result.json"))
	if err != nil {
		return common.TwowayRunResult{}, err
	}
	defer func() { _ = rc.Close() }()
	var res common.TwowayRunResult
	if err := json.NewDecoder(rc).Decode(&res); err != nil {
		return common.TwowayRunResult{}, fmt.Errorf("voice: read call result: %w", err)
	}
	return res, nil
}
