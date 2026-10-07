package voice_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/voice"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

type call struct{ method, path, body string }

var allCalls = []call{
	{"GET", "/v1/voice/scenarios", ""},
	{"POST", "/v1/voice/scenarios", "{}"},
	{"GET", "/v1/voice/scenarios/s1", ""},
	{"PUT", "/v1/voice/scenarios/s1", "{}"},
	{"DELETE", "/v1/voice/scenarios/s1", ""},
	{"POST", "/v1/voice/scenarios/s1/compile", ""},
	{"POST", "/v1/voice/scenarios/s1/run", ""},
	{"GET", "/v1/voice/scenarios/s1/replay", ""},
	{"POST", "/v1/voice/scenarios/s1/promote", ""},
	{"GET", "/v1/voice/routes", ""},
	{"POST", "/v1/voice/routes", "{}"},
	{"PUT", "/v1/voice/routes/12345", "{}"},
	{"GET", "/v1/voice/artifact-sources", ""},
	{"POST", "/v1/voice/artifact-sources", "{}"},
	{"POST", "/v1/voice/route-requests", "{}"},
}

func TestVoice_AC1_disabledSkillIs403OnEveryRoute(t *testing.T) {
	e := newEnv(t)
	for _, c := range allCalls {
		rec := e.do(c.method, c.path, tokAdmin, c.body)
		wantCode(t, rec, http.StatusForbidden, "skill_disabled")
	}
	if got, _ := e.store.ListRoutes(context.Background(), project); len(got) != 0 {
		t.Errorf("a disabled project was seeded with %d routes", len(got))
	}
}

func TestVoice_AC1_enablingSeedsRoutesAndArtifactSources(t *testing.T) {
	e := newEnv(t)
	wantCode(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), http.StatusForbidden, "skill_disabled")

	e.skills.Enable(project, common.SkillManifest{Key: voice.SkillKey})
	// The disabled answer is cached for 30 s, the same as the skill lookup.
	wantCode(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), http.StatusForbidden, "skill_disabled")
	e.now = e.now.Add(31 * time.Second)

	rec := e.do("GET", "/v1/voice/scenarios", tokQA, "")
	wantStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("body %s, want items:[]", rec.Body.String())
	}

	var routes page[voice.Route]
	decode(t, e.do("GET", "/v1/voice/routes", tokQA, ""), &routes)
	byDest := map[string]voice.Route{}
	for _, r := range routes.Items {
		byDest[r.Dest] = r
	}
	deepl, ok := byDest["12345-deepl"]
	if !ok || len(routes.Items) != 8 {
		t.Fatalf("seeded routes %v, want 8 including 12345-deepl", routes.Items)
	}
	if deepl.CostClass != "medium" || strings.Join(deepl.Languages, ",") != "en,es" || strings.Join(deepl.EnabledIn, ",") != "ci,local" {
		t.Errorf("12345-deepl seeded wrong: %+v", deepl)
	}

	var sources page[voice.ArtifactSource]
	decode(t, e.do("GET", "/v1/voice/artifact-sources", tokQA, ""), &sources)
	var names []string
	for _, s := range sources.Items {
		names = append(names, s.Source)
	}
	if strings.Join(names, ",") != "QA,SCORE,STATS,TRANSCRIPT" {
		t.Errorf("seeded sources %v", names)
	}
}

func TestVoice_AC1_skillChangedEventDropsTheCache(t *testing.T) {
	e := newEnv(t)
	wantCode(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), http.StatusForbidden, "skill_disabled")
	e.skills.Enable(project, common.SkillManifest{Key: voice.SkillKey})

	other := bus.CloudEvent{Type: bus.TypeSkillChanged, Data: map[string]any{"projectId": project, "skillKey": "some-other-skill", "action": "enable"}}
	if err := e.api.HandleSkillChanged(context.Background(), other); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), http.StatusForbidden, "skill_disabled")

	evt := bus.CloudEvent{Type: bus.TypeSkillChanged, Data: map[string]any{"projectId": project, "skillKey": voice.SkillKey, "action": "enable"}}
	if err := e.api.HandleSkillChanged(context.Background(), evt); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), http.StatusOK)
}

