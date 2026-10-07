package voice

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/replay"
)

type routeCall struct{ method, path string }

// everyRoute is the full route table of the package, with a scenario id that
// does not exist: the gate answers before any handler looks at it.
var everyRoute = []routeCall{
	{"GET", "/v1/voice/scenarios"},
	{"POST", "/v1/voice/scenarios"},
	{"GET", "/v1/voice/scenarios/s1"},
	{"PUT", "/v1/voice/scenarios/s1"},
	{"DELETE", "/v1/voice/scenarios/s1"},
	{"POST", "/v1/voice/scenarios/s1/compile"},
	{"POST", "/v1/voice/scenarios/s1/run"},
	{"GET", "/v1/voice/scenarios/s1/replay"},
	{"POST", "/v1/voice/scenarios/s1/promote"},
	{"GET", "/v1/voice/routes"},
	{"POST", "/v1/voice/routes"},
	{"PUT", "/v1/voice/routes/12345"},
	{"GET", "/v1/voice/artifact-sources"},
	{"POST", "/v1/voice/artifact-sources"},
	{"POST", "/v1/voice/route-requests"},
}

func TestVoice_AC1_DisabledSkillIs403OnEveryRoute(t *testing.T) {
	e := newEnv(t)
	for _, rc := range everyRoute {
		rec := e.do(rc.method, rc.path, "{}")
		if rec.Code != http.StatusForbidden || codeOf(t, rec) != "skill_disabled" {
			t.Errorf("%s %s = %d %s, want 403 skill_disabled", rc.method, rc.path, rec.Code, rec.Body)
		}
	}
	if n := e.store.routeCount(testProject); n != 0 {
		t.Errorf("a disabled project was seeded with %d routes", n)
	}
}

func TestVoice_AC1_EnablingOpensRoutesAndSeedsFromVoiceYaml(t *testing.T) {
	e := newEnv(t)
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusForbidden)

	e.enable()
	rec := e.do("GET", "/v1/voice/scenarios", "")
	e.want(rec, http.StatusOK)
	if got := decode[list[scenarioView]](t, rec); got.Items == nil || len(got.Items) != 0 || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Fatalf("want 200 {items:[]}, got %s", rec.Body)
	}

	rec = e.do("GET", "/v1/voice/routes", "")
	e.want(rec, http.StatusOK)
	routes := decode[list[Route]](t, rec).Items
	dests := make([]string, 0, len(routes))
	for _, r := range routes {
		dests = append(dests, r.Dest)
	}
	for _, want := range []string{"12345", "glossary", "12345-deepl", "12345_deepgramTTS_stream"} {
		if !slices.Contains(dests, want) {
			t.Errorf("seeded routes %v lack %s", dests, want)
		}
	}
	if len(routes) != 8 {
		t.Errorf("seeded %d routes, voice.yaml lists 8", len(routes))
	}
	deepl := routes[slices.Index(dests, "12345-deepl")]
	if deepl.CostClass != "medium" || !slices.Equal(deepl.EnabledIn, []string{"ci", "local"}) ||
		!slices.Contains(deepl.Features, "numbers") || !slices.Equal(deepl.Languages, []string{"en", "es"}) ||
		!slices.Equal(deepl.Vendors, []string{"deepgram", "deepl", "google"}) {
		t.Errorf("12345-deepl = %+v", deepl)
	}
	stream := routes[slices.Index(dests, "12345_deepgramTTS_stream")]
	if !slices.Equal(stream.RequiredSecrets, []string{"DEEPGRAM_TTS_MODEL"}) || !slices.Equal(stream.EnabledIn, []string{"local"}) {
		t.Errorf("secrets and environments of the stream route = %+v", stream)
	}

	rec = e.do("GET", "/v1/voice/artifact-sources", "")
	e.want(rec, http.StatusOK)
	sources := decode[list[Source]](t, rec).Items
	names := make([]string, 0, len(sources))
	for _, s := range sources {
		names = append(names, s.Source)
	}
	if !slices.Equal(names, []string{"TRANSCRIPT", "STATS", "QA", "SCORE"}) {
		t.Fatalf("seeded sources = %v", names)
	}
	stats := sources[1]
	if stats.ObjectSuffix != "_stats" || !stats.Required || stats.FieldMap["errors"] != "int" ||
		stats.FieldMap["sessions[{APP.ClientCID}].telephony.bye_rx"] != "bool" || !slices.Contains(stats.WellKnownPaths, "legs") {
		t.Errorf("STATS source = %+v", stats)
	}
}

func TestVoice_AC1_SeedRunsOnceAndKeepsEdits(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.want(e.do("GET", "/v1/voice/routes", ""), http.StatusOK)
	e.want(e.do("PUT", "/v1/voice/routes/glossary", `{"features":["translation"],"languages":["en","es"],"costClass":"high"}`), http.StatusOK)

	again := newEnv(t, func(c *Config) { c.Store = e.store })
	again.enable()
	rec := again.do("GET", "/v1/voice/routes", "")
	got := decode[list[Route]](t, rec).Items
	if len(got) != 8 {
		t.Fatalf("a second process seeded again: %d routes", len(got))
	}
	for _, r := range got {
		if r.Dest == "glossary" && r.CostClass != "high" {
			t.Errorf("seed overwrote the edit: %+v", r)
		}
	}
}

