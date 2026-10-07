package skills_test

import (
	"bufio"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/cmd/qa-api/handlers/skills"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
)

func TestSkills_AC1_freshProjectListsBasePackWithoutTwoway(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	if err := skills.PinBasePack(context.Background(), h.store, projectHOS, skills.DefaultBasePack); err != nil {
		t.Fatal(err)
	}

	var all []skills.ProjectSkill
	cursor := ""
	for range 10 {
		rec := h.get("/v1/skills?limit=5&cursor="+cursor, tokViewer)
		mustStatus(t, rec, http.StatusOK)
		p := decode[page[skills.ProjectSkill]](t, rec)
		all = append(all, p.Items...)
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if len(all) != len(skills.DefaultBasePack) {
		t.Fatalf("listed %d skills, want the %d of the base pack", len(all), len(skills.DefaultBasePack))
	}
	seen := map[string]bool{}
	for _, s := range all {
		seen[s.SkillKey] = true
		if !s.Enabled || s.Version != "1.0.0" || s.Origin != skills.OriginBundled {
			t.Errorf("%s: enabled=%v version=%q origin=%q", s.SkillKey, s.Enabled, s.Version, s.Origin)
		}
	}
	for _, k := range skills.DefaultBasePack {
		if !seen[k] {
			t.Errorf("base pack skill %s is not listed", k)
		}
	}
	if seen[skills.TwowayKey] {
		t.Errorf("%s must not be in a fresh project's list", skills.TwowayKey)
	}
	if err := skills.PinBasePack(context.Background(), h.store, projectHOS, []string{skills.TwowayKey}); err == nil {
		t.Error("PinBasePack accepted the twoway skill")
	}
}

func TestSkills_AC2_disablingTwowayGatesVoiceAndPublishesEvent(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()

	rec := h.json(http.MethodPatch, "/v1/skills/"+skills.TwowayKey, tokAdmin, `{"enabled":true}`)
	mustStatus(t, rec, http.StatusOK)
	if on, err := h.svc.Enabled(context.Background(), projectHOS, skills.TwowayKey); err != nil || !on {
		t.Fatalf("Enabled after enabling = %v, %v", on, err)
	}

	voice := voiceRoute(h)
	if got := voice(projectHOS); got.Code != http.StatusOK {
		t.Fatalf("voice route with twoway enabled = %d", got.Code)
	}

	rec = h.json(http.MethodPatch, "/v1/skills/"+skills.TwowayKey, tokAdmin, `{"enabled":false}`)
	mustStatus(t, rec, http.StatusOK)
	if decode[skills.ProjectSkill](t, rec).Enabled {
		t.Error("PATCH response still says enabled")
	}

	got := voice(projectHOS)
	mustStatus(t, got, http.StatusForbidden)
	if body := decode[errBody](t, got); body.Code != skills.CodeSkillDisabled {
		t.Errorf("voice route code = %q, want skill_disabled", body.Code)
	}
	if on, err := h.svc.Enabled(context.Background(), projectHOS, skills.TwowayKey); err != nil || on {
		t.Errorf("Enabled after disabling = %v, %v; want false", on, err)
	}
	if on, _ := h.svc.Enabled(context.Background(), projectHOS, "no-such-skill"); on {
		t.Error("an unknown skill is enabled")
	}

	changed := h.events(bus.TypeSkillChanged)
	if len(changed) != 2 {
		t.Fatalf("%d com.forgeqa.skill.changed events, want 2 (enable, disable)", len(changed))
	}
	last := changed[len(changed)-1].Data
	if last["action"] != skills.ActionDisable || last["skillKey"] != skills.TwowayKey || last["projectId"] != projectHOS {
		t.Errorf("disable event data = %v", last)
	}
}

// voiceRoute is what A-018 mounts: a handler behind RequireEnabled.
func voiceRoute(h *harness) func(project string) *httptest.ResponseRecorder {
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	gated := skills.RequireEnabled(h.svc, skills.TwowayKey)(ok)
	return func(project string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/v1/voice/scenarios", nil)
		req = req.WithContext(auth.WithProject(req.Context(), project))
		rec := httptest.NewRecorder()
		gated.ServeHTTP(rec, req)
		return rec
	}
}

func TestSkills_AC3_importWithoutRunnerIs422AndStoresNothing(t *testing.T) {
	h := newHarness(t)
	z := zipOf(t, map[string]string{
		"skill.yaml": skillYAML("no-runner", "1.0.0", false),
		"SKILL.md":   "# no-runner\n",
	})
	rec := h.upload(tokAdmin, z)
	mustStatus(t, rec, http.StatusUnprocessableEntity)
	body := decode[errBody](t, rec)
	if body.Code != skills.CodeInvalidManifest {
		t.Errorf("code = %q", body.Code)
	}
	var pointers []string
	for _, e := range body.Errors {
		pointers = append(pointers, e.Pointer)
	}
	if !contains(pointers, "/execution/runner") {
		t.Errorf("pointers = %v, want /execution/runner", pointers)
	}
	rows, _ := h.store.CatalogRows(context.Background(), projectHOS, "no-runner")
	if len(rows) != 0 {
		t.Errorf("a qa_skills row was stored: %+v", rows)
	}
	if len(h.events(bus.TypeSkillChanged)) != 0 {
		t.Error("an invalid import published an event")
	}
}

func contains(xs []string, want string) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func TestSkills_AC4_deleteIsGuardedByReferences(t *testing.T) {
	h := newHarness(t)
	h.seed(skills.OriginImported, projectHOS, manifest("my-skill", "1.0.0", common.CostClassLow, false))
	h.store.AddRunCase("my-skill")

	rec := h.json(http.MethodDelete, "/v1/skills/my-skill", tokAdmin, "")
	mustStatus(t, rec, http.StatusConflict)
	body := decode[errBody](t, rec)
	if body.Code != skills.CodeReferenced || body.Counts.RunCases != 1 || body.Counts.TestAssets != 0 || body.Counts.ProjectSkills != 0 {
		t.Fatalf("body = %+v", body)
	}
	if !strings.Contains(rec.Body.String(), `"counts":{"runCases":1}`) {
		t.Errorf("counts lists zero entries: %s", rec.Body.String())
	}
	if rows, _ := h.store.CatalogRows(context.Background(), projectHOS, "my-skill"); len(rows) != 1 {
		t.Fatal("the guarded delete removed the row")
	}

	h.store.RemoveRunCases("my-skill")
	mustStatus(t, h.json(http.MethodDelete, "/v1/skills/my-skill", tokAdmin, ""), http.StatusNoContent)
	if rows, _ := h.store.CatalogRows(context.Background(), projectHOS, "my-skill"); len(rows) != 0 {
		t.Error("the row survived a permitted delete")
	}
	if ev := h.events(bus.TypeSkillChanged); len(ev) != 1 || ev[0].Data["action"] != skills.ActionDelete {
		t.Errorf("delete events = %v", ev)
	}
	mustStatus(t, h.json(http.MethodDelete, "/v1/skills/my-skill", tokAdmin, ""), http.StatusNotFound)
}

func TestSkills_AC5_selftestRunsInTheSandboxAndStreamsCompletion(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	h.runtime.OnExecute("redis-inject", common.SuiteResult{Status: common.TestStatusPass, DurationMs: 1200})

	rec := h.json(http.MethodPost, "/v1/skills/redis-inject/selftest", tokQA, "")
	mustStatus(t, rec, http.StatusAccepted)
	started := decode[skills.SelfTest](t, rec)
	if started.Status != skills.SelfTestRunning || started.ID == "" || started.Version != "1.2.0" {
		t.Fatalf("202 body = %+v", started)
	}

	rec = h.get("/v1/skills/redis-inject/selftest", tokViewer)
	mustStatus(t, rec, http.StatusOK)
	row := decode[skills.SelfTest](t, rec)
	if row.ID != started.ID || row.Status != skills.SelfTestOK || row.Output == nil || row.Output.Status != common.TestStatusPass {
		t.Fatalf("polled row = %+v", row)
	}
	if calls := h.runtime.CallsTo("SelfTest"); len(calls) != 1 || calls[0].Args[0] != "redis-inject" {
		t.Errorf("runtime SelfTest calls = %v", calls)
	}

	rec = h.get("/v1/skills/redis-inject/selftest/events", tokViewer)
	mustStatus(t, rec, http.StatusOK)
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("content type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "event: completed\n") || !strings.Contains(rec.Body.String(), `"status":"ok"`) {
		t.Errorf("stream = %q", rec.Body.String())
	}
}

func TestSkills_AC5_liveStreamEmitsStartedThenCompleted(t *testing.T) {
	h := newDeferredHarness(t)
	h.seedBasePack()
	h.runtime.OnExecute("redis-inject", common.SuiteResult{Status: common.TestStatusPass})
	srv := httptest.NewServer(h.handler)
	defer srv.Close()

	call := func(method, path, token string) *http.Response {
		r, err := http.NewRequest(method, srv.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set(auth.HeaderProject, projectHOS)
		resp, err := srv.Client().Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	stream := call(http.MethodGet, "/v1/skills/redis-inject/selftest/events", tokViewer)
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("stream status = %d", stream.StatusCode)
	}
	post := call(http.MethodPost, "/v1/skills/redis-inject/selftest", tokQA)
	_ = post.Body.Close()
	if post.StatusCode != http.StatusAccepted {
		t.Fatalf("POST status = %d", post.StatusCode)
	}

	lines := make(chan string, 16)
	go func() {
		sc := bufio.NewScanner(stream.Body)
		for sc.Scan() {
			lines <- sc.Text()
		}
		close(lines)
	}()
	h.runJobs()

	var events []string
	deadline := time.After(5 * time.Second)
loop:
	for {
		select {
		case l, ok := <-lines:
			if !ok {
				break loop
			}
			if name, found := strings.CutPrefix(l, "event: "); found {
				events = append(events, name)
			}
		case <-deadline:
			t.Fatalf("stream did not finish; events so far %v", events)
		}
	}
	if len(events) != 2 || events[0] != skills.EventStarted || events[1] != skills.EventCompleted {
		t.Errorf("events = %v, want [started completed]", events)
	}
}

func TestSkills_AC6_selftestOutcomes(t *testing.T) {
	cases := []struct {
		name   string
		expect string
		result common.SuiteResult
		err    error
		panics bool
		want   string
	}{
		{"pass expected and passed", "pass", common.SuiteResult{Status: common.TestStatusPass}, nil, false, skills.SelfTestOK},
		{"pass expected but failed", "pass", common.SuiteResult{Status: common.TestStatusFail}, nil, false, skills.SelfTestFailed},
		{"fail expected and failed", "fail", common.SuiteResult{Status: common.TestStatusFail}, nil, false, skills.SelfTestOK},
		{"suite errored", "pass", common.SuiteResult{Status: common.TestStatusError}, nil, false, skills.SelfTestError},
		{"runtime error", "pass", common.SuiteResult{}, errors.New("sandbox down"), true, skills.SelfTestError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			m := manifest("redis-inject", "1.2.0", common.CostClassLow, true)
			m.SelfTest.Expect = tc.expect
			h.seed(skills.OriginBundled, "", m)
			h.runtime.OnExecute("redis-inject", tc.result)
			if tc.err != nil {
				h.runtime.FailWith("SelfTest", tc.err)
			}
			mustStatus(t, h.json(http.MethodPost, "/v1/skills/redis-inject/selftest", tokQA, ""), http.StatusAccepted)
			row := decode[skills.SelfTest](t, h.get("/v1/skills/redis-inject/selftest", tokQA))
			if row.Status != tc.want {
				t.Errorf("status = %q, want %q (error %q)", row.Status, tc.want, row.Error)
			}
			if tc.err != nil && strings.Contains(row.Error, "sandbox down") {
				t.Errorf("the runtime error text leaked: %q", row.Error)
			}
		})
	}
}

func TestSkills_AC6_selftestGuards(t *testing.T) {
	h := newHarness(t)
	h.seed(skills.OriginBundled, "", manifest("no-selftest", "1.0.0", common.CostClassLow, false))
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/no-selftest/selftest", tokQA, ""), http.StatusUnprocessableEntity)
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/missing/selftest", tokQA, ""), http.StatusNotFound)
	mustStatus(t, h.get("/v1/skills/no-selftest/selftest", tokQA), http.StatusNotFound)
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/no-selftest/selftest", tokViewer, ""), http.StatusForbidden)
}

func TestSkills_AC6_catalogListsEveryRowAndPages(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	h.seed(skills.OriginBundled, "", manifest("redis-inject", "1.10.0", common.CostClassLow, true))
	h.seed(skills.OriginImported, "p-loom", manifest("loom-only", "1.0.0", common.CostClassLow, false))

	var rows []skills.CatalogEntry
	cursor := ""
	for range 40 {
		rec := h.get("/v1/skills/catalog?limit=4&cursor="+cursor, tokViewer)
		mustStatus(t, rec, http.StatusOK)
		p := decode[page[skills.CatalogEntry]](t, rec)
		rows = append(rows, p.Items...)
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if want := len(skills.DefaultBasePack) + 3; len(rows) != want {
		t.Fatalf("catalog has %d rows, want %d (other project's import excluded)", len(rows), want)
	}
	var redis []string
	for _, r := range rows {
		if r.Key == "loom-only" {
			t.Error("another project's imported skill is in the catalog")
		}
		if r.Key == "redis-inject" {
			redis = append(redis, r.Version)
		}
		if r.Title == "" || r.Origin == "" || r.Maturity == "" || len(r.Proves) == 0 || r.SourceDigest == "" {
			t.Errorf("row %s@%s is missing a field: %+v", r.Key, r.Version, r)
		}
	}
	if strings.Join(redis, ",") != "1.2.0,1.10.0" {
		t.Errorf("redis-inject versions = %v, want ascending by semver", redis)
	}
	mustStatus(t, h.get("/v1/skills/catalog?cursor=bm9wZQ", tokViewer), http.StatusBadRequest)
}

func TestSkills_AC6_patchPinsEnablesAndRefusesUnknownVersions(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	h.seed(skills.OriginBundled, "", manifest("redis-inject", "1.3.0", common.CostClassLow, true))

	rec := h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"version":"1.2.0","enabled":true}`)
	mustStatus(t, rec, http.StatusOK)
	got := decode[skills.ProjectSkill](t, rec)
	if got.Version != "1.2.0" || !got.Enabled || got.Origin != skills.OriginBundled {
		t.Fatalf("pin = %+v", got)
	}
	rec = h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"version":"1.3.0"}`)
	mustStatus(t, rec, http.StatusOK)
	got = decode[skills.ProjectSkill](t, rec)
	if got.Version != "1.3.0" || !got.Enabled {
		t.Fatalf("version-only patch changed the enabled flag: %+v", got)
	}
	again := h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"version":"1.3.0"}`)
	if again.Body.String() != rec.Body.String() {
		t.Errorf("PATCH is not idempotent: %s vs %s", again.Body.String(), rec.Body.String())
	}

	rec = h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"version":"9.9.9"}`)
	mustStatus(t, rec, http.StatusConflict)
	if decode[errBody](t, rec).Code != skills.CodeUnknownVersion {
		t.Errorf("body = %s", rec.Body.String())
	}
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/missing", tokAdmin, `{"enabled":true}`), http.StatusNotFound)
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{}`), http.StatusBadRequest)
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"enabled":"yes"}`), http.StatusBadRequest)
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"extra":1}`), http.StatusBadRequest)
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/redis-inject", tokQA, `{"enabled":false}`), http.StatusForbidden)

	var actions []any
	for _, e := range h.events(bus.TypeSkillChanged) {
		actions = append(actions, e.Data["action"])
	}
	if len(actions) != 3 || actions[0] != skills.ActionEnable || actions[1] != skills.ActionPin || actions[2] != skills.ActionPin {
		t.Errorf("event actions = %v", actions)
	}
}

func TestSkills_AC6_enablingACostlySkillRecordsAnApproval(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()

	rec := h.json(http.MethodPatch, "/v1/skills/"+skills.TwowayKey, tokAdmin, `{"enabled":true}`)
	mustStatus(t, rec, http.StatusOK)
	if id := decode[skills.ProjectSkill](t, rec).ApprovalID; id == "" {
		t.Error("no approval id for a high-cost skill under the default ceiling")
	}
	calls := h.approvals.CallsTo("Request")
	if len(calls) != 1 || calls[0].Args[0] != projectHOS || calls[0].Args[1] != string(common.ApprovalKindCostlySkill) {
		t.Fatalf("approval calls = %v", calls)
	}
	h.json(http.MethodPatch, "/v1/skills/"+skills.TwowayKey, tokAdmin, `{"enabled":true}`)
	if n := len(h.approvals.CallsTo("Request")); n != 1 {
		t.Errorf("re-enabling an enabled skill requested %d approvals", n)
	}

	h2 := newHarness(t)
	h2.seedBasePack()
	h2.config.Set(projectHOS, common.ProjectConfig{Skills: &common.SkillsConfig{CostCeiling: common.CostClassHigh}}, nil)
	rec = h2.json(http.MethodPatch, "/v1/skills/"+skills.TwowayKey, tokAdmin, `{"enabled":true}`)
	mustStatus(t, rec, http.StatusOK)
	if decode[skills.ProjectSkill](t, rec).ApprovalID != "" || len(h2.approvals.CallsTo("Request")) != 0 {
		t.Error("an approval was requested although skills.costCeiling is high")
	}

	h3 := newHarness(t)
	h3.seedBasePack()
	mustStatus(t, h3.json(http.MethodPatch, "/v1/skills/gotest-unit", tokAdmin, `{"enabled":true}`), http.StatusOK)
	if len(h3.approvals.CallsTo("Request")) != 0 {
		t.Error("a low-cost skill requested an approval")
	}
}

func TestSkills_AC6_deprecateNeedsPlatformAdmin(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/gotest-unit", tokAdmin, `{"maturity":"deprecated"}`), http.StatusForbidden)
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/gotest-unit", tokPlatform, `{"maturity":"approved"}`), http.StatusBadRequest)

	rec := h.do(req{method: http.MethodPatch, path: "/v1/skills/gotest-unit", token: tokPlatform, contentType: "application/json", body: strings.NewReader(`{"maturity":"deprecated"}`)})
	mustStatus(t, rec, http.StatusOK)
	if got := decode[skills.ProjectSkill](t, rec); got.Maturity != common.MaturityDeprecated {
		t.Errorf("maturity = %q", got.Maturity)
	}
	rows, _ := h.store.CatalogRows(context.Background(), projectHOS, "gotest-unit")
	if rows[0].Maturity != common.MaturityDeprecated {
		t.Errorf("stored maturity = %q", rows[0].Maturity)
	}
	if ev := h.events(bus.TypeSkillChanged); len(ev) != 1 || ev[0].Data["action"] != skills.ActionDeprecate {
		t.Errorf("events = %v", ev)
	}
}

func TestSkills_AC6_importValidFolderAndGuards(t *testing.T) {
	h := newHarness(t)
	files := map[string]string{"skill.yaml": skillYAML("my-skill", "1.0.0", true), "SKILL.md": "# my skill\n", "templates/a.tmpl": "x"}
	rec := h.upload(tokAdmin, zipOf(t, files))
	mustStatus(t, rec, http.StatusCreated)
	got := decode[skills.CatalogEntry](t, rec)
	if got.Key != "my-skill" || got.Origin != skills.OriginImported || got.Maturity != common.MaturityProposed || got.SourceDigest == "" {
		t.Fatalf("created row = %+v", got)
	}
	if pins, _ := h.store.Pins(context.Background(), projectHOS); len(pins) != 0 {
		t.Error("an import enabled the skill; enabling is explicit")
	}
	if ev := h.events(bus.TypeSkillChanged); len(ev) != 1 || ev[0].Data["action"] != skills.ActionImport {
		t.Errorf("events = %v", ev)
	}

	rec = h.upload(tokAdmin, zipOf(t, files))
	mustStatus(t, rec, http.StatusConflict)
	if decode[errBody](t, rec).Code != skills.CodeDuplicate {
		t.Errorf("duplicate body = %s", rec.Body.String())
	}

	wrapped := map[string]string{"my-skill-2/skill.yaml": skillYAML("my-skill-2", "1.0.0", true), "my-skill-2/SKILL.md": "# 2\n", "__MACOSX/x": "junk"}
	mustStatus(t, h.upload(tokAdmin, zipOf(t, wrapped)), http.StatusCreated)

	mismatch := map[string]string{"other-name/skill.yaml": skillYAML("my-skill-3", "1.0.0", true), "other-name/SKILL.md": "# 3\n"}
	rec = h.upload(tokAdmin, zipOf(t, mismatch))
	mustStatus(t, rec, http.StatusUnprocessableEntity)
	if e := decode[errBody](t, rec).Errors; len(e) != 1 || e[0].Pointer != "/key" {
		t.Errorf("mismatch errors = %+v", e)
	}

	noMD := map[string]string{"skill.yaml": skillYAML("my-skill-4", "1.0.0", true)}
	mustStatus(t, h.upload(tokAdmin, zipOf(t, noMD)), http.StatusUnprocessableEntity)

	badYAML := map[string]string{"skill.yaml": "key: [unclosed", "SKILL.md": "x"}
	mustStatus(t, h.upload(tokAdmin, zipOf(t, badYAML)), http.StatusUnprocessableEntity)

	mustStatus(t, h.upload(tokAdmin, []byte("not a zip")), http.StatusBadRequest)
	mustStatus(t, h.upload(tokAdmin, zipOf(t, map[string]string{"../evil/skill.yaml": "x"})), http.StatusBadRequest)
	mustStatus(t, h.upload(tokQA, zipOf(t, files)), http.StatusForbidden)
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/import", tokAdmin, "{}"), http.StatusBadRequest)
	mustStatus(t, h.do(req{method: http.MethodPost, path: "/v1/skills/import", token: tokAdmin, contentType: "text/plain", body: strings.NewReader("x")}), http.StatusBadRequest)
}

func TestSkills_AC6_importRefusesAnUnpackedFolderOverTheLimit(t *testing.T) {
	h := newHarness(t)
	big := strings.Repeat("0", skills.MaxImportBytes+1)
	rec := h.upload(tokAdmin, zipOf(t, map[string]string{"skill.yaml": skillYAML("big", "1.0.0", true), "SKILL.md": "x", "blob.bin": big}))
	mustStatus(t, rec, http.StatusRequestEntityTooLarge)
	if rows, _ := h.store.CatalogRows(context.Background(), projectHOS, "big"); len(rows) != 0 {
		t.Error("an oversized import stored a row")
	}
}

func TestSkills_AC6_importFromGitCloneRunsInTheSandbox(t *testing.T) {
	h := newHarness(t)
	h.sandbox.WithBaseFiles(map[string]string{
		"src/skill.yaml": skillYAML("git-skill", "2.0.0", true),
		"src/SKILL.md":   "# git skill\n",
		"src/.git/HEAD":  "ref: refs/heads/main",
	})
	rec := h.json(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"https://example.test/org/skills.git","ref":"v2"}`)
	mustStatus(t, rec, http.StatusCreated)
	if got := decode[skills.CatalogEntry](t, rec); got.Key != "git-skill" || got.Version != "2.0.0" {
		t.Fatalf("row = %+v", got)
	}
	if h.sandbox.Sessions() != 1 {
		t.Errorf("%d sandbox sessions, want 1", h.sandbox.Sessions())
	}
	var clone string
	for _, c := range h.sandbox.CallsTo("Exec") {
		clone = c.Args[0]
	}
	if clone != "git clone --depth 1 --single-branch --branch v2 -- https://example.test/org/skills.git src" {
		t.Errorf("clone command = %q", clone)
	}

	for _, url := range []string{"file:///etc", "/local/path", "--upload-pack=x", "http://example.test/x.git", "ssh://"} {
		rec = h.json(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"`+url+`"}`)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("gitUrl %q = %d, want 400", url, rec.Code)
		}
	}
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"https://example.test/x.git","ref":"--evil"}`), http.StatusBadRequest)
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/import", tokAdmin, `{"ref":"main"}`), http.StatusBadRequest)

	h.sandbox.OnExec("git clone", common.ExecOutput{ExitCode: 128, Stderr: "fatal: https://user:secret@example.test denied"})
	rec = h.json(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"https://example.test/other.git"}`)
	mustStatus(t, rec, http.StatusBadGateway)
	if strings.Contains(rec.Body.String(), "secret") {
		t.Errorf("clone stderr leaked: %s", rec.Body.String())
	}

	h.svc.Fetcher = nil
	mustStatus(t, h.json(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"https://example.test/x.git"}`), http.StatusNotImplemented)
}