func TestVoice_AC1_seedKeepsEditsWhenTheSkillIsEnabledAgain(t *testing.T) {
	e := newEnv(t)
	e.enable()
	wantStatus(t, e.do("GET", "/v1/voice/routes", tokQA, ""), http.StatusOK)
	wantStatus(t, e.do("PUT", "/v1/voice/routes/12345-deepl", tokAdmin, `{"features":["translation"],"languages":["en"],"costClass":"low"}`), http.StatusOK)

	e.api.InvalidateSkill(project)
	var routes page[voice.Route]
	decode(t, e.do("GET", "/v1/voice/routes", tokQA, ""), &routes)
	for _, r := range routes.Items {
		if r.Dest == "12345-deepl" && r.CostClass != "low" {
			t.Errorf("re-enabling overwrote an edited route: %+v", r)
		}
	}
	if len(routes.Items) != 8 {
		t.Errorf("%d routes after re-enable, want 8", len(routes.Items))
	}
}

func TestVoice_AC1_otherProjectIsNotEnabledByThisOne(t *testing.T) {
	e := newEnv(t)
	e.enable()
	wantStatus(t, e.do("GET", "/v1/voice/scenarios", tokQA, ""), http.StatusOK)
	rec := e.do("GET", "/v1/voice/scenarios", tokOther, "")
	if rec.Code == http.StatusOK {
		t.Fatalf("another tenant read the scenarios: %s", rec.Body.String())
	}
}

func createFixture(t *testing.T, e *env) string {
	t.Helper()
	rec := e.do("POST", "/v1/voice/scenarios", tokQA, fixture(t, "translation-refund-es-en.json"))
	wantStatus(t, rec, http.StatusCreated)
	var sc voice.Scenario
	decode(t, rec, &sc)
	return sc.ID
}

func TestVoice_AC2_createScenarioIsDraftOnRoute12345deepl(t *testing.T) {
	e := newEnv(t)
	e.enable()
	rec := e.do("POST", "/v1/voice/scenarios", tokQA, fixture(t, "translation-refund-es-en.json"))
	wantStatus(t, rec, http.StatusCreated)
	if loc := rec.Header().Get("Location"); loc != "/v1/voice/scenarios/translation-refund-es-en" {
		t.Errorf("Location %q", loc)
	}

	var list page[voice.Scenario]
	decode(t, e.do("GET", "/v1/voice/scenarios", tokViewer, ""), &list)
	if len(list.Items) != 1 {
		t.Fatalf("%d scenarios listed, want 1", len(list.Items))
	}
	got := list.Items[0]
	if got.ID != "translation-refund-es-en" || got.Status != "draft" || got.Route != "12345-deepl" {
		t.Errorf("listed %+v, want draft on 12345-deepl", got)
	}
	var one voice.Scenario
	decode(t, e.do("GET", "/v1/voice/scenarios/translation-refund-es-en", tokViewer, ""), &one)
	if len(one.Timeline.Turns) != 2 {
		t.Errorf("timeline lost its turns: %+v", one.Timeline)
	}
	wantStatus(t, e.do("POST", "/v1/voice/scenarios", tokQA, fixture(t, "translation-refund-es-en.json")), http.StatusConflict)
}

func TestVoice_AC2_generatesAnIDWhenTheBodyHasNone(t *testing.T) {
	e := newEnv(t)
	e.enable()
	body := strings.Replace(fixture(t, "translation-refund-es-en.json"), `"id": "translation-refund-es-en",`, "", 1)
	rec := e.do("POST", "/v1/voice/scenarios", tokQA, body)
	wantStatus(t, rec, http.StatusCreated)
	var sc voice.Scenario
	decode(t, rec, &sc)
	if !common.ValidID(sc.ID) || sc.Timeline.ID != sc.ID {
		t.Errorf("id %q, timeline id %q", sc.ID, sc.Timeline.ID)
	}
}

