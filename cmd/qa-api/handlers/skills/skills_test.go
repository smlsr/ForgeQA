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
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func items(t *testing.T, r response) []map[string]any {
	t.Helper()
	raw, _ := r.json(t)["items"].([]any)
	out := make([]map[string]any, len(raw))
	for i, it := range raw {
		out[i], _ = it.(map[string]any)
	}
	return out
}

func find(list []map[string]any, field, value string) map[string]any {
	for _, it := range list {
		if it[field] == value {
			return it
		}
	}
	return nil
}

func TestSkills_AC1_FreshProjectListsBasePackWithoutVoice(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog(skills.DefaultBasePack...)
	e.seedCatalog("redis-inject", skills.VoiceSkillKey)

	if err := e.svc.ClonePack(context.Background(), project, append([]string{skills.VoiceSkillKey}, skills.DefaultBasePack...)); err != nil {
		t.Fatal(err)
	}
	r := e.do(http.MethodGet, "/v1/skills?limit=500", tokViewer, "")
	if r.Code != http.StatusOK {
		t.Fatalf("GET /v1/skills = %d %s", r.Code, r.Body)
	}
	got := items(t, r)
	if len(got) != len(skills.DefaultBasePack) {
		t.Errorf("%d skills listed, want the %d of the base pack", len(got), len(skills.DefaultBasePack))
	}
	for _, key := range skills.DefaultBasePack {
		it := find(got, "skillKey", key)
		if it == nil || it["enabled"] != true || it["version"] != "1.2.0" {
			t.Errorf("%s = %v, want enabled at the pinned version 1.2.0", key, it)
		}
	}
	if voice := find(got, "skillKey", skills.VoiceSkillKey); voice != nil && voice["enabled"] != false {
		t.Errorf("twoway-voice-e2e = %v, want absent or enabled=false", voice)
	}
	if find(got, "skillKey", "redis-inject") != nil {
		t.Error("redis-inject is in the catalog but not pinned, so it must not be in the project list")
	}
	if ok, err := e.svc.Enabled(context.Background(), project, skills.VoiceSkillKey); err != nil || ok {
		t.Errorf("Enabled(twoway) = %v, %v on a fresh project", ok, err)
	}
}

func TestSkills_AC2_DisablingTwowayGatesVoiceAndPublishes(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog(skills.VoiceSkillKey)

	if r := e.do(http.MethodGet, "/v1/voice/scenarios", tokViewer, ""); r.Code != http.StatusForbidden || r.json(t)["code"] != "skill_disabled" {
		t.Fatalf("voice route before enabling = %d %s, want 403 skill_disabled", r.Code, r.Body)
	}
	r := e.do(http.MethodPatch, "/v1/skills/twoway-voice-e2e", tokAdmin, `{"enabled":true}`)
	if r.Code != http.StatusOK || r.json(t)["enabled"] != true {
		t.Fatalf("enable = %d %s", r.Code, r.Body)
	}
	if r := e.do(http.MethodGet, "/v1/voice/scenarios", tokViewer, ""); r.Code != http.StatusOK {
		t.Fatalf("voice route while enabled = %d %s", r.Code, r.Body)
	}
	if ok, _ := e.svc.Enabled(context.Background(), project, skills.VoiceSkillKey); !ok {
		t.Fatal("Enabled = false after enabling")
	}

	r = e.do(http.MethodPatch, "/v1/skills/twoway-voice-e2e", tokAdmin, `{"enabled":false}`)
	if r.Code != http.StatusOK || r.json(t)["enabled"] != false {
		t.Fatalf("disable = %d %s", r.Code, r.Body)
	}
	r = e.do(http.MethodGet, "/v1/voice/scenarios", tokViewer, "")
	if r.Code != http.StatusForbidden || r.json(t)["code"] != "skill_disabled" {
		t.Errorf("voice route after disabling = %d %s, want 403 skill_disabled", r.Code, r.Body)
	}
	if ok, err := e.svc.Enabled(context.Background(), project, skills.VoiceSkillKey); err != nil || ok {
		t.Errorf("Enabled = %v, %v after disabling, want false", ok, err)
	}
	events := e.skillChanged()
	if len(events) != 2 {
		t.Fatalf("%d skill.changed events, want 2 (enable, disable)", len(events))
	}
	last := events[1].Data
	if last["action"] != "disable" || last["skillKey"] != skills.VoiceSkillKey || last["projectId"] != project {
		t.Errorf("disable event data = %v", last)
	}
}