func TestVoice_AC1_UnreadableSeedFileLeavesEmptyCatalog(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.SeedFile = "does-not-exist.yaml" })
	e.enable()
	rec := e.do("GET", "/v1/voice/routes", "")
	e.want(rec, http.StatusOK)
	if got := decode[list[Route]](t, rec).Items; len(got) != 0 {
		t.Fatalf("routes = %v", got)
	}
}

func TestVoice_Gate_FailsClosedWithoutSkillsPort(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.Skills = nil })
	rec := e.do("GET", "/v1/voice/scenarios", "")
	if rec.Code != http.StatusForbidden || codeOf(t, rec) != "skill_disabled" {
		t.Fatalf("no skills port: %d %s", rec.Code, rec.Body)
	}
}

func TestVoice_Gate_PortFailureIs503AndNotCached(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.skillChanged(testProject, SkillKey)
	e.skills.FailWith("Enabled", errors.New("catalog down"))
	rec := e.do("GET", "/v1/voice/scenarios", "")
	if rec.Code != http.StatusServiceUnavailable || codeOf(t, rec) != "skills_unavailable" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "catalog down") {
		t.Errorf("the port error leaked: %s", rec.Body)
	}
	e.skills.ClearFailures()
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
}

func TestVoice_Gate_CachesFor30sAndSkillChangedInvalidates(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.skills.FailWith("Enabled", errors.New("catalog down"))
	e.skills.ClearFailures()
	before := len(e.skills.CallsTo("Enabled"))

	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
	if n := len(e.skills.CallsTo("Enabled")) - before; n != 1 {
		t.Fatalf("two requests asked the port %d times, want 1", n)
	}

	e.clock.advance(29 * time.Second)
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
	if n := len(e.skills.CallsTo("Enabled")) - before; n != 1 {
		t.Fatalf("after 29 s the port was asked %d times, want 1", n)
	}
	e.clock.advance(2 * time.Second)
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
	if n := len(e.skills.CallsTo("Enabled")) - before; n != 2 {
		t.Fatalf("after 31 s the port was asked %d times, want 2", n)
	}

	e.skillChanged("p-other", SkillKey)
	e.skillChanged(testProject, "some-other-skill")
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
	if n := len(e.skills.CallsTo("Enabled")) - before; n != 2 {
		t.Fatalf("an unrelated event dropped the cache: %d port calls", n)
	}
	e.skillChanged(testProject, SkillKey)
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusOK)
	if n := len(e.skills.CallsTo("Enabled")) - before; n != 3 {
		t.Fatalf("skill.changed did not drop the cache: %d port calls", n)
	}
}

func TestVoice_AC2_CreateExampleScenarioListsItAsDraftOnRoute(t *testing.T) {
	e := newEnv(t)
	e.enable()

	rec := e.do("POST", "/v1/voice/scenarios", exampleBody(t, "12345-deepl"))
	e.want(rec, http.StatusCreated)
	created := decode[scenarioView](t, rec)
	if !common.ValidID(created.ID) || created.Status != "draft" || created.Route != "12345-deepl" {
		t.Fatalf("created = %+v", created)
	}
	if loc := rec.Header().Get("Location"); loc != "/v1/voice/scenarios/"+created.ID {
		t.Errorf("Location = %q", loc)
	}

	rec = e.do("GET", "/v1/voice/scenarios", "")
	e.want(rec, http.StatusOK)
	items := decode[list[scenarioView]](t, rec).Items
	if len(items) != 1 {
		t.Fatalf("list = %s", rec.Body)
	}
	got := items[0]
	if got.ID != created.ID || got.Status != "draft" || got.Route != "12345-deepl" || got.Name != "translation-refund-es-en" {
		t.Errorf("listed = %+v", got)
	}
	if len(got.Turns) != 5 || got.Turns[0].Party != "caller" || got.Turns[1].Party != "agent" || got.Languages.Caller != "es-MX" {
		t.Errorf("turns or languages lost: %+v", got)
	}

	rec = e.do("GET", "/v1/voice/scenarios/"+created.ID, "")
	e.want(rec, http.StatusOK)
	if one := decode[scenarioView](t, rec); one.ID != created.ID || one.Status != "draft" {
		t.Errorf("get = %+v", one)
	}
}