func TestVoice_AC2_updateResetsACompiledScenarioOnlyWhenTheTimelineChanges(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := createFixture(t, e)
	wantStatus(t, e.do("POST", "/v1/voice/scenarios/"+id+"/compile", tokQA, ""), http.StatusOK)

	same := e.do("PUT", "/v1/voice/scenarios/"+id, tokQA, fixture(t, "translation-refund-es-en.json"))
	wantStatus(t, same, http.StatusOK)
	var sc voice.Scenario
	decode(t, same, &sc)
	if sc.Status != "compiled" || sc.TemplateKey == "" {
		t.Errorf("an identical PUT reset the scenario: %+v", sc)
	}

	changed := strings.Replace(fixture(t, "translation-refund-es-en.json"), "duplicate charge and", "double charge and", 1)
	rec := e.do("PUT", "/v1/voice/scenarios/"+id, tokQA, changed)
	wantStatus(t, rec, http.StatusOK)
	sc = voice.Scenario{}
	decode(t, rec, &sc)
	if sc.Status != "draft" || sc.TemplateKey != "" || sc.WavKey != "" {
		t.Errorf("a changed PUT kept stale artifacts: %+v", sc)
	}

	other := strings.Replace(fixture(t, "translation-refund-es-en.json"), `"id": "translation-refund-es-en"`, `"id": "other"`, 1)
	wantCode(t, e.do("PUT", "/v1/voice/scenarios/"+id, tokQA, other), http.StatusUnprocessableEntity, "invalid_scenario")
	wantStatus(t, e.do("PUT", "/v1/voice/scenarios/missing", tokQA, fixture(t, "translation-refund-es-en.json")), http.StatusNotFound)
}

func TestVoice_AC2_deleteRemovesTheScenario(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := createFixture(t, e)
	wantStatus(t, e.do("DELETE", "/v1/voice/scenarios/"+id, tokQA, ""), http.StatusNoContent)
	wantStatus(t, e.do("GET", "/v1/voice/scenarios/"+id, tokQA, ""), http.StatusNotFound)
	wantStatus(t, e.do("DELETE", "/v1/voice/scenarios/"+id, tokQA, ""), http.StatusNotFound)
}

func TestVoice_AC2_validationRejectsABrokenBody(t *testing.T) {
	e := newEnv(t)
	e.enable()
	fix := fixture(t, "translation-refund-es-en.json")
	cases := map[string]struct {
		body   string
		status int
		code   string
	}{
		"no turns":      {`{"name":"x","route":"12345-deepl","turns":[]}`, 422, "invalid_scenario"},
		"unknown field": {strings.Replace(fix, `"name"`, `"nombre"`, 1), 400, "bad_request"},
		"not json":      {`{`, 400, "bad_request"},
		"bad dtmf":      {strings.Replace(fix, `"gapMs": 600`, `"gapMs": 600, "dtmf": "xyz"`, 1), 422, "invalid_scenario"},
		"unknown route": {strings.Replace(fix, "12345-deepl", "99999-nope", 1), 422, "unknown_route"},
		"bad id":        {strings.Replace(fix, `"translation-refund-es-en",`, `"../etc",`, 1), 422, "invalid_scenario"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) { wantCode(t, e.do("POST", "/v1/voice/scenarios", tokQA, c.body), c.status, c.code) })
	}
	if list, _, _ := e.store.ListScenarios(context.Background(), project, "", 10); len(list) != 0 {
		t.Errorf("a rejected body was stored: %v", list)
	}
}

func TestVoice_AC2_listPagesByCursor(t *testing.T) {
	e := newEnv(t)
	e.enable()
	for _, id := range []string{"a", "b", "c"} {
		body := strings.Replace(fixture(t, "translation-refund-es-en.json"), "translation-refund-es-en", id, 2)
		wantStatus(t, e.do("POST", "/v1/voice/scenarios", tokQA, body), http.StatusCreated)
	}
	var first page[voice.Scenario]
	decode(t, e.do("GET", "/v1/voice/scenarios?limit=2", tokQA, ""), &first)
	if len(first.Items) != 2 || first.NextCursor == nil {
		t.Fatalf("first page %+v", first)
	}
	var second page[voice.Scenario]
	decode(t, e.do("GET", "/v1/voice/scenarios?limit=2&cursor="+*first.NextCursor, tokQA, ""), &second)
	if len(second.Items) != 1 || second.NextCursor != nil || second.Items[0].ID != "c" {
		t.Errorf("second page %+v", second)
	}
	wantStatus(t, e.do("GET", "/v1/voice/scenarios?limit=0", tokQA, ""), http.StatusBadRequest)
}