func TestSkills_AC2_DisableOnAFreshProjectStillPublishes(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog(skills.VoiceSkillKey)
	if r := e.do(http.MethodPatch, "/v1/skills/twoway-voice-e2e", tokAdmin, `{"enabled":false}`); r.Code != http.StatusOK {
		t.Fatalf("PATCH = %d %s", r.Code, r.Body)
	}
	if n := len(e.skillChanged()); n != 1 {
		t.Errorf("%d skill.changed events, want 1", n)
	}
	if r := e.do(http.MethodGet, "/v1/voice/scenarios", tokViewer, ""); r.Code != http.StatusForbidden {
		t.Errorf("voice route = %d, want 403", r.Code)
	}
}

func TestSkills_Patch_VersionMaturityAndRoles(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("gotest-unit")

	cases := []struct {
		name, token, body string
		want              int
		code              string
	}{
		{"unknown skill", tokAdmin, `{"enabled":true}`, http.StatusNotFound, "not_found"},
		{"empty body", tokAdmin, `{}`, http.StatusBadRequest, "bad_request"},
		{"viewer may not patch", tokViewer, `{"enabled":true}`, http.StatusForbidden, "forbidden"},
		{"qa may not patch", tokQA, `{"enabled":true}`, http.StatusForbidden, "forbidden"},
		{"version not in catalog", tokAdmin, `{"version":"9.9.9"}`, http.StatusConflict, "unknown_version"},
		{"unknown field", tokAdmin, `{"enabled":true,"colour":"red"}`, http.StatusBadRequest, "bad_request"},
		{"maturity needs platform_admin", tokAdmin, `{"maturity":"deprecated"}`, http.StatusForbidden, "forbidden"},
		{"maturity value is checked", tokPlat, `{"maturity":"retired"}`, http.StatusBadRequest, "bad_request"},
	}
	for _, c := range cases {
		key := "gotest-unit"
		if c.name == "unknown skill" {
			key = "nope"
		}
		r := e.do(http.MethodPatch, "/v1/skills/"+key, c.token, c.body)
		if r.Code != c.want || r.json(t)["code"] != c.code {
			t.Errorf("%s: %d %s, want %d %s", c.name, r.Code, r.Body, c.want, c.code)
		}
	}
	if n := len(e.skillChanged()); n != 0 {
		t.Errorf("%d events after only refused requests", n)
	}

	for i := 0; i < 2; i++ {
		r := e.do(http.MethodPatch, "/v1/skills/gotest-unit", tokAdmin, `{"enabled":true,"version":"1.2.0"}`)
		if r.Code != http.StatusOK {
			t.Fatalf("idempotent PATCH #%d = %d %s", i+1, r.Code, r.Body)
		}
	}
	pins, _ := e.store.Pins(context.Background(), project)
	if len(pins) != 1 || !pins[0].Enabled || pins[0].Version != "1.2.0" {
		t.Errorf("pins = %+v, want one enabled pin", pins)
	}
}

func TestSkills_Catalog_PaginatesByKey(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("a-skill", "b-skill", "c-skill")
	r := e.do(http.MethodGet, "/v1/skills/catalog?limit=2", tokViewer, "")
	body := r.json(t)
	first := items(t, r)
	if r.Code != http.StatusOK || len(first) != 2 || body["nextCursor"] != "b-skill" {
		t.Fatalf("page 1 = %d %s", r.Code, r.Body)
	}
	for _, f := range []string{"key", "version", "maturity", "title", "proves", "origin", "sourceDigest"} {
		if _, ok := first[0][f]; !ok {
			t.Errorf("catalog item lacks %q: %v", f, first[0])
		}
	}
	r = e.do(http.MethodGet, "/v1/skills/catalog?limit=2&cursor=b-skill", tokViewer, "")
	second := items(t, r)
	if len(second) != 1 || second[0]["key"] != "c-skill" || r.json(t)["nextCursor"] != nil {
		t.Errorf("page 2 = %s", r.Body)
	}
	if r := e.do(http.MethodGet, "/v1/skills/catalog?limit=0", tokViewer, ""); r.Code != http.StatusBadRequest {
		t.Errorf("limit=0 = %d, want 400", r.Code)
	}
}

