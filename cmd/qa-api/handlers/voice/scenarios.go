package voice

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/jsonschema"
)

// scenarioView is the JSON of a scenario: the timeline fields at the top level
// with the compile and run state beside them.
type scenarioView struct {
	common.VoiceScenario
	Status      string `json:"status"`
	WavKey      string `json:"wavKey,omitempty"`
	TemplateKey string `json:"templateKey,omitempty"`
	LastRunID   string `json:"lastRunId,omitempty"`
}

func viewOf(s Scenario) scenarioView {
	tl := s.Timeline
	tl.ID = s.ID
	return scenarioView{VoiceScenario: tl, Status: s.Status, WavKey: s.WavKey, TemplateKey: s.TemplateKey, LastRunID: s.LastRunID}
}

func (h *handlers) listScenarios(w http.ResponseWriter, r *http.Request) error {
	limit, cursor, err := httpx.ParsePage(r)
	if err != nil {
		return err
	}
	items, next, err := h.store.ListScenarios(r.Context(), h.cfg.Project(r.Context()), cursor, limit)
	if err != nil {
		return err
	}
	views := make([]scenarioView, 0, len(items))
	for _, s := range items {
		views = append(views, viewOf(s))
	}
	return httpx.WriteJSON(w, http.StatusOK, httpx.PageResponse(views, next))
}

func (h *handlers) getScenario(w http.ResponseWriter, r *http.Request) error {
	s, err := h.scenario(r)
	if err != nil {
		return err
	}
	return httpx.WriteJSON(w, http.StatusOK, viewOf(s))
}

func (h *handlers) createScenario(w http.ResponseWriter, r *http.Request) error {
	project := h.cfg.Project(r.Context())
	tl, err := decodeTimeline(r)
	if err != nil {
		return err
	}
	if err := h.requireRoute(r, project, tl.Route); err != nil {
		return err
	}
	s := Scenario{ID: common.NewID(), ProjectID: project, Name: tl.Name, Route: tl.Route, Status: StatusDraft, Timeline: tl}
	s.Timeline.ID = s.ID
	if err := h.store.CreateScenario(r.Context(), s); err != nil {
		return storeErr(err, "scenario")
	}
	w.Header().Set("Location", "/v1/voice/scenarios/"+s.ID)
	return httpx.WriteJSON(w, http.StatusCreated, viewOf(s))
}

// updateScenario replaces the timeline. The old compile output no longer
// matches it, so the scenario goes back to draft.
func (h *handlers) updateScenario(w http.ResponseWriter, r *http.Request) error {
	cur, err := h.scenario(r)
	if err != nil {
		return err
	}
	tl, err := decodeTimeline(r)
	if err != nil {
		return err
	}
	if err := h.requireRoute(r, cur.ProjectID, tl.Route); err != nil {
		return err
	}
	next := Scenario{ID: cur.ID, ProjectID: cur.ProjectID, Name: tl.Name, Route: tl.Route, Status: StatusDraft, Timeline: tl}
	next.Timeline.ID = cur.ID
	if err := h.store.UpdateScenario(r.Context(), next); err != nil {
		return storeErr(err, "scenario")
	}
	return httpx.WriteJSON(w, http.StatusOK, viewOf(next))
}

func (h *handlers) deleteScenario(w http.ResponseWriter, r *http.Request) error {
	if err := h.store.DeleteScenario(r.Context(), h.cfg.Project(r.Context()), chi.URLParam(r, "id")); err != nil {
		return storeErr(err, "scenario")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// scenario loads the scenario named by the {id} path parameter in the caller's project.
func (h *handlers) scenario(r *http.Request) (Scenario, error) {
	s, err := h.store.GetScenario(r.Context(), h.cfg.Project(r.Context()), chi.URLParam(r, "id"))
	if err != nil {
		return Scenario{}, storeErr(err, "scenario")
	}
	return s, nil
}

// requireRoute is 422 unknown_route unless dest is in the project's catalog.
func (h *handlers) requireRoute(r *http.Request, project, dest string) error {
	_, err := h.store.GetRoute(r.Context(), project, dest)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ports.ErrNotFound):
		return apiErr(http.StatusUnprocessableEntity, CodeUnknownRoute, "route "+dest+" is not in the route catalog")
	default:
		return err
	}
}

// issueBody is the 422 body of a scenario that breaks the schema or a rule.
type issueBody struct {
	Code    string           `json:"code"`
	Message string           `json:"message"`
	Issues  []scenario.Issue `json:"issues,omitempty"`
}

// decodeTimeline reads a request body as a scenario timeline: it must satisfy
// schemas/voice-scenario.json, carry no unknown field and pass the scenario
// rules the schema cannot express.
func decodeTimeline(r *http.Request) (common.VoiceScenario, error) {
	var raw json.RawMessage
	if err := httpx.DecodeJSON(r, &raw, maxBodyBytes); err != nil {
		return common.VoiceScenario{}, err
	}
	if err := jsonschema.Validate(scenario.SchemaName, raw); err != nil {
		if errors.Is(err, jsonschema.ErrInvalidJSON) {
			return common.VoiceScenario{}, httpx.BadRequest("request body is not valid JSON")
		}
		return common.VoiceScenario{}, apiErr(http.StatusUnprocessableEntity, CodeInvalidScenario, err.Error())
	}
	var tl common.VoiceScenario
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&tl); err != nil {
		return common.VoiceScenario{}, apiErr(http.StatusUnprocessableEntity, CodeInvalidScenario, err.Error())
	}
	if rep := scenario.ValidateTimeline(tl); !rep.OK() {
		return common.VoiceScenario{}, &bodyError{status: http.StatusUnprocessableEntity, body: issueBody{
			Code: CodeInvalidScenario, Message: "the scenario breaks " + strconv.Itoa(len(rep.Errors)) + " rule(s)", Issues: rep.Errors,
		}}
	}
	return tl, nil
}