// notEqualScenario carries an expectation with operation != on STATS.legs, a
// numeric counter. The scenario rules let it through because the expected value
// is a string; the twoway compiler knows the DSL has no numeric !=.
func notEqualScenario(t *testing.T) string {
	t.Helper()
	body := strings.Replace(fixture(t, "translation-refund-es-en.json"), `"expectations": [`,
		`"expectations": [
    { "source": "STATS", "location": "legs", "op": "!=", "expected": "3", "acId": "AC-1" },`, 1)
	return strings.Replace(body, "translation-refund-es-en", "ne-legs", 2)
}

func TestVoice_AC3_numericNotEqualIs422WithLintRule(t *testing.T) {
	e := newEnv(t)
	e.enable()
	wantStatus(t, e.do("POST", "/v1/voice/scenarios", tokQA, notEqualScenario(t)), http.StatusCreated)

	rec := e.do("POST", "/v1/voice/scenarios/ne-legs/compile", tokQA, "")
	wantCode(t, rec, http.StatusUnprocessableEntity, "lint_failed")
	var body struct {
		Lint []voice.LintFinding `json:"lint"`
	}
	decode(t, rec, &body)
	var found bool
	for _, f := range body.Lint {
		if f.Rule == "no_numeric_not_equal" && f.Level == "error" && strings.Contains(f.Message, "legs") {
			found = true
		}
	}
	if !found {
		t.Errorf("lint %+v has no error with rule no_numeric_not_equal", body.Lint)
	}
	var sc voice.Scenario
	decode(t, e.do("GET", "/v1/voice/scenarios/ne-legs", tokQA, ""), &sc)
	if sc.Status != "draft" || sc.TemplateKey != "" {
		t.Errorf("a failed compile changed the scenario: %+v", sc)
	}
	if _, _, err := e.objects.Get(context.Background(), "voice/"+project+"/ne-legs/ne-legs.template.json"); err == nil {
		t.Error("a template with lint errors was stored")
	}
}

func TestVoice_AC3_unknownRouteIs422(t *testing.T) {
	e := newEnv(t)
	e.enable()
	wantStatus(t, e.do("GET", "/v1/voice/routes", tokQA, ""), http.StatusOK)
	var sc voice.Scenario
	if err := json.Unmarshal([]byte(fixture(t, "translation-refund-es-en.json")), &sc.Timeline); err != nil {
		t.Fatal(err)
	}
	sc.ID, sc.Name, sc.Route, sc.Status = "ghost", "ghost", "00000-gone", "draft"
	sc.Timeline.ID, sc.Timeline.Route = "ghost", "00000-gone"
	if err := e.store.CreateScenario(context.Background(), project, sc); err != nil {
		t.Fatal(err)
	}
	wantCode(t, e.do("POST", "/v1/voice/scenarios/ghost/compile", tokQA, ""), http.StatusUnprocessableEntity, "unknown_route")
	wantCode(t, e.do("POST", "/v1/voice/scenarios", tokQA, strings.Replace(fixture(t, "translation-refund-es-en.json"), "12345-deepl", "00000-gone", 1)),
		http.StatusUnprocessableEntity, "unknown_route")
}