func TestSkills_CostlyEnableRecordsApprovalBelowCeiling(t *testing.T) {
	for _, tc := range []struct {
		ceiling      common.CostClass
		wantApproval bool
	}{{"", true}, {common.CostClassMedium, true}, {common.CostClassHigh, false}} {
		e := newEnv(t)
		e.seedCatalog(skills.VoiceSkillKey, "gotest-unit")
		e.cfg.Set(project, common.ProjectConfig{Skills: &common.SkillsConfig{CostCeiling: tc.ceiling}}, nil)

		r := e.do(http.MethodPatch, "/v1/skills/twoway-voice-e2e", tokAdmin, `{"enabled":true}`)
		id, _ := r.json(t)["approvalId"].(string)
		if r.Code != http.StatusOK || (id != "") != tc.wantApproval {
			t.Errorf("ceiling %q: %d %s, approval wanted=%v", tc.ceiling, r.Code, r.Body, tc.wantApproval)
		}
		calls := e.approvals.CallsTo("Request")
		if (len(calls) == 1) != tc.wantApproval {
			t.Errorf("ceiling %q: %d approval requests", tc.ceiling, len(calls))
		}
		if r := e.do(http.MethodPatch, "/v1/skills/gotest-unit", tokAdmin, `{"enabled":true}`); r.json(t)["approvalId"] != nil {
			t.Errorf("a low cost skill recorded an approval: %s", r.Body)
		}
	}
}

func TestSkills_AC3_ImportWithoutRunnerIs422AndStoresNothing(t *testing.T) {
	e := newEnv(t)
	noRunner := strings.Replace(validSkillYAML, "  runner: gotest\n", "", 1)
	r := e.upload(tokAdmin, map[string]string{"redis-inject/skill.yaml": noRunner, "redis-inject/SKILL.md": "# redis"})
	if r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("import = %d %s, want 422", r.Code, r.Body)
	}
	var pointers []string
	raw, _ := r.json(t)["errors"].([]any)
	for _, v := range raw {
		pointers = append(pointers, v.(map[string]any)["pointer"].(string))
	}
	if !contains(pointers, "/execution/runner") {
		t.Errorf("violations at %v, want /execution/runner", pointers)
	}
	if _, found, _ := e.store.Skill(context.Background(), "redis-inject"); found {
		t.Error("a qa_skills row exists after a 422")
	}
	if got := e.objects.Calls(); len(got) != 0 {
		t.Errorf("object store was touched: %v", got)
	}
	if n := len(e.skillChanged()); n != 0 {
		t.Errorf("%d events after a 422", n)
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestSkills_Import_ValidFolderBecomesProposedAndDuplicatesConflict(t *testing.T) {
	e := newEnv(t)
	files := map[string]string{"redis-inject/skill.yaml": validSkillYAML, "redis-inject/SKILL.md": "# redis-inject\nSeed streams.\n"}
	r := e.upload(tokAdmin, files)
	body := r.json(t)
	if r.Code != http.StatusCreated || body["origin"] != "imported" || body["maturity"] != "proposed" || body["key"] != "redis-inject" || body["sourceDigest"] == "" {
		t.Fatalf("import = %d %s", r.Code, r.Body)
	}
	if evs := e.skillChanged(); len(evs) != 1 || evs[0].Data["action"] != "import" {
		t.Errorf("events = %v", evs)
	}
	if pins, _ := e.store.Pins(context.Background(), project); len(pins) != 0 {
		t.Errorf("import enabled the skill in the project: %v", pins)
	}
	again := e.upload(tokAdmin, files)
	if again.Code != http.StatusConflict || again.json(t)["code"] != "duplicate" {
		t.Errorf("identical import = %d %s, want 409 duplicate", again.Code, again.Body)
	}
	files["redis-inject/skill.yaml"] = strings.Replace(validSkillYAML, "1.2.0", "1.3.0", 1)
	if r := e.upload(tokAdmin, files); r.Code != http.StatusConflict {
		t.Errorf("new version of an existing key = %d, want 409", r.Code)
	}
	if r := e.upload(tokViewer, files); r.Code != http.StatusForbidden {
		t.Errorf("viewer import = %d, want 403", r.Code)
	}
}

func TestSkills_Import_RejectsBadArchives(t *testing.T) {
	e := newEnv(t)
	if r := e.uploadBytes(tokAdmin, []byte("not a zip")); r.Code != http.StatusBadRequest {
		t.Errorf("garbage = %d %s, want 400", r.Code, r.Body)
	}
	if r := e.upload(tokAdmin, map[string]string{"../evil/skill.yaml": validSkillYAML}); r.Code != http.StatusBadRequest {
		t.Errorf("path traversal = %d %s, want 400", r.Code, r.Body)
	}
	if r := e.upload(tokAdmin, map[string]string{"README.md": "no manifest"}); r.Code != http.StatusUnprocessableEntity {
		t.Errorf("no skill.yaml = %d %s, want 422", r.Code, r.Body)
	}
	if r := e.upload(tokAdmin, map[string]string{"other-name/skill.yaml": validSkillYAML}); r.Code != http.StatusUnprocessableEntity || !strings.Contains(r.Body.String(), "/key") {
		t.Errorf("key differs from the folder name = %d %s, want 422 at /key", r.Code, r.Body)
	}
	big := strings.Repeat("a", skills.MaxImportBytes+1)
	if r := e.upload(tokAdmin, map[string]string{"redis-inject/skill.yaml": validSkillYAML, "redis-inject/big.bin": big}); r.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("21 MiB folder = %d, want 413", r.Code)
	}
	if r := e.do(http.MethodPost, "/v1/skills/import", tokAdmin, `<xml/>`, "Content-Type", "text/xml"); r.Code != http.StatusBadRequest {
		t.Errorf("wrong content type = %d, want 400", r.Code)
	}
	if cat, _ := e.store.Catalog(context.Background()); len(cat) != 0 {
		t.Errorf("rejected imports left rows: %v", cat)
	}
}

