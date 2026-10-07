package voice

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

var idShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type issue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type invalidScenarioBody struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Issues  []issue `json:"issues,omitempty"`
}

func (a *API) listScenarios(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, next, err := a.cfg.Store.ListScenarios(r.Context(), a.cfg.Project(r.Context()), cursor, limit)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(items, next))
}

func (a *API) getScenario(w http.ResponseWriter, r *http.Request) error {
	sc, err := a.load(r)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, sc)
}

func (a *API) load(r *http.Request) (Scenario, error) {
	sc, err := a.cfg.Store.GetScenario(r.Context(), a.cfg.Project(r.Context()), chi.URLParam(r, "id"))
	if errors.Is(err, ports.ErrNotFound) {
		return Scenario{}, httpx.NotFound("scenario not found")
	}
	return sc, err
}

// readTimeline decodes and validates a scenario body: the JSON Schema, the
// rules the schema cannot say, and a route that is in the catalog.
func (a *API) readTimeline(r *http.Request) (common.VoiceScenario, error) {
	var tl common.VoiceScenario
	if err := httpx.DecodeJSON(r, &tl, maxScenarioBytes, httpx.Strict()); err != nil {
		return tl, err
	}
	if err := scenario.ValidateSchema(tl); err != nil {
		return tl, invalid(err.Error(), nil)
	}
	if rep := scenario.ValidateTimeline(tl); !rep.OK() {
		issues := make([]issue, len(rep.Errors))
		for i, e := range rep.Errors {
			issues[i] = issue{Path: e.Path, Message: e.Message}
		}
		return tl, invalid("the scenario breaks the voice scenario rules", issues)
	}
	routes, err := a.cfg.Store.ListRoutes(r.Context(), a.cfg.Project(r.Context()))
	if err != nil {
		return tl, err
	}
	if !hasRoute(routes, tl.Route) {
		return tl, unknownRoute(tl.Route)
	}
	return tl, nil
}

func hasRoute(routes []Route, dest string) bool {
	for _, rt := range routes {
		if rt.Dest == dest {
			return true
		}
	}
	return false
}

type scenarioError struct {
	body invalidScenarioBody
}

func (e *scenarioError) Error() string { return e.body.Code + ": " + e.body.Message }

func invalid(msg string, issues []issue) error {
	return &scenarioError{body: invalidScenarioBody{Code: CodeInvalidScenario, Message: msg, Issues: issues}}
}

func (a *API) createScenario(w http.ResponseWriter, r *http.Request) error {
	tl, err := a.readTimeline(r)
	if err != nil {
		return a.writeScenarioErr(w, err)
	}
	if tl.ID == "" {
		tl.ID = common.NewID()
	} else if !idShape.MatchString(tl.ID) {
		return a.writeScenarioErr(w, invalid("id may hold letters, digits, '.', '_' and '-' only", nil))
	}
	sc := Scenario{ID: tl.ID, Name: tl.Name, Route: tl.Route, Status: StatusDraft, Timeline: tl}
	projectID := a.cfg.Project(r.Context())
	if err := a.cfg.Store.CreateScenario(r.Context(), projectID, sc); err != nil {
		if errors.Is(err, ports.ErrConflict) {
			return httpx.Conflict("a scenario with this id exists")
		}
		return err
	}
	l := log.FromCtx(r.Context())
	l.Info().Str("module", "voice").Str("scenario_id", sc.ID).Str("route", sc.Route).Msg("voice_scenario_created")
	w.Header().Set("Location", "/v1/voice/scenarios/"+sc.ID)
	return httpx.WriteJSON(w, http.StatusCreated, sc)
}

func (a *API) updateScenario(w http.ResponseWriter, r *http.Request) error {
	cur, err := a.load(r)
	if err != nil {
		return err
	}
	tl, err := a.readTimeline(r)
	if err != nil {
		return a.writeScenarioErr(w, err)
	}
	if tl.ID != "" && tl.ID != cur.ID {
		return a.writeScenarioErr(w, invalid("the id of a scenario cannot change", nil))
	}
	tl.ID = cur.ID
	next := Scenario{ID: cur.ID, Name: tl.Name, Route: tl.Route, Status: StatusDraft, LastRunID: cur.LastRunID, Timeline: tl}
	if sameTimeline(cur.Timeline, tl) {
		next.Status, next.WavKey, next.TemplateKey = cur.Status, cur.WavKey, cur.TemplateKey
	}
	if err := a.cfg.Store.UpdateScenario(r.Context(), a.cfg.Project(r.Context()), next); err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			return httpx.NotFound("scenario not found")
		}
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, next)
}

func sameTimeline(a, b common.VoiceScenario) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(x, y)
}

func (a *API) deleteScenario(w http.ResponseWriter, r *http.Request) error {
	err := a.cfg.Store.DeleteScenario(r.Context(), a.cfg.Project(r.Context()), chi.URLParam(r, "id"))
	if errors.Is(err, ports.ErrNotFound) {
		return httpx.NotFound("scenario not found")
	}
	if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// writeScenarioErr answers a scenario validation error as 422 with its issues
// and passes every other error on.
func (a *API) writeScenarioErr(w http.ResponseWriter, err error) error {
	var se *scenarioError
	if errors.As(err, &se) {
		return httpx.WriteJSON(w, http.StatusUnprocessableEntity, se.body)
	}
	return err
}