func TestVoice_AC3_compileStoresTheWavAndTheTemplate(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := createFixture(t, e)
	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/compile", tokQA, "")
	wantStatus(t, rec, http.StatusOK)
	var res voice.CompileResult
	decode(t, rec, &res)
	if res.WavKey != "voice/p-hos/"+id+"/"+id+".wav" || res.TemplateKey != "voice/p-hos/"+id+"/"+id+".template.json" {
		t.Errorf("keys %q %q", res.WavKey, res.TemplateKey)
	}
	if res.AudioLength <= 0 || res.AudioPackets != int(res.AudioLength*1000)/20 {
		t.Errorf("audio %v s in %d packets", res.AudioLength, res.AudioPackets)
	}
	for _, f := range res.Lint {
		if f.Level == "error" {
			t.Errorf("a successful compile reports error %+v", f)
		}
	}
	rc, _, err := e.objects.Get(context.Background(), res.TemplateKey)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	var tpl common.TwowayTemplate
	if err := json.NewDecoder(rc).Decode(&tpl); err != nil || len(tpl.Tests) == 0 || tpl.AudioFilename != id+".wav" {
		t.Errorf("stored template %+v err %v", tpl, err)
	}
	if _, err := e.objects.Head(context.Background(), res.WavKey); err != nil {
		t.Errorf("wav not stored: %v", err)
	}
	var sc voice.Scenario
	decode(t, e.do("GET", "/v1/voice/scenarios/"+id, tokQA, ""), &sc)
	if sc.Status != "compiled" || sc.WavKey != res.WavKey {
		t.Errorf("scenario after compile: %+v", sc)
	}
}

func TestVoice_AC3_compileWithoutEnginesIs501ButCRUDWorks(t *testing.T) {
	e := newEnv(t, func(c *voice.Config) {
		c.Compiler, c.Synthesizer, c.Mixer, c.Runs, c.Replay, c.Promoter = nil, nil, nil, nil, nil, nil
	})
	e.enable()
	id := createFixture(t, e)
	for _, p := range []string{"/compile", "/run", "/promote"} {
		wantCode(t, e.do("POST", "/v1/voice/scenarios/"+id+p, tokQA, ""), http.StatusNotImplemented, "not_implemented")
	}
	wantCode(t, e.do("GET", "/v1/voice/scenarios/"+id+"/replay", tokQA, ""), http.StatusNotImplemented, "not_implemented")
	wantStatus(t, e.do("GET", "/v1/voice/scenarios/"+id, tokQA, ""), http.StatusOK)
	wantStatus(t, e.do("PUT", "/v1/voice/scenarios/"+id, tokQA, fixture(t, "translation-refund-es-en.json")), http.StatusOK)
}

func TestVoice_AC3_runNeedsACompiledScenarioThenStartsAFreshRun(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := createFixture(t, e)
	wantCode(t, e.do("POST", "/v1/voice/scenarios/"+id+"/run", tokQA, ""), http.StatusConflict, "not_compiled")
	wantStatus(t, e.do("POST", "/v1/voice/scenarios/"+id+"/compile", tokQA, ""), http.StatusOK)

	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/run", tokQA, "")
	wantStatus(t, rec, http.StatusAccepted)
	var reply struct {
		RunID, Status, ScenarioID string
	}
	decode(t, rec, &reply)
	if reply.RunID == "" || reply.ScenarioID != id {
		t.Fatalf("reply %+v", reply)
	}
	calls := e.runs.CallsTo("Start")
	if len(calls) != 1 {
		t.Fatalf("%d Start calls", len(calls))
	}
	hist, _ := e.runs.History(context.Background(), project, "voice:"+id)
	if len(hist) != 1 || hist[0].Mode != common.RunModeFresh {
		t.Errorf("history %+v, want one fresh run on voice:%s", hist, id)
	}
	var sc voice.Scenario
	decode(t, e.do("GET", "/v1/voice/scenarios/"+id, tokQA, ""), &sc)
	if sc.Status != "run" || sc.LastRunID != reply.RunID {
		t.Errorf("scenario after run: %+v", sc)
	}
	wantCode(t, e.do("POST", "/v1/voice/scenarios/"+id+"/run", tokQA, ""), http.StatusConflict, "conflict")

	starts := len(e.runs.CallsTo("Start"))
	att := e.do("POST", "/v1/voice/scenarios/"+id+"/run", tokQA, `{"runId":"run-existing"}`)
	wantStatus(t, att, http.StatusAccepted)
	reply.RunID, reply.Status = "", ""
	decode(t, att, &reply)
	if reply.RunID != "run-existing" || reply.Status != "attached" || len(e.runs.CallsTo("Start")) != starts {
		t.Errorf("attach: %+v", reply)
	}
}