func TestVoice_AC2_ListIsPagedAndProjectScoped(t *testing.T) {
	e := newEnv(t)
	e.enable()
	for range 3 {
		e.want(e.do("POST", "/v1/voice/scenarios", containsBody), http.StatusCreated)
	}
	rec := e.do("GET", "/v1/voice/scenarios?limit=2", "")
	page := decode[list[scenarioView]](t, rec)
	if len(page.Items) != 2 || page.NextCursor == nil {
		t.Fatalf("first page = %s", rec.Body)
	}
	rec = e.do("GET", "/v1/voice/scenarios?limit=2&cursor="+*page.NextCursor, "")
	last := decode[list[scenarioView]](t, rec)
	if len(last.Items) != 1 || last.NextCursor != nil || last.Items[0].ID <= page.Items[1].ID {
		t.Fatalf("second page = %s", rec.Body)
	}
	e.want(e.do("GET", "/v1/voice/scenarios?limit=0", ""), http.StatusBadRequest)

	other := e.do("GET", "/v1/voice/scenarios/"+page.Items[0].ID, "", "X-Forge-Project", "p-other")
	if other.Code != http.StatusForbidden {
		t.Fatalf("another project without the skill: %d %s", other.Code, other.Body)
	}
	e.skills.Enable("p-other", common.SkillManifest{Key: SkillKey})
	e.skillChanged("p-other", SkillKey)
	other = e.do("GET", "/v1/voice/scenarios/"+page.Items[0].ID, "", "X-Forge-Project", "p-other")
	e.want(other, http.StatusNotFound)
}

func TestVoice_AC3_CompileNumericNotEqualIs422WithLintRule(t *testing.T) {
	e := newEnv(t)
	e.enable()
	rec := e.do("POST", "/v1/voice/scenarios", statsNotEqualBody)
	e.want(rec, http.StatusCreated)
	id := decode[scenarioView](t, rec).ID

	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/compile", "")
	e.want(rec, http.StatusUnprocessableEntity)
	body := decode[errBody](t, rec)
	if body.Code != "lint_failed" {
		t.Errorf("code = %q", body.Code)
	}
	var found bool
	for _, it := range body.Lint {
		if it.Rule == "no_numeric_not_equal" && it.Level == "error" && it.Message != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("lint = %+v, want rule no_numeric_not_equal", body.Lint)
	}

	cur := decode[scenarioView](t, e.do("GET", "/v1/voice/scenarios/"+id, ""))
	if cur.Status != "draft" || cur.WavKey != "" || cur.TemplateKey != "" {
		t.Errorf("a failed compile changed the scenario: %+v", cur)
	}
	if got := e.objects.CallsTo("Put"); len(got) != 0 {
		t.Errorf("a failed compile stored %d objects", len(got))
	}
}

func TestVoice_AC3_CompileUnknownRouteIs422(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.want(e.do("GET", "/v1/voice/routes", ""), http.StatusOK)

	rec := e.do("POST", "/v1/voice/scenarios", strings.Replace(containsBody, "12345-deepl", "no-such-route", 1))
	e.want(rec, http.StatusUnprocessableEntity)
	if codeOf(t, rec) != "unknown_route" {
		t.Errorf("create with an unknown route: %s", rec.Body)
	}

	e.putScenario(Scenario{ID: "01HZZZZZZZZZZZZZZZZZZZZZZ1", ProjectID: testProject, Name: "orphan", Route: "no-such-route", Status: StatusDraft,
		Timeline: common.VoiceScenario{Name: "orphan", Route: "no-such-route", Turns: []common.VoiceTurn{{Party: "caller", Lang: "en-US", Text: "hi"}}}})
	rec = e.do("POST", "/v1/voice/scenarios/01HZZZZZZZZZZZZZZZZZZZZZZ1/compile", "")
	e.want(rec, http.StatusUnprocessableEntity)
	if codeOf(t, rec) != "unknown_route" {
		t.Fatalf("compile of a scenario whose route left the catalog: %s", rec.Body)
	}
}

func TestVoice_AC3_CompileStoresWavAndTemplate(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID

	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/compile", "")
	e.want(rec, http.StatusOK)
	got := decode[compileResponse](t, rec)
	if !strings.HasSuffix(got.WavKey, "/"+id+"/scenario.wav") || !strings.HasSuffix(got.TemplateKey, "/"+id+"/template.json") ||
		!strings.HasPrefix(got.WavKey, "voice/"+testProject+"/") {
		t.Errorf("keys = %q %q", got.WavKey, got.TemplateKey)
	}
	if got.AudioLength <= 0 || got.AudioPackets <= 0 || got.Lint == nil {
		t.Errorf("response = %+v", got)
	}
	for _, it := range got.Lint {
		if it.Level == "error" {
			t.Errorf("an error in a 200: %+v", it)
		}
	}
	if int(got.AudioLength*1000)/packetMs > got.AudioPackets {
		t.Errorf("%d packets cannot hold %.3f s", got.AudioPackets, got.AudioLength)
	}
	for _, key := range []string{got.WavKey, got.TemplateKey} {
		if _, err := e.objects.Head(context.Background(), key); err != nil {
			t.Errorf("object %s not stored: %v", key, err)
		}
	}
	cur := decode[scenarioView](t, e.do("GET", "/v1/voice/scenarios/"+id, ""))
	if cur.Status != "compiled" || cur.WavKey != got.WavKey || cur.TemplateKey != got.TemplateKey {
		t.Errorf("scenario after compile = %+v", cur)
	}
}