func TestSkills_Import_FromGitCloneRunsInTheSandbox(t *testing.T) {
	e := newEnv(t)
	e.sandbox.WithBaseFiles(map[string]string{
		"skill-src/skill.yaml": validSkillYAML,
		"skill-src/SKILL.md":   "# redis",
		"skill-src/.git/HEAD":  "ref: refs/heads/main",
	})
	r := e.do(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"https://git.example.com/acme/skills.git","ref":"v1"}`)
	if r.Code != http.StatusCreated {
		t.Fatalf("git import = %d %s", r.Code, r.Body)
	}
	var cloned bool
	for _, c := range e.sandbox.CallsTo("Exec") {
		if strings.HasPrefix(c.Args[0], "git clone --depth 1") && strings.Contains(c.Args[0], "--branch v1") {
			cloned = true
		}
	}
	if !cloned || e.sandbox.Sessions() != 1 {
		t.Errorf("clone in sandbox = %v, sessions = %d", cloned, e.sandbox.Sessions())
	}
	for _, key := range []string{"skills/redis-inject/" + r.json(t)["sourceDigest"].(string) + "/.git/HEAD"} {
		if _, err := e.objects.Head(context.Background(), key); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf(".git contents were stored: %v", err)
		}
	}

	for _, bad := range []string{
		`{"gitUrl":"file:///etc"}`, `{"gitUrl":"https://user:pw@git.example.com/x.git"}`, `{"gitUrl":"--upload-pack=x"}`,
		`{"gitUrl":"https://git.example.com/x.git","ref":"--evil"}`, `{"gitUrl":"https://git.example.com/x.git","ref":"a..b"}`, `{}`,
	} {
		if r := e.do(http.MethodPost, "/v1/skills/import", tokAdmin, bad); r.Code != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want 400", bad, r.Code, r.Body)
		}
	}
	e.sandbox.OnExec("git clone", common.ExecOutput{ExitCode: 128, Stderr: "fatal: secret-host unreachable"})
	r = e.do(http.MethodPost, "/v1/skills/import", tokAdmin, `{"gitUrl":"https://git.example.com/acme/other.git"}`)
	if r.Code != http.StatusBadGateway || strings.Contains(r.Body.String(), "secret-host") {
		t.Errorf("failed clone = %d %s, want 502 without git output", r.Code, r.Body)
	}
}

func TestSkills_AC4_DeleteGuardCountsReferences(t *testing.T) {
	e := newEnv(t)
	files := map[string]string{"redis-inject/skill.yaml": validSkillYAML, "redis-inject/SKILL.md": "# redis"}
	imp := e.upload(tokAdmin, files)
	if imp.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", imp.Code, imp.Body)
	}
	e.store.AddRunCaseRef("redis-inject", 1)

	r := e.do(http.MethodDelete, "/v1/skills/redis-inject", tokAdmin, "")
	body := r.json(t)
	counts, _ := body["counts"].(map[string]any)
	if r.Code != http.StatusConflict || body["code"] != "referenced" || len(counts) != 1 || counts["runCases"] != float64(1) {
		t.Fatalf("DELETE with a reference = %d %s, want 409 referenced counts {runCases:1}", r.Code, r.Body)
	}
	if _, found, _ := e.store.Skill(context.Background(), "redis-inject"); !found {
		t.Fatal("the skill was deleted although referenced")
	}

	e.store.AddRunCaseRef("redis-inject", -1)
	if r := e.do(http.MethodDelete, "/v1/skills/redis-inject", tokAdmin, ""); r.Code != http.StatusNoContent || r.Body.Len() != 0 {
		t.Fatalf("DELETE after the reference is gone = %d %s, want 204", r.Code, r.Body)
	}
	if _, found, _ := e.store.Skill(context.Background(), "redis-inject"); found {
		t.Error("the row survived a 204")
	}
	page, _ := e.objects.List(context.Background(), "skills/redis-inject/", "")
	if len(page.Items) != 0 {
		t.Errorf("stored files survived the delete: %v", page.Items)
	}
	if r := e.do(http.MethodDelete, "/v1/skills/redis-inject", tokAdmin, ""); r.Code != http.StatusNotFound {
		t.Errorf("second DELETE = %d, want 404", r.Code)
	}
}

func TestSkills_DeleteGuard_EnabledPinsAndTestAssetsCount(t *testing.T) {
	e := newEnv(t)
	e.upload(tokAdmin, map[string]string{"redis-inject/skill.yaml": validSkillYAML})
	e.do(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"enabled":true}`)
	e.store.AddTestAssetRef("redis-inject", 3)

	r := e.do(http.MethodDelete, "/v1/skills/redis-inject", tokAdmin, "")
	counts, _ := r.json(t)["counts"].(map[string]any)
	if r.Code != http.StatusConflict || counts["testAssets"] != float64(3) || counts["projectSkills"] != float64(1) {
		t.Fatalf("DELETE = %d %s", r.Code, r.Body)
	}
	e.store.AddTestAssetRef("redis-inject", -3)
	e.do(http.MethodPatch, "/v1/skills/redis-inject", tokAdmin, `{"enabled":false}`)
	if r := e.do(http.MethodDelete, "/v1/skills/redis-inject", tokAdmin, ""); r.Code != http.StatusNoContent {
		t.Fatalf("DELETE with only a disabled pin = %d %s, want 204", r.Code, r.Body)
	}
	if pins, _ := e.store.Pins(context.Background(), project); len(pins) != 0 {
		t.Errorf("the disabled pin survived: %v", pins)
	}
}