func TestVoice_AC3_replayServesTheCallWithAStrictCSP(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := createFixture(t, e)
	wantCode(t, e.do("GET", "/v1/voice/scenarios/"+id+"/replay", tokViewer, ""), http.StatusNotFound, "no_result")

	res, _ := json.Marshal(common.TwowayRunResult{TransactionID: "tx-1", ServerCID: "s", ClientCID: "c"})
	if _, err := e.objects.Put(context.Background(), "voice/p-hos/"+id+"/result.json", strings.NewReader(string(res)), -1, "application/json"); err != nil {
		t.Fatal(err)
	}
	rec := e.do("GET", "/v1/voice/scenarios/"+id+"/replay", tokViewer, "")
	wantStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type %q", ct)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "script-src 'nonce-") || strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("CSP %q is not strict", csp)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(rec.Body.String(), "tx-1") {
		t.Errorf("headers %v body %q", rec.Header(), rec.Body.String())
	}
	rec2 := e.do("GET", "/v1/voice/scenarios/"+id+"/replay", tokViewer, "")
	if rec2.Header().Get("Content-Security-Policy") == csp {
		t.Error("the CSP nonce repeated between responses")
	}
}

func TestVoice_AC3_promoteNeedsACompiledScenarioAndMarksItPromoted(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := createFixture(t, e)
	wantCode(t, e.do("POST", "/v1/voice/scenarios/"+id+"/promote", tokQA, ""), http.StatusConflict, "not_compiled")
	wantStatus(t, e.do("POST", "/v1/voice/scenarios/"+id+"/compile", tokQA, ""), http.StatusOK)

	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/promote", tokQA, "")
	wantStatus(t, rec, http.StatusCreated)
	var body struct {
		PRURL string `json:"prUrl"`
	}
	decode(t, rec, &body)
	if body.PRURL != "https://git.example.test/pr/7" || len(e.promoter.calls) != 1 || e.promoter.calls[0].Scenario.TemplateKey == "" {
		t.Errorf("reply %+v calls %+v", body, e.promoter.calls)
	}
	var sc voice.Scenario
	decode(t, e.do("GET", "/v1/voice/scenarios/"+id, tokQA, ""), &sc)
	if sc.Status != "promoted" {
		t.Errorf("status %q", sc.Status)
	}
}

