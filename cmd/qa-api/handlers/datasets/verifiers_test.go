package datasets

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verifiers"
)

const sipPath = "tests/tools/sip-header-diff/verifier.json"

// withSipFixture puts the example verifier into the fake repository.
func withSipFixture(t *testing.T, e *env) {
	t.Helper()
	e.scm.SetFile("main", sipPath, fixture(t, sipPath))
}

func register(t *testing.T, e *env, token, project, path string) verifierView {
	t.Helper()
	rec := e.do(t, "POST", "/v1/verifiers", token, project, jsonBody(t, map[string]string{"path": path}))
	wantStatus(t, rec, http.StatusCreated)
	return decode[verifierView](t, rec)
}

func TestVerifiers_AC3_RegisterReadsTheFixtureAndApproveAudits(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)

	v := register(t, e, "tok-qa", projectHOS, sipPath)
	if v.Manifest.Name != "sip-header-diff" || v.Name != "sip-header-diff" || v.Path != sipPath {
		t.Fatalf("registered %+v", v)
	}
	if strings.Join(v.Manifest.Inputs, ",") != "observations,expected" {
		t.Fatalf("inputs %v", v.Manifest.Inputs)
	}
	if strings.Join(v.Manifest.Outputs, ",") != "out/results.json" {
		t.Fatalf("outputs %v", v.Manifest.Outputs)
	}
	if v.Manifest.Command != "bun run index.ts" || v.Manifest.TimeoutMinutes != 1 {
		t.Fatalf("command %q, timeout %d", v.Manifest.Command, v.Manifest.TimeoutMinutes)
	}
	if v.Approved || v.Manifest.Approved {
		t.Fatal("a new verifier must not be approved")
	}
	if v.ID == "" || len(v.Fingerprint) != 64 || v.Manifest.Fingerprint != v.Fingerprint {
		t.Fatalf("id %q, fingerprint %q", v.ID, v.Fingerprint)
	}

	rec := e.do(t, "POST", "/v1/verifiers/"+v.ID+"/approve", "tok-approver", projectHOS, "")
	wantStatus(t, rec, http.StatusOK)
	approved := decode[verifierView](t, rec)
	if !approved.Approved || !approved.Manifest.Approved || approved.Fingerprint != v.Fingerprint {
		t.Fatalf("after approve %+v", approved)
	}
	events := e.aud.Events()
	if len(events) != 1 {
		t.Fatalf("%d audit rows, want 1: %+v", len(events), events)
	}
	ev := events[0]
	if ev.Action != ActionVerifierApproved || ev.Actor != "u-approver" || ev.TenantID != "t1" || ev.ProjectID != projectHOS {
		t.Fatalf("audit row %+v", ev)
	}
	if ev.Payload["verifierId"] != v.ID || ev.Payload["name"] != "sip-header-diff" || ev.Payload["fingerprint"] != v.Fingerprint {
		t.Fatalf("audit payload %+v", ev.Payload)
	}

	again := e.do(t, "POST", "/v1/verifiers/"+v.ID+"/approve", "tok-approver", projectHOS, "")
	wantStatus(t, again, http.StatusOK)
	if len(e.aud.Events()) != 1 {
		t.Fatalf("approving an approved verifier wrote another audit row")
	}
}

func TestVerifiers_ApproveNeedsTheApproverRole(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	v := register(t, e, "tok-qa", projectHOS, sipPath)

	wantCode(t, e.do(t, "POST", "/v1/verifiers/"+v.ID+"/approve", "tok-qa", projectHOS, ""), http.StatusForbidden, "forbidden")
	wantCode(t, e.do(t, "POST", "/v1/verifiers/"+v.ID+"/approve", "tok-viewer", projectHOS, ""), http.StatusForbidden, "forbidden")
	got, err := e.ver.Get(context.Background(), projectHOS, v.ID)
	if err != nil || got.Approved {
		t.Fatalf("a refused approve changed the verifier: %+v %v", got, err)
	}
	for _, ev := range e.aud.Events() {
		if ev.Action == ActionVerifierApproved {
			t.Fatalf("a refused approve was audited as an approval: %+v", ev)
		}
	}
	wantCode(t, e.do(t, "POST", "/v1/verifiers/nope/approve", "tok-approver", projectHOS, ""), http.StatusNotFound, "not_found")
}