func TestSkills_BundledGuard_DeleteRefusedDeprecateByPlatformAdmin(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("gotest-unit")
	r := e.do(http.MethodDelete, "/v1/skills/gotest-unit", tokAdmin, "")
	if r.Code != http.StatusConflict || r.json(t)["code"] != "bundled" {
		t.Fatalf("DELETE bundled = %d %s, want 409 bundled", r.Code, r.Body)
	}
	r = e.do(http.MethodPatch, "/v1/skills/gotest-unit", tokPlat, `{"maturity":"deprecated"}`)
	if r.Code != http.StatusOK || r.json(t)["maturity"] != "deprecated" {
		t.Fatalf("deprecate = %d %s", r.Code, r.Body)
	}
	if pins, _ := e.store.Pins(context.Background(), project); len(pins) != 0 {
		t.Errorf("a maturity-only PATCH created a pin: %v", pins)
	}
	cat := e.do(http.MethodGet, "/v1/skills/catalog", tokViewer, "")
	if got := items(t, cat); got[0]["maturity"] != "deprecated" {
		t.Errorf("catalog = %v", got)
	}
	evs := e.skillChanged()
	if len(evs) != 1 || evs[0].Data["action"] != "deprecate" {
		t.Errorf("events = %v", evs)
	}
}