func TestVoice_AC4_RouteRequestOpensPendingApprovalWithMarkdown(t *testing.T) {
	e := newEnv(t)
	e.enable()

	rec := e.do("POST", "/v1/voice/route-requests",
		`{"dest":"12345-empathy","features":["empathy_scoring"],"languages":["es"],"reason":"Needed for HOS-42 AC-3\nsecond line `+"`x`"+`"}`)
	e.want(rec, http.StatusCreated)
	got := decode[routeRequestResponse](t, rec)
	if got.Kind != "route_request" || got.State != "pending" || got.ApprovalID == "" {
		t.Fatalf("response = %+v", got)
	}
	for _, want := range []string{"12345-empathy", "`empathy_scoring`", "`es`", "Needed for HOS-42 AC-3 second line 'x'", "not in the catalog", "u-qa"} {
		if !strings.Contains(got.Markdown, want) {
			t.Errorf("markdown lacks %q:\n%s", want, got.Markdown)
		}
	}
	if strings.Count(got.Markdown, "\n\n") > 2 || strings.Contains(got.Markdown, "`x`") {
		t.Errorf("free text broke out of its line:\n%s", got.Markdown)
	}

	ap, err := e.approvals.Await(context.Background(), got.ApprovalID)
	if !errors.Is(err, ports.ErrAwaiting) || ap.Kind != common.ApprovalKindRouteRequest || ap.State != common.ApprovalPending ||
		ap.Subject != "12345-empathy" || ap.ProjectID != testProject {
		t.Fatalf("approval = %+v, %v", ap, err)
	}
	if len(e.approvals.reqs) != 1 || !strings.Contains(string(e.approvals.reqs[0].Payload), `"markdown"`) ||
		!strings.Contains(string(e.approvals.reqs[0].Payload), `"empathy_scoring"`) {
		t.Fatalf("payload = %s", e.approvals.reqs)
	}
}

func TestVoice_AC4_RouteRequestForKnownRouteListsOnlyWhatIsMissing(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.want(e.do("GET", "/v1/voice/routes", ""), http.StatusOK)
	rec := e.do("POST", "/v1/voice/route-requests",
		`{"dest":"12345-deepl","features":["translation","empathy_scoring"],"flags":["EMPATHY_ON"],"languages":["es","pt"]}`)
	e.want(rec, http.StatusCreated)
	md := decode[routeRequestResponse](t, rec).Markdown
	if !strings.Contains(md, "in the catalog") || !strings.Contains(md, "`empathy_scoring`") || strings.Contains(md, "`translation`") ||
		!strings.Contains(md, "`pt`") || strings.Contains(md, "`es`") || !strings.Contains(md, "`EMPATHY_ON`") {
		t.Errorf("markdown:\n%s", md)
	}
}

func TestVoice_AC4_RouteRequestValidation(t *testing.T) {
	e := newEnv(t)
	e.enable()
	for name, body := range map[string]string{
		"no dest":       `{"features":["x"]}`,
		"bad dest":      `{"dest":"a b","features":["x"]}`,
		"nothing asked": `{"dest":"r1"}`,
		"long reason":   `{"dest":"r1","features":["x"],"reason":"` + strings.Repeat("a", 2001) + `"}`,
	} {
		rec := e.do("POST", "/v1/voice/route-requests", body)
		if rec.Code != http.StatusUnprocessableEntity || codeOf(t, rec) != "invalid_request" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	e.want(e.do("POST", "/v1/voice/route-requests", `{"dest":"r1","features":["x"],"extra":1}`), http.StatusBadRequest)
	if n := len(e.approvals.reqs); n != 0 {
		t.Errorf("%d approvals opened by invalid requests", n)
	}
}

func TestVoice_AC4_RouteRequestWithoutApprovalsIs501(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.Approvals = nil })
	e.enable()
	rec := e.do("POST", "/v1/voice/route-requests", `{"dest":"r1","features":["x"]}`)
	if rec.Code != http.StatusNotImplemented || codeOf(t, rec) != "not_implemented" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestVoice_AC5_FakeEnginesServeGatingCrudValidationCompileAndRouteRequest(t *testing.T) {
	e := newEnv(t, func(c *Config) { c.Compiler = fakes.NewTwowayCompiler() })
	e.want(e.do("GET", "/v1/voice/scenarios", ""), http.StatusForbidden)
	e.enable()

	rec := e.do("POST", "/v1/voice/scenarios", containsBody)
	e.want(rec, http.StatusCreated)
	id := decode[scenarioView](t, rec).ID
	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/compile", "")
	e.want(rec, http.StatusOK)
	if got := decode[compileResponse](t, rec); got.TemplateKey == "" || got.AudioPackets == 0 {
		t.Errorf("compile on fakes = %+v", got)
	}
	if len(e.objects.CallsTo("Put")) != 2 {
		t.Errorf("fake object store calls = %v", e.objects.Calls())
	}

	e.putScenario(Scenario{ID: "01HZZZZZZZZZZZZZZZZZZZZZZ2", ProjectID: testProject, Name: "no-op", Route: "12345-deepl", Status: StatusDraft,
		Timeline: common.VoiceScenario{Name: "no-op", Route: "12345-deepl", Turns: []common.VoiceTurn{{Party: "caller", Lang: "en-US", Text: "hi"}},
			Expectations: []common.VoiceExpectation{{Source: "STATS", Location: "errors", Expected: []byte(`"0"`), ACID: "AC-1"}}}})
	rec = e.do("POST", "/v1/voice/scenarios/01HZZZZZZZZZZZZZZZZZZZZZZ2/compile", "")
	e.want(rec, http.StatusUnprocessableEntity)
	if body := decode[errBody](t, rec); body.Code != "lint_failed" || len(body.Lint) == 0 || body.Lint[0].Level != "error" || body.Lint[0].Rule != "lint" {
		t.Errorf("fake compiler lint = %s", rec.Body)
	}

	e.want(e.do("POST", "/v1/voice/route-requests", `{"dest":"12345-empathy","features":["empathy_scoring"]}`), http.StatusCreated)
}