func TestSkills_AC6_manifestReturnsTheFileText(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	h.seed(skills.OriginBundled, "", manifest("redis-inject", "1.3.0", common.CostClassLow, true))
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"version":"1.2.0"}`), http.StatusOK)

	rec := h.get("/v1/skills/redis-inject/manifest", tokViewer)
	mustStatus(t, rec, http.StatusOK)
	var body struct{ Key, Version, SkillYaml, SkillMd string }
	body = decode[struct{ Key, Version, SkillYaml, SkillMd string }](t, rec)
	if body.Key != "redis-inject" || body.Version != "1.2.0" || body.SkillYaml != "key: redis-inject\n" || body.SkillMd != "# redis-inject\n" {
		t.Errorf("pinned manifest = %+v", body)
	}
	body = decode[struct{ Key, Version, SkillYaml, SkillMd string }](t, h.get("/v1/skills/redis-inject/manifest?version=1.3.0", tokViewer))
	if body.Version != "1.3.0" {
		t.Errorf("explicit version = %q", body.Version)
	}
	mustStatus(t, h.get("/v1/skills/redis-inject/manifest?version=0.0.1", tokViewer), http.StatusNotFound)
	mustStatus(t, h.get("/v1/skills/missing/manifest", tokViewer), http.StatusNotFound)
}

func TestSkills_AC6_bundledAndSharedSkillsAreProtected(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	rec := h.json(http.MethodDelete, "/v1/skills/gotest-unit", tokPlatform, "")
	mustStatus(t, rec, http.StatusConflict)
	if decode[errBody](t, rec).Code != skills.CodeBundled {
		t.Errorf("body = %s", rec.Body.String())
	}

	h.seed(skills.OriginLearned, "", manifest("learned-one", "1.0.0", common.CostClassLow, false))
	mustStatus(t, h.json(http.MethodDelete, "/v1/skills/learned-one", tokAdmin, ""), http.StatusForbidden)
	mustStatus(t, h.json(http.MethodDelete, "/v1/skills/learned-one", tokPlatform, ""), http.StatusNoContent)
	mustStatus(t, h.json(http.MethodDelete, "/v1/skills/gotest-unit", tokQA, ""), http.StatusForbidden)
}

func TestSkills_AC6_aPinnedOrAssetReferencedSkillCannotBeDeleted(t *testing.T) {
	h := newHarness(t)
	h.seed(skills.OriginImported, projectHOS, manifest("my-skill", "1.0.0", common.CostClassLow, false))
	mustStatus(t, h.json(http.MethodPatch, "/v1/skills/my-skill", tokAdmin, `{"enabled":true}`), http.StatusOK)
	h.store.AddTestAsset("my-skill")
	rec := h.json(http.MethodDelete, "/v1/skills/my-skill", tokAdmin, "")
	mustStatus(t, rec, http.StatusConflict)
	if c := decode[errBody](t, rec).Counts; c.TestAssets != 1 || c.ProjectSkills != 1 || c.RunCases != 0 {
		t.Errorf("counts = %+v", c)
	}
}

func TestSkills_AC6_everyMountedRouteHasAnAuthRule(t *testing.T) {
	h := newHarness(t)
	var walked int
	err := chi.Walk(h.handler.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		walked++
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s has no rule in pkg/lib/auth/routes.go", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if walked != 9 {
		t.Errorf("walked %d routes, want the 9 of the skills API", walked)
	}
}

func TestSkills_AC6_aProjectIsRequiredAndNilServiceMountsNothing(t *testing.T) {
	h := newHarness(t)
	rec := h.do(req{method: http.MethodGet, path: "/v1/skills", token: tokViewer, project: "p-unknown"})
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown project = %d", rec.Code)
	}
	r := chi.NewRouter()
	skills.Mount(r, nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/skills", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("unmounted router answered %d", rec.Code)
	}
}

func TestSkills_AC6_publishFailureIsAReportedError(t *testing.T) {
	h := newHarness(t)
	h.seedBasePack()
	h.svc.Publisher = failingPublisher{}
	rec := h.json(http.MethodPatch, "/v1/skills/gotest-unit", tokAdmin, `{"enabled":false}`)
	mustStatus(t, rec, http.StatusBadGateway)
}

type failingPublisher struct{}

func (failingPublisher) Publish(context.Context, bus.Event) error { return errors.New("bus down") }