func TestSkills_AC5_SelftestStoresOkAndStreamsCompletion(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("redis-inject")
	e.port.OnExecute("redis-inject", common.SuiteResult{Status: common.TestStatusPass, DurationMs: 42})
	srv := httptest.NewServer(e.h)
	t.Cleanup(srv.Close)

	r := e.do(http.MethodPost, "/v1/skills/redis-inject/selftest", tokQA, "")
	if r.Code != http.StatusAccepted || r.json(t)["status"] != "running" || r.json(t)["id"] == "" {
		t.Fatalf("POST selftest = %d %s, want 202 running", r.Code, r.Body)
	}
	stream := openStream(t, srv.URL+"/v1/skills/redis-inject/selftest/events")
	defer stream.Body.Close()
	events := readEvents(t, stream)
	if len(events) == 0 || events[len(events)-1].name != "selftest.completed" || !strings.Contains(events[len(events)-1].data, `"status":"ok"`) {
		t.Fatalf("stream events = %+v, want it to end with selftest.completed ok", events)
	}

	var row response
	eventually(t, "selftest status ok", func() bool {
		row = e.do(http.MethodGet, "/v1/skills/redis-inject/selftest", tokViewer, "")
		return row.Code == http.StatusOK && row.json(t)["status"] == "ok"
	})
	if !strings.Contains(row.Body.String(), `"durationMs":42`) {
		t.Errorf("the SuiteResult is not stored: %s", row.Body)
	}

	late := openStream(t, srv.URL+"/v1/skills/redis-inject/selftest/events")
	defer late.Body.Close()
	if evs := readEvents(t, late); len(evs) != 1 || evs[0].name != "selftest.completed" {
		t.Errorf("a stream opened after the run = %+v, want one completed event", evs)
	}
}

func TestSkills_Selftest_FailedAndErroredRunsAreStoredWithoutLeakingCauses(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("redis-inject", "kafka-inject")
	e.port.OnExecute("redis-inject", common.SuiteResult{Status: common.TestStatusFail})
	e.port.FailWith("SelfTest", errors.New("docker socket /var/run/docker.sock refused"))
	// Both skills fail the call below; script one failure then clear it for the other.
	e.do(http.MethodPost, "/v1/skills/kafka-inject/selftest", tokQA, "")
	var errored response
	eventually(t, "error row", func() bool {
		errored = e.do(http.MethodGet, "/v1/skills/kafka-inject/selftest", tokQA, "")
		return errored.Code == http.StatusOK && errored.json(t)["status"] == "error"
	})
	if strings.Contains(errored.Body.String(), "docker.sock") {
		t.Errorf("the cause leaked: %s", errored.Body)
	}
	e.port.ClearFailures()
	e.do(http.MethodPost, "/v1/skills/redis-inject/selftest", tokQA, "")
	eventually(t, "failed row", func() bool {
		r := e.do(http.MethodGet, "/v1/skills/redis-inject/selftest", tokQA, "")
		return r.json(t)["status"] == "failed"
	})
	if r := e.do(http.MethodPost, "/v1/skills/nope/selftest", tokQA, ""); r.Code != http.StatusNotFound {
		t.Errorf("selftest of an unknown skill = %d, want 404", r.Code)
	}
	if r := e.do(http.MethodPost, "/v1/skills/redis-inject/selftest", tokViewer, ""); r.Code != http.StatusForbidden {
		t.Errorf("viewer selftest = %d, want 403", r.Code)
	}
	if r := e.do(http.MethodGet, "/v1/skills/gotest-unit/selftest/events", tokViewer, ""); r.Code != http.StatusNotFound {
		t.Errorf("events with no run = %d, want 404", r.Code)
	}
}