func TestVoice_CompileWithoutEnginesIs501ButCrudWorks(t *testing.T) {
	for name, edit := range map[string]func(*Config){
		"synthesizer": func(c *Config) { c.Synthesizer = nil },
		"mixer":       func(c *Config) { c.Mixer = nil },
		"compiler":    func(c *Config) { c.Compiler = nil },
		"objects":     func(c *Config) { c.Objects = nil },
	} {
		e := newEnv(t, edit)
		e.enable()
		id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID
		rec := e.do("POST", "/v1/voice/scenarios/"+id+"/compile", "")
		if rec.Code != http.StatusNotImplemented || codeOf(t, rec) != "not_implemented" {
			t.Errorf("without %s: %d %s", name, rec.Code, rec.Body)
		}
		e.want(e.do("GET", "/v1/voice/scenarios/"+id, ""), http.StatusOK)
	}
}

func TestVoice_ReplayPromoteWithoutEnginesAre501(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID
	for _, rc := range []routeCall{{"GET", "/replay"}, {"POST", "/promote"}} {
		rec := e.do(rc.method, "/v1/voice/scenarios/"+id+rc.path, "")
		if rec.Code != http.StatusNotImplemented || codeOf(t, rec) != "not_implemented" {
			t.Errorf("%s %s: %d %s", rc.method, rc.path, rec.Code, rec.Body)
		}
	}
	none := newEnv(t, func(c *Config) { c.Runs = nil })
	none.enable()
	nid := decode[scenarioView](t, none.do("POST", "/v1/voice/scenarios", containsBody)).ID
	if rec := none.do("POST", "/v1/voice/scenarios/"+nid+"/run", ""); rec.Code != http.StatusNotImplemented {
		t.Errorf("run without a runs port: %d %s", rec.Code, rec.Body)
	}
}

func TestVoice_CrudUpdateResetsCompileAndDeleteRemoves(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID
	e.want(e.do("POST", "/v1/voice/scenarios/"+id+"/compile", ""), http.StatusOK)

	rec := e.do("PUT", "/v1/voice/scenarios/"+id, strings.Replace(containsBody, "refund-said", "refund-said-v2", 1))
	e.want(rec, http.StatusOK)
	upd := decode[scenarioView](t, rec)
	if upd.ID != id || upd.Name != "refund-said-v2" || upd.Status != "draft" || upd.WavKey != "" || upd.TemplateKey != "" {
		t.Fatalf("updated = %+v", upd)
	}
	if got := decode[scenarioView](t, e.do("GET", "/v1/voice/scenarios/"+id, "")); got.Name != "refund-said-v2" || got.Status != "draft" {
		t.Errorf("stored = %+v", got)
	}
	e.want(e.do("PUT", "/v1/voice/scenarios/"+id, strings.Replace(containsBody, "12345-deepl", "nope", 1)), http.StatusUnprocessableEntity)
	e.want(e.do("PUT", "/v1/voice/scenarios/missing", containsBody), http.StatusNotFound)

	e.want(e.do("DELETE", "/v1/voice/scenarios/"+id, ""), http.StatusNoContent)
	e.want(e.do("GET", "/v1/voice/scenarios/"+id, ""), http.StatusNotFound)
	e.want(e.do("DELETE", "/v1/voice/scenarios/"+id, ""), http.StatusNotFound)
	e.want(e.do("POST", "/v1/voice/scenarios/"+id+"/compile", ""), http.StatusNotFound)
}