func TestVerifiers_RegisteringAgainKeepsTheApprovalUntilTheFolderChanges(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	v := register(t, e, "tok-qa", projectHOS, sipPath)
	wantStatus(t, e.do(t, "POST", "/v1/verifiers/"+v.ID+"/approve", "tok-approver", projectHOS, ""), http.StatusOK)

	same := register(t, e, "tok-qa", projectHOS, sipPath)
	if same.ID != v.ID || !same.Approved || same.Fingerprint != v.Fingerprint {
		t.Fatalf("unchanged folder: %+v, want the approved verifier %s", same, v.ID)
	}

	e.scm.SetFile("main", "tests/tools/sip-header-diff/index.ts", []byte("console.log('v2')"))
	changed := register(t, e, "tok-qa", projectHOS, sipPath)
	if changed.ID != v.ID || changed.Approved || changed.Fingerprint == v.Fingerprint {
		t.Fatalf("changed folder: %+v, want the same id, a new fingerprint and no approval", changed)
	}

	e.scm.SetFile("main", "tests/tools/sip-header-diff/out/results.json", []byte("{}"))
	if after := register(t, e, "tok-qa", projectHOS, sipPath); after.Fingerprint != changed.Fingerprint {
		t.Fatalf("a file under out/ changed the fingerprint")
	}
}

func TestVerifiers_FingerprintMatchesTheRunner(t *testing.T) {
	e := newEnv(t)
	files := map[string][]byte{
		"verifier.json": []byte(`{"name":"tool-a","language":"python","entry":"main.py","outputs":[{"name":"r","kind":"json","path":"out/r.json"}],"approved":true}`),
		"main.py":       []byte("print(1)"),
		"lib/util.py":   []byte("x = 1"),
	}
	for name, content := range files {
		e.scm.SetFile("main", "tests/tools/tool-a/"+name, content)
	}
	v := register(t, e, "tok-qa", projectHOS, "tests/tools/tool-a/verifier.json")
	if v.Manifest.Command != "python3 main.py" || strings.Join(v.Manifest.Outputs, ",") != "out/r.json" || strings.Join(v.Manifest.Inputs, ",") != "" {
		t.Fatalf("strict shape read as %+v", v.Manifest)
	}

	dir := filepath.Join(t.TempDir(), "tool-a")
	for name, content := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := verifiers.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.Fingerprint != m.Fingerprint {
		t.Fatalf("fingerprint %s, the runner's Load computes %s", v.Fingerprint, m.Fingerprint)
	}
}