func TestVoice_AC4_routeRequestOpensPendingApprovalWithMarkdown(t *testing.T) {
	e := newEnv(t)
	e.enable()
	rec := e.do("POST", "/v1/voice/route-requests", tokQA,
		`{"dest":"12345-empathy","features":["empathy_scoring"],"languages":["es"],"reason":"Need empathy scores for the refund flow"}`)
	wantStatus(t, rec, http.StatusCreated)
	var reply struct {
		ID, Kind, Subject, State, Markdown string
	}
	decode(t, rec, &reply)
	if reply.Kind != "route_request" || reply.State != "pending" || reply.Subject != "12345-empathy" {
		t.Errorf("reply %+v", reply)
	}
	if len(e.approvals.reqs) != 1 {
		t.Fatalf("%d approvals requested", len(e.approvals.reqs))
	}
	req := e.approvals.reqs[0]
	if req.Kind != common.ApprovalKindRouteRequest || req.ProjectID != project || req.Subject != "12345-empathy" || req.RequestedBy != "u-qa" {
		t.Errorf("approval request %+v", req)
	}
	var payload struct {
		Dest      string   `json:"dest"`
		Features  []string `json:"features"`
		Languages []string `json:"languages"`
		Markdown  string   `json:"markdown"`
	}
	if err := json.Unmarshal(req.Payload, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Markdown != reply.Markdown || payload.Dest != "12345-empathy" || payload.Features[0] != "empathy_scoring" || payload.Languages[0] != "es" {
		t.Errorf("payload %+v", payload)
	}
	for _, want := range []string{"### Voice route request: `12345-empathy`", "**Features:** `empathy_scoring`", "**Languages:** `es`", "> Need empathy scores"} {
		if !strings.Contains(reply.Markdown, want) {
			t.Errorf("markdown lacks %q:\n%s", want, reply.Markdown)
		}
	}
	if _, err := e.approvals.Await(context.Background(), reply.ID); err != ports.ErrAwaiting {
		t.Errorf("the approval is not pending: %v", err)
	}
}

func TestVoice_AC4_routeRequestValidationAndMarkdownSafety(t *testing.T) {
	e := newEnv(t)
	e.enable()
	for name, body := range map[string]string{
		"no dest":  `{"features":["x"]}`,
		"bad dest": `{"dest":"a b","features":["x"]}`,
		"empty":    `{"dest":"12345-x"}`,
		"blank":    `{"dest":"12345-x","features":[" "]}`,
		"unknown":  `{"dest":"12345-x","features":["x"],"extra":1}`,
	} {
		rec := e.do("POST", "/v1/voice/route-requests", tokQA, body)
		if rec.Code != 422 && rec.Code != 400 {
			t.Errorf("%s: status %d", name, rec.Code)
		}
	}
	if len(e.approvals.reqs) != 0 {
		t.Errorf("%d invalid requests reached the approvals port", len(e.approvals.reqs))
	}
	rec := e.do("POST", "/v1/voice/route-requests", tokQA,
		`{"dest":"12345-x","features":["a`+"`"+`b"],"reason":"<script>alert(1)</script>\n[click](http://evil.test)"}`)
	wantStatus(t, rec, http.StatusCreated)
	var reply struct{ Markdown string }
	decode(t, rec, &reply)
	if strings.Contains(reply.Markdown, "<script>") || strings.Contains(reply.Markdown, "[click](") || strings.Contains(reply.Markdown, "a`b") {
		t.Errorf("markdown carries caller markup:\n%s", reply.Markdown)
	}
	e2 := newEnv(t, func(c *voice.Config) { c.Approvals = nil })
	e2.enable()
	wantCode(t, e2.do("POST", "/v1/voice/route-requests", tokQA, `{"dest":"12345-x","features":["x"]}`), http.StatusNotImplemented, "not_implemented")
}

func TestVoice_AC5_routeCatalogCRUD(t *testing.T) {
	e := newEnv(t)
	e.enable()
	body := `{"dest":"12345-empathy","features":["empathy_scoring"],"languages":["es"],"vendors":["x"],"requiredSecrets":["EMPATHY_KEY"],"enabledIn":["local"],"costClass":"high","greetingLeadInMs":2500}`
	wantStatus(t, e.do("POST", "/v1/voice/routes", tokAdmin, body), http.StatusCreated)
	wantStatus(t, e.do("POST", "/v1/voice/routes", tokAdmin, body), http.StatusConflict)
	wantCode(t, e.do("POST", "/v1/voice/routes", tokAdmin, `{"dest":"bad dest"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", "/v1/voice/routes", tokAdmin, `{"dest":"x1","costClass":"free"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", "/v1/voice/routes", tokAdmin, `{"dest":"x1","greetingLeadInMs":-1}`), http.StatusUnprocessableEntity, "unprocessable")

	rec := e.do("PUT", "/v1/voice/routes/12345-empathy", tokAdmin, `{"features":["empathy_scoring","qa_scoring"],"languages":["es","en"],"costClass":"medium"}`)
	wantStatus(t, rec, http.StatusOK)
	var rt voice.Route
	decode(t, rec, &rt)
	if rt.Dest != "12345-empathy" || len(rt.Features) != 2 || rt.CostClass != "medium" || rt.Vendors == nil {
		t.Errorf("updated route %+v", rt)
	}
	wantStatus(t, e.do("PUT", "/v1/voice/routes/nope", tokAdmin, `{"costClass":"low"}`), http.StatusNotFound)
	wantCode(t, e.do("PUT", "/v1/voice/routes/12345-empathy", tokAdmin, `{"dest":"other"}`), http.StatusUnprocessableEntity, "unprocessable")

	var routes page[voice.Route]
	decode(t, e.do("GET", "/v1/voice/routes", tokViewer, ""), &routes)
	if len(routes.Items) != 9 {
		t.Errorf("%d routes, want the 8 seeded plus the new one", len(routes.Items))
	}
	if rec := e.do("POST", "/v1/voice/routes", tokQA, body); rec.Code != http.StatusForbidden {
		t.Errorf("a qa user changed the catalog: %d", rec.Code)
	}
}

func TestVoice_AC5_artifactSourceCRUD(t *testing.T) {
	e := newEnv(t)
	e.enable()
	body := `{"source":"EMPATHY","objectSuffix":"_empathy","required":false,"fieldMap":{"score":"int"},"wellKnownPaths":["score",{"path":"label","valueType":"string"}],"sampleKey":"samples/empathy.json"}`
	rec := e.do("POST", "/v1/voice/artifact-sources", tokAdmin, body)
	wantStatus(t, rec, http.StatusCreated)
	wantStatus(t, e.do("POST", "/v1/voice/artifact-sources", tokAdmin, body), http.StatusConflict)
	wantCode(t, e.do("POST", "/v1/voice/artifact-sources", tokAdmin, `{"source":"lower","objectSuffix":""}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", "/v1/voice/artifact-sources", tokAdmin, `{"source":"X","objectSuffix":"../x"}`), http.StatusUnprocessableEntity, "unprocessable")
	wantCode(t, e.do("POST", "/v1/voice/artifact-sources", tokAdmin, `{"source":"X","objectSuffix":"","wellKnownPaths":[{"valueType":"int"}]}`), http.StatusUnprocessableEntity, "unprocessable")

	var list page[voice.ArtifactSource]
	decode(t, e.do("GET", "/v1/voice/artifact-sources", tokViewer, ""), &list)
	var got voice.ArtifactSource
	for _, s := range list.Items {
		if s.Source == "EMPATHY" {
			got = s
		}
	}
	if len(list.Items) != 5 || len(got.WellKnownPaths) != 2 || got.WellKnownPaths[1].ValueType != "string" || got.SampleKey == "" {
		t.Errorf("sources %+v", list.Items)
	}
}

func TestVoice_AC5_newArtifactSourceReachesTheCompilerRegistry(t *testing.T) {
	e := newEnv(t)
	e.enable()
	wantStatus(t, e.do("POST", "/v1/voice/artifact-sources", tokAdmin,
		`{"source":"EMPATHY","objectSuffix":"_empathy","wellKnownPaths":[{"path":"score","valueType":"int"}]}`), http.StatusCreated)
	body := strings.Replace(fixture(t, "translation-refund-es-en.json"), `"expectations": [`,
		`"expectations": [
    { "source": "QA", "location": "greeting", "op": "ISNULL", "acId": "AC-1" },`, 1)
	body = strings.Replace(body, "translation-refund-es-en", "reg", 2)
	wantStatus(t, e.do("POST", "/v1/voice/scenarios", tokQA, body), http.StatusCreated)
	wantStatus(t, e.do("POST", "/v1/voice/scenarios/reg/compile", tokQA, ""), http.StatusOK)
}

func TestVoice_AC5_everyRouteHasARoleRuleAndTheViewerReadsOnly(t *testing.T) {
	e := newEnv(t)
	e.enable()
	n := 0
	err := chi.Walk(e.h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		n++
		if rule, ok := auth.Routes.Lookup(method, route); !ok || !rule.Project {
			t.Errorf("%s %s has no project-scoped role rule", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != len(allCalls) {
		t.Errorf("%d routes mounted, want %d", n, len(allCalls))
	}
	for _, c := range allCalls {
		rec := e.do(c.method, c.path, tokViewer, c.body)
		if c.method == "GET" {
			if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
				t.Errorf("viewer %s %s: %d", c.method, c.path, rec.Code)
			}
			continue
		}
		wantCode(t, rec, http.StatusForbidden, "forbidden")
	}
	rec := e.do("GET", "/v1/voice/scenarios", "no-such-token", "")
	wantStatus(t, rec, http.StatusUnauthorized)
}

func TestVoice_AC5_aRequestWithoutAProjectIs400(t *testing.T) {
	e := newEnv(t)
	e.enable()
	req := newRequest(t, "GET", "/v1/voice/scenarios", tokQA)
	req.Header.Del(auth.HeaderProject)
	rec := serve(e.h, req)
	wantStatus(t, rec, http.StatusBadRequest)
}