func TestVoice_CreateValidation(t *testing.T) {
	e := newEnv(t)
	e.enable()
	valid := containsBody
	cases := map[string]struct {
		body   string
		status int
		code   string
	}{
		"not json":         {`{`, http.StatusBadRequest, "bad_request"},
		"empty":            {``, http.StatusBadRequest, "bad_request"},
		"missing turns":    {`{"name":"x","route":"12345-deepl"}`, http.StatusUnprocessableEntity, "invalid_scenario"},
		"missing route":    {`{"name":"x","turns":[{"party":"caller","lang":"en-US","text":"hi"}]}`, http.StatusUnprocessableEntity, "invalid_scenario"},
		"bad party":        {`{"name":"x","route":"12345-deepl","turns":[{"party":"robot","lang":"en-US","text":"hi"}]}`, http.StatusUnprocessableEntity, "invalid_scenario"},
		"unknown field":    {strings.Replace(valid, `"name"`, `"title": "t", "name"`, 1), http.StatusUnprocessableEntity, "invalid_scenario"},
		"tenant keys drop": {strings.Replace(valid, `"name"`, `"projectId": "p-other", "name"`, 1), http.StatusCreated, ""},
	}
	for name, c := range cases {
		rec := e.do("POST", "/v1/voice/scenarios", c.body)
		if rec.Code != c.status || (c.code != "" && codeOf(t, rec) != c.code) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}

	rec := e.do("POST", "/v1/voice/scenarios", strings.Replace(valid, `,"acId":"AC-1"`, ``, 1))
	e.want(rec, http.StatusUnprocessableEntity)
	body := decode[errBody](t, rec)
	if body.Code != "invalid_scenario" || len(body.Issues) != 1 || body.Issues[0].Path != "expectations[0].acId" {
		t.Errorf("rule violations = %s", rec.Body)
	}

	rec = e.do("POST", "/v1/voice/scenarios", strings.Replace(valid, `"op":"ContainsI","expected":"refund"`, `"op":"!=","expected":5`, 1))
	e.want(rec, http.StatusUnprocessableEntity)
	if body := decode[errBody](t, rec); len(body.Issues) == 0 || !strings.Contains(body.Issues[0].Message, "numeric !=") {
		t.Errorf("a numeric != in the scenario: %s", rec.Body)
	}
}