func TestVerifiers_RegisterRefusesWhatIsNotAManifest(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	e.scm.SetFile("main", "tests/tools/wrong-name/verifier.json", []byte(`{"name":"other","command":"x"}`))
	e.scm.SetFile("main", "tests/tools/no-command/verifier.json", []byte(`{"name":"no-command"}`))
	e.scm.SetFile("main", "tests/tools/bad-json/verifier.json", []byte(`{`))
	e.scm.SetFile("main", "tests/tools/bad-input/verifier.json", []byte(`{"name":"bad-input","command":"x","inputs":[{"kind":"file"}]}`))
	e.scm.SetFile("main", "tests/tools/bad-cmd/verifier.json", []byte(`{"name":"bad-cmd","command":7}`))
	e.scm.SetFile("main", "tests/tools/neg/verifier.json", []byte(`{"name":"neg","command":"x","timeoutMs":-5}`))

	for name, tc := range map[string]struct{ path, code string }{
		"outside tests/tools": {"src/verifier.json", CodeInvalidPath},
		"traversal":           {"tests/tools/../../etc/verifier.json", CodeInvalidPath},
		"not kebab":           {"tests/tools/Bad_Name/verifier.json", CodeInvalidPath},
		"not the manifest":    {"tests/tools/sip-header-diff/index.ts", CodeInvalidPath},
		"missing":             {"tests/tools/ghost/verifier.json", CodeManifestNotFound},
		"name differs":        {"tests/tools/wrong-name/verifier.json", CodeInvalidManifest},
		"no command":          {"tests/tools/no-command/verifier.json", CodeInvalidManifest},
		"bad json":            {"tests/tools/bad-json/verifier.json", CodeInvalidManifest},
		"input without name":  {"tests/tools/bad-input/verifier.json", CodeInvalidManifest},
		"command of a number": {"tests/tools/bad-cmd/verifier.json", CodeInvalidManifest},
		"negative timeout":    {"tests/tools/neg/verifier.json", CodeInvalidManifest},
	} {
		t.Run(name, func(t *testing.T) {
			rec := e.do(t, "POST", "/v1/verifiers", "tok-qa", projectHOS, jsonBody(t, map[string]string{"path": tc.path}))
			wantCode(t, rec, http.StatusUnprocessableEntity, tc.code)
		})
	}
	wantCode(t, e.do(t, "POST", "/v1/verifiers", "tok-qa", projectHOS, `{"path":"`+sipPath+`","bogus":1}`), http.StatusBadRequest, "bad_request")
	wantCode(t, e.do(t, "POST", "/v1/verifiers", "tok-qa", projectHOS, jsonBody(t, map[string]string{"path": sipPath, "ref": "no-such-branch"})), http.StatusUnprocessableEntity, CodeManifestNotFound)
	if rows, _ := e.ver.List(context.Background(), projectHOS); len(rows) != 0 {
		t.Fatalf("refused registrations stored %d verifiers", len(rows))
	}
}

func TestVerifiers_RegisterReadsTheRequestedRef(t *testing.T) {
	e := newEnv(t)
	e.scm.SetFile("feature", sipPath, fixture(t, sipPath))
	wantCode(t, e.do(t, "POST", "/v1/verifiers", "tok-qa", projectHOS, jsonBody(t, map[string]string{"path": sipPath})), http.StatusUnprocessableEntity, CodeManifestNotFound)
	rec := e.do(t, "POST", "/v1/verifiers", "tok-qa", projectHOS, jsonBody(t, map[string]string{"path": sipPath, "ref": "feature"}))
	wantStatus(t, rec, http.StatusCreated)
}

func TestVerifiers_ListIsPagedByNameAndScopedToTheProject(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	e.scm.SetFile("main", "tests/tools/aaa-tool/verifier.json", []byte(`{"name":"aaa-tool","command":"run"}`))
	register(t, e, "tok-qa", projectHOS, sipPath)
	register(t, e, "tok-qa", projectHOS, "tests/tools/aaa-tool/verifier.json")

	type page struct {
		Items      []verifierView `json:"items"`
		NextCursor *string        `json:"nextCursor"`
	}
	p1 := decode[page](t, e.do(t, "GET", "/v1/verifiers?limit=1", "tok-viewer", projectHOS, ""))
	if len(p1.Items) != 1 || p1.Items[0].Name != "aaa-tool" || p1.NextCursor == nil {
		t.Fatalf("page 1 %+v", p1)
	}
	p2 := decode[page](t, e.do(t, "GET", "/v1/verifiers?limit=1&cursor="+*p1.NextCursor, "tok-viewer", projectHOS, ""))
	if len(p2.Items) != 1 || p2.Items[0].Name != "sip-header-diff" || p2.NextCursor != nil {
		t.Fatalf("page 2 %+v", p2)
	}
	all := decode[page](t, e.do(t, "GET", "/v1/verifiers", "tok-viewer", projectHOS, ""))
	if len(all.Items) != 2 || all.NextCursor != nil {
		t.Fatalf("full list %+v", all)
	}
	if other := decode[page](t, e.do(t, "GET", "/v1/verifiers", "tok-loom", projectLoom, "")); len(other.Items) != 0 {
		t.Fatalf("another project sees %+v", other)
	}
	wantCode(t, e.do(t, "GET", "/v1/verifiers?cursor=***", "tok-viewer", projectHOS, ""), http.StatusBadRequest, "bad_request")
}