func TestSkills_Manifest_ReadsStoredBundledAndRenderedText(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("gotest-unit", "kafka-inject")
	e.upload(tokAdmin, map[string]string{"redis-inject/skill.yaml": validSkillYAML, "redis-inject/SKILL.md": "# imported guide\n"})

	imp := e.do(http.MethodGet, "/v1/skills/redis-inject/manifest", tokViewer, "").json(t)
	if imp["skillYaml"] != validSkillYAML || imp["skillMd"] != "# imported guide\n" {
		t.Errorf("imported manifest = %v", imp)
	}
	bundled := e.do(http.MethodGet, "/v1/skills/gotest-unit/manifest", tokViewer, "").json(t)
	if !strings.Contains(bundled["skillYaml"].(string), "key: gotest-unit") || !strings.Contains(bundled["skillMd"].(string), "Use it for Go packages") {
		t.Errorf("bundled manifest = %v", bundled)
	}
	rendered := e.do(http.MethodGet, "/v1/skills/kafka-inject/manifest", tokViewer, "").json(t)
	if !strings.Contains(rendered["skillYaml"].(string), "key: kafka-inject") || rendered["skillMd"] != "" {
		t.Errorf("rendered manifest = %v", rendered)
	}
	if r := e.do(http.MethodGet, "/v1/skills/nope/manifest", tokViewer, ""); r.Code != http.StatusNotFound {
		t.Errorf("unknown manifest = %d, want 404", r.Code)
	}
}

func TestSkills_RouteTableHasARuleForEveryRoute(t *testing.T) {
	e := newEnv(t)
	n := 0
	err := chi.Walk(e.h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/v1/skills") {
			return nil
		}
		n++
		if _, ok := auth.Routes.Lookup(method, route); !ok {
			t.Errorf("%s %s has no line in auth.Routes", method, route)
		}
		return nil
	})
	if err != nil || n != 9 {
		t.Errorf("walked %d skills routes, %v; want 9", n, err)
	}
}

func TestSkills_ClonePackIsIdempotentAndKeepsExistingPins(t *testing.T) {
	e := newEnv(t)
	e.seedCatalog("gotest-unit", "vitest-unit")
	ctx := context.Background()
	if err := e.store.SavePin(ctx, skills.Pin{ProjectID: project, Key: "gotest-unit", Version: "1.0.0", Enabled: false, Origin: "bundled"}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := e.svc.ClonePack(ctx, project, []string{"gotest-unit", "vitest-unit", "missing-skill"}); err != nil {
			t.Fatal(err)
		}
	}
	pins, _ := e.store.Pins(ctx, project)
	if len(pins) != 2 || pins[0].Enabled || pins[0].Version != "1.0.0" || !pins[1].Enabled {
		t.Errorf("pins = %+v", pins)
	}
}

func TestSkills_NewServiceRequiresItsDependencies(t *testing.T) {
	if _, err := skills.NewService(skills.Config{}); err == nil {
		t.Error("an empty Config was accepted")
	}
}

type sseEvent struct{ name, data string }

func openStream(t *testing.T, url string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+tokViewer)
	req.Header.Set(auth.HeaderProject, project)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("stream = %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	return resp
}

// readEvents reads the stream until the server ends it.
func readEvents(t *testing.T, resp *http.Response) []sseEvent {
	t.Helper()
	done := make(chan []sseEvent, 1)
	go func() {
		var out []sseEvent
		var cur sseEvent
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			switch line := sc.Text(); {
			case strings.HasPrefix(line, "event: "):
				cur.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				cur.data = strings.TrimPrefix(line, "data: ")
			case line == "" && cur.name != "":
				out = append(out, cur)
				cur = sseEvent{}
			}
		}
		done <- out
	}()
	select {
	case out := <-done:
		return out
	case <-time.After(5 * time.Second):
		t.Fatal("the event stream did not end")
		return nil
	}
}