func TestVoice_RouteCatalogCrud(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.want(e.do("GET", "/v1/voice/routes", ""), http.StatusOK)

	rec := e.do("POST", "/v1/voice/routes", `{"dest":"12345-empathy","features":["empathy_scoring"],"languages":["es"],"vendors":["x"],"requiredSecrets":["S1"],"enabledIn":["ci"],"costClass":"low","greetingLeadInMs":2500,"notes":"n"}`)
	e.want(rec, http.StatusCreated)
	if r := decode[Route](t, rec); r.Dest != "12345-empathy" || r.GreetingLeadInMs != 2500 || r.CostClass != "low" {
		t.Errorf("created = %+v", r)
	}
	e.want(e.do("POST", "/v1/voice/routes", `{"dest":"12345-empathy"}`), http.StatusConflict)

	rec = e.do("PUT", "/v1/voice/routes/12345-empathy", `{"features":["empathy_scoring","qa_scoring"],"languages":["es","en"],"costClass":"high"}`)
	e.want(rec, http.StatusOK)
	if r := decode[Route](t, rec); r.Dest != "12345-empathy" || r.CostClass != "high" || len(r.Features) != 2 {
		t.Errorf("updated = %+v", r)
	}
	var found Route
	for _, r := range decode[list[Route]](t, e.do("GET", "/v1/voice/routes", "")).Items {
		if r.Dest == "12345-empathy" {
			found = r
		}
	}
	if found.CostClass != "high" || !slices.Equal(found.Languages, []string{"es", "en"}) || found.GreetingLeadInMs != 0 {
		t.Errorf("listed = %+v", found)
	}

	e.want(e.do("PUT", "/v1/voice/routes/missing", `{"features":[]}`), http.StatusNotFound)
	e.want(e.do("PUT", "/v1/voice/routes/12345-empathy", `{"dest":"other"}`), http.StatusBadRequest)
	e.want(e.do("PUT", "/v1/voice/routes/12345-empathy", `{"nope":1}`), http.StatusBadRequest)
	for name, body := range map[string]string{
		"bad dest":   `{"dest":"a b"}`,
		"bad cost":   `{"dest":"r2","costClass":"free"}`,
		"negative":   `{"dest":"r2","greetingLeadInMs":-1}`,
		"empty item": `{"dest":"r2","features":[""]}`,
	} {
		rec := e.do("POST", "/v1/voice/routes", body)
		if rec.Code != http.StatusUnprocessableEntity || codeOf(t, rec) != "invalid_route" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}

func TestVoice_ArtifactSourceRegistry(t *testing.T) {
	e := newEnv(t)
	e.enable()
	e.want(e.do("GET", "/v1/voice/artifact-sources", ""), http.StatusOK)

	rec := e.do("POST", "/v1/voice/artifact-sources", `{"source":"EMPATHY","objectSuffix":"_empathy","fieldMap":{"score":"int"},"wellKnownPaths":["score"],"sampleKey":"samples/empathy.json"}`)
	e.want(rec, http.StatusCreated)
	if s := decode[Source](t, rec); s.Source != "EMPATHY" || !s.Required || s.FieldMap["score"] != "int" || s.SampleKey != "samples/empathy.json" {
		t.Errorf("created = %+v", s)
	}
	rec = e.do("POST", "/v1/voice/artifact-sources", `{"source":"OPTIONAL_ONE","required":false}`)
	e.want(rec, http.StatusCreated)
	if s := decode[Source](t, rec); s.Required || s.FieldMap == nil || s.WellKnownPaths == nil {
		t.Errorf("optional source = %+v", s)
	}
	e.want(e.do("POST", "/v1/voice/artifact-sources", `{"source":"EMPATHY"}`), http.StatusConflict)

	names := []string{}
	for _, s := range decode[list[Source]](t, e.do("GET", "/v1/voice/artifact-sources", "")).Items {
		names = append(names, s.Source)
	}
	if !slices.Equal(names, []string{"TRANSCRIPT", "STATS", "QA", "SCORE", "EMPATHY", "OPTIONAL_ONE"}) {
		t.Errorf("sources = %v", names)
	}

	for name, body := range map[string]string{
		"lower case":  `{"source":"empathy"}`,
		"bad suffix":  `{"source":"X","objectSuffix":"a/b"}`,
		"bad type":    `{"source":"X","fieldMap":{"a":"float"}}`,
		"empty path":  `{"source":"X","wellKnownPaths":[""]}`,
		"empty field": `{"source":"X","fieldMap":{"":"int"}}`,
	} {
		rec := e.do("POST", "/v1/voice/artifact-sources", body)
		if rec.Code != http.StatusUnprocessableEntity || codeOf(t, rec) != "invalid_source" {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	e.want(e.do("POST", "/v1/voice/artifact-sources", `{"source":"X","nope":1}`), http.StatusBadRequest)
}

func TestVoice_RunScenario(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID

	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/run", "")
	e.want(rec, http.StatusConflict)
	if codeOf(t, rec) != "not_compiled" {
		t.Fatalf("run before compile: %s", rec.Body)
	}
	e.want(e.do("POST", "/v1/voice/scenarios/"+id+"/compile", ""), http.StatusOK)

	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/run", "")
	e.want(rec, http.StatusAccepted)
	run := decode[runResponse](t, rec)
	if run.RunID == "" || run.ScenarioID != id || run.TicketRef != "voice:"+id || run.Status != "running" {
		t.Fatalf("run = %+v", run)
	}
	cur := decode[scenarioView](t, e.do("GET", "/v1/voice/scenarios/"+id, ""))
	if cur.Status != "run" || cur.LastRunID != run.RunID {
		t.Errorf("scenario after run = %+v", cur)
	}

	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/run", "")
	e.want(rec, http.StatusConflict)
	if codeOf(t, rec) != "run_locked" {
		t.Errorf("second run while the first is in flight: %s", rec.Body)
	}

	if err := e.runs.SetStatus(run.RunID, common.RunStatusPass); err != nil {
		t.Fatal(err)
	}
	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/run", "", "Idempotency-Key", "k1")
	e.want(rec, http.StatusAccepted)
	if second := decode[runResponse](t, rec); second.RunID == run.RunID {
		t.Errorf("a finished run was reused: %+v", second)
	}
}

func TestVoice_RunAttachesToAnExistingRunOfATicket(t *testing.T) {
	e := newEnv(t)
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID
	e.want(e.do("POST", "/v1/voice/scenarios/"+id+"/compile", ""), http.StatusOK)
	ticket, err := e.runs.Start(context.Background(), testProject, common.RunRequest{TicketRef: "HOS-42"})
	if err != nil {
		t.Fatal(err)
	}

	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/run", `{"runId":"`+ticket.ID+`"}`)
	e.want(rec, http.StatusBadRequest)
	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/run", `{"runId":"nope","ticketRef":"HOS-42"}`)
	e.want(rec, http.StatusNotFound)
	if codeOf(t, rec) != "run_not_found" {
		t.Errorf("unknown run: %s", rec.Body)
	}
	e.want(e.do("POST", "/v1/voice/scenarios/"+id+"/run", `{"bogus":1}`), http.StatusBadRequest)

	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/run", `{"runId":"`+ticket.ID+`","ticketRef":"HOS-42"}`)
	e.want(rec, http.StatusAccepted)
	if got := decode[runResponse](t, rec); got.RunID != ticket.ID || got.TicketRef != "HOS-42" {
		t.Errorf("attached = %+v", got)
	}
	if cur := decode[scenarioView](t, e.do("GET", "/v1/voice/scenarios/"+id, "")); cur.LastRunID != ticket.ID || cur.Status != "run" {
		t.Errorf("scenario = %+v", cur)
	}
	if n := len(e.runs.CallsTo("Start")); n != 1 {
		t.Errorf("attaching started %d runs", n-1)
	}
}

type fakeReplay struct {
	out replay.Output
	err error
	got Scenario
}

func (f *fakeReplay) Replay(_ context.Context, _ string, s Scenario) (replay.Output, error) {
	f.got = s
	return f.out, f.err
}

func TestVoice_ReplayServesHTMLWithTheRendererPolicy(t *testing.T) {
	src := &fakeReplay{out: replay.Output{HTML: "<!doctype html><title>replay</title>", CSP: "default-src 'none'; script-src 'nonce-abc'", Nonce: "abc"}}
	e := newEnv(t, func(c *Config) { c.Replay = src })
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID

	rec := e.do("GET", "/v1/voice/scenarios/"+id+"/replay", "")
	e.want(rec, http.StatusOK)
	if rec.Body.String() != src.out.HTML {
		t.Errorf("body = %q", rec.Body)
	}
	h := rec.Header()
	if h.Get("Content-Type") != "text/html; charset=utf-8" || h.Get("Content-Security-Policy") != src.out.CSP ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "private, no-store" {
		t.Errorf("headers = %v", h)
	}
	if src.got.ID != id {
		t.Errorf("renderer got scenario %q", src.got.ID)
	}

	src.err = ports.ErrNotFound
	rec = e.do("GET", "/v1/voice/scenarios/"+id+"/replay", "")
	e.want(rec, http.StatusNotFound)
	if codeOf(t, rec) != "no_replay" {
		t.Errorf("no run yet: %s", rec.Body)
	}
	e.want(e.do("GET", "/v1/voice/scenarios/missing/replay", ""), http.StatusNotFound)
}

type fakePromoter struct {
	got Promotion
	url string
	err error
}

func (f *fakePromoter) Promote(_ context.Context, p Promotion) (string, error) {
	f.got = p
	return f.url, f.err
}

func TestVoice_PromoteOpensPullRequestForACompiledScenario(t *testing.T) {
	pr := &fakePromoter{url: "https://bitbucket.example/pr/7"}
	e := newEnv(t, func(c *Config) { c.Promoter = pr })
	e.enable()
	id := decode[scenarioView](t, e.do("POST", "/v1/voice/scenarios", containsBody)).ID

	rec := e.do("POST", "/v1/voice/scenarios/"+id+"/promote", "")
	e.want(rec, http.StatusConflict)
	if codeOf(t, rec) != "not_compiled" {
		t.Errorf("promote before compile: %s", rec.Body)
	}

	compiled := decode[compileResponse](t, e.do("POST", "/v1/voice/scenarios/"+id+"/compile", ""))
	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/promote", "")
	e.want(rec, http.StatusCreated)
	if got := decode[promoteResponse](t, rec); got.PRURL != pr.url {
		t.Errorf("prUrl = %q", got.PRURL)
	}
	if pr.got.ProjectID != testProject || pr.got.WavKey != compiled.WavKey || pr.got.TemplateKey != compiled.TemplateKey || pr.got.Scenario.ID != id {
		t.Errorf("promotion = %+v", pr.got)
	}
	if cur := decode[scenarioView](t, e.do("GET", "/v1/voice/scenarios/"+id, "")); cur.Status != "promoted" {
		t.Errorf("status = %s", cur.Status)
	}

	pr.err = errors.New("scm down")
	rec = e.do("POST", "/v1/voice/scenarios/"+id+"/promote", "")
	e.want(rec, http.StatusInternalServerError)
	if strings.Contains(rec.Body.String(), "scm down") {
		t.Errorf("internal error leaked: %s", rec.Body)
	}
}

func TestVoice_LintItemsParsesRuleCodes(t *testing.T) {
	got := lintItems(common.LintReport{
		Errors:        []string{"no_numeric_not_equal: t1: there is no numeric != (use Range)", "expectation 1 has no operation"},
		Warnings:      []string{"tolerance_ignored: tolerance 0.5 is not applied"},
		Unexpressible: []string{"AC-1 (ContainsI): no artifact source \"X\""},
	})
	want := []lintItem{
		{"error", "no_numeric_not_equal", "t1: there is no numeric != (use Range)"},
		{"error", "lint", "expectation 1 has no operation"},
		{"warning", "tolerance_ignored", "tolerance 0.5 is not applied"},
		{"warning", "unexpressible", "AC-1 (ContainsI): no artifact source \"X\""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("lint items = %+v", got)
	}
	if got := lintItems(common.LintReport{}); got == nil || len(got) != 0 {
		t.Errorf("an empty report must be an empty list, got %#v", got)
	}
}

func TestVoice_ParseSeedRejectsRowsWithoutAKey(t *testing.T) {
	if _, _, err := parseSeed([]byte("e2e:\n  twoway:\n    routes:\n      - { description: x }\n")); err == nil {
		t.Error("a route without a user was accepted")
	}
	if _, _, err := parseSeed([]byte("e2e:\n  twoway:\n    artifacts:\n      - { objectSuffix: x }\n")); err == nil {
		t.Error("an artifact without a source was accepted")
	}
	if _, _, err := parseSeed([]byte("e2e: [")); err == nil {
		t.Error("broken yaml was accepted")
	}
	routes, sources, err := parseSeed([]byte("e2e:\n  twoway:\n    routes:\n      - { user: r1, languages: { source: en-US, target: en-GB } }\n"))
	if err != nil || len(sources) != 0 || len(routes) != 1 || routes[0].CostClass != "medium" || !slices.Equal(routes[0].Languages, []string{"en"}) {
		t.Errorf("minimal route = %+v %v", routes, err)
	}
}

func TestVoice_RouteRequestMarkdownEscapesFreeText(t *testing.T) {
	md := RenderRouteRequest(RouteRequest{Dest: "r`1", Features: []string{"a`b"}, Reason: "x\r\n# heading"}, false, Route{}, "")
	if strings.Contains(md, "\n# heading") || strings.Count(md, "`")%2 != 0 || strings.Contains(md, "a`b") {
		t.Errorf("markdown:\n%s", md)
	}
}