func TestVerifiers_DeleteIsRefusedWhileRunCasesReferenceIt(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	v := register(t, e, "tok-qa", projectHOS, sipPath)
	e.cases.Use(projectHOS, "sip-header-diff")

	body := wantCode(t, e.do(t, "DELETE", "/v1/verifiers/"+v.ID, "tok-admin", projectHOS, ""), http.StatusConflict, "conflict")
	if !strings.Contains(body["message"], "sip-header-diff") {
		t.Fatalf("message %q does not name the verifier", body["message"])
	}
	if _, err := e.ver.Get(context.Background(), projectHOS, v.ID); err != nil {
		t.Fatalf("a refused delete removed the verifier: %v", err)
	}

	other := newEnv(t)
	withSipFixture(t, other)
	free := register(t, other, "tok-qa", projectHOS, sipPath)
	wantStatus(t, other.do(t, "DELETE", "/v1/verifiers/"+free.ID, "tok-admin", projectHOS, ""), http.StatusNoContent)
	wantCode(t, other.do(t, "POST", "/v1/verifiers/"+free.ID+"/approve", "tok-approver", projectHOS, ""), http.StatusNotFound, "not_found")
	last := other.aud.Events()
	if len(last) != 1 || last[0].Action != ActionVerifierDeleted || last[0].Actor != "u-admin" {
		t.Fatalf("audit after delete %+v", last)
	}
	wantCode(t, other.do(t, "DELETE", "/v1/verifiers/"+free.ID, "tok-admin", projectHOS, ""), http.StatusNotFound, "not_found")
}

func TestVerifiers_DeleteNeedsProjectAdminAndStaysInTheProject(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	v := register(t, e, "tok-qa", projectHOS, sipPath)

	for _, token := range []string{"tok-qa", "tok-approver", "tok-viewer"} {
		wantCode(t, e.do(t, "DELETE", "/v1/verifiers/"+v.ID, token, projectHOS, ""), http.StatusForbidden, "forbidden")
	}
	wantCode(t, e.do(t, "DELETE", "/v1/verifiers/"+v.ID, "tok-loom", projectLoom, ""), http.StatusNotFound, "not_found")
	wantCode(t, e.do(t, "POST", "/v1/verifiers/"+v.ID+"/approve", "tok-loom", projectLoom, ""), http.StatusNotFound, "not_found")
	wantCode(t, e.do(t, "DELETE", "/v1/verifiers/"+v.ID, "tok-other", projectHOS, ""), http.StatusNotFound, "not_found")
	if _, err := e.ver.Get(context.Background(), projectHOS, v.ID); err != nil {
		t.Fatalf("verifier is gone: %v", err)
	}
}

func TestVerifiers_MissingProjectOrTokenIsRefusedByTheChain(t *testing.T) {
	e := newEnv(t)
	wantCode(t, e.do(t, "GET", "/v1/verifiers", "tok-viewer", "", ""), http.StatusBadRequest, "bad_request")
	wantCode(t, e.do(t, "GET", "/v1/verifiers", "", projectHOS, ""), http.StatusUnauthorized, "unauthorized")
}

func TestVerifiers_ARepositoryFailureIsAnInternalErrorAndStoresNothing(t *testing.T) {
	e := newEnv(t)
	withSipFixture(t, e)
	for _, method := range []string{"GetFile", "ListFiles"} {
		e.scm.FailWith(method, errors.New("connector down"))
		rec := e.do(t, "POST", "/v1/verifiers", "tok-qa", projectHOS, jsonBody(t, map[string]string{"path": sipPath}))
		body := wantCode(t, rec, http.StatusInternalServerError, "internal")
		if strings.Contains(body["message"], "connector down") {
			t.Fatalf("%s: the internal error leaked: %q", method, body["message"])
		}
		e.scm.ClearFailures()
	}
	if rows, _ := e.ver.List(context.Background(), projectHOS); len(rows) != 0 {
		t.Fatalf("%d verifiers stored", len(rows))
	}
}
