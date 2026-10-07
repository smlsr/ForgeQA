package datasets

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/auth/authtest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/httpx"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/verifiers"
)

// seedPackSIP puts the sip-header-diff example of the spec pack (the ticket's
// fixture) into the fake repository.
func seedPackSIP(t *testing.T, f *fixture) {
	t.Helper()
	f.scm.SetFile("main", pathSIP, readFile(t, "testdata", "pack-sip-header-diff.json"))
}

// seedAuthoredSIP puts the pkg/lib/verifiers authoring-shape example, with its
// check.py, into the fake repository and returns its folder on disk.
func seedAuthoredSIP(t *testing.T, f *fixture) string {
	t.Helper()
	dir := filepath.Join(repoRoot(t), "skills", "custom-verifier", "examples", "sip-header-diff")
	f.scm.SetFile("main", pathSIP, readFile(t, dir, "verifier.json"))
	f.scm.SetFile("main", "tests/tools/sip-header-diff/check.py", readFile(t, dir, "check.py"))
	return dir
}

func register(t *testing.T, f *fixture, token, path string) *httptest.ResponseRecorder {
	t.Helper()
	return f.do(http.MethodPost, "/v1/verifiers", token, `{"path":"`+path+`"}`)
}

func TestVerifiers_AC3_registerAndApprove(t *testing.T) {
	f := newFixture(t)
	seedPackSIP(t, f)

	rec := f.do(http.MethodPost, "/v1/verifiers", authtest.TokenT1QA, `{"path":"`+pathSIP+`"}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	v := decode[verifierView](t, rec)
	if v.Manifest.Name != "sip-header-diff" || v.Name != "sip-header-diff" || v.Path != pathSIP {
		t.Errorf("view = %+v", v)
	}
	if v.Approved || v.Manifest.Approved {
		t.Error("a new verifier must be unapproved")
	}
	if strings.Join(v.Manifest.Inputs, ",") != "observations,expected" || strings.Join(v.Manifest.Outputs, ",") != "out/results.json" {
		t.Errorf("inputs/outputs = %v / %v", v.Manifest.Inputs, v.Manifest.Outputs)
	}
	if v.Manifest.Command != "bun run index.ts" || v.Manifest.TimeoutMinutes != 1 || v.Fingerprint == "" || v.Manifest.Fingerprint != v.Fingerprint {
		t.Errorf("manifest = %+v, fingerprint %q", v.Manifest, v.Fingerprint)
	}

	approve := "/v1/verifiers/" + v.ID + "/approve"
	if rec := f.do(http.MethodPost, approve, authtest.TokenT1QA, ""); rec.Code != http.StatusForbidden {
		t.Errorf("qa approving: %d, want 403", rec.Code)
	}
	if got := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, "/v1/verifiers", authtest.TokenT1Viewer, "")); len(got.Items) != 1 || got.Items[0].Approved {
		t.Errorf("list before approval = %+v", got.Items)
	}

	rec = f.do(http.MethodPost, approve, authtest.TokenT1Approver, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", rec.Code, rec.Body.String())
	}
	if got := decode[verifierView](t, rec); !got.Approved || !got.Manifest.Approved || got.ID != v.ID {
		t.Errorf("approved view = %+v", got)
	}
	if got := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, "/v1/verifiers", authtest.TokenT1Viewer, "")); len(got.Items) != 1 || !got.Items[0].Approved {
		t.Errorf("list after approval = %+v", got.Items)
	}

	var approvals int
	for _, ev := range f.audit.Events() {
		if ev.Action != ActionVerifierApproved {
			continue
		}
		approvals++
		if ev.Actor != "u-appr" || ev.TenantID != "t1" || ev.ProjectID != "p-hos" ||
			ev.Payload["verifierId"] != v.ID || ev.Payload["name"] != "sip-header-diff" || ev.Payload["fingerprint"] != v.Fingerprint {
			t.Errorf("audit row = %+v", ev)
		}
	}
	if approvals != 1 {
		t.Errorf("%d approval audit rows, want 1", approvals)
	}
}

func TestVerifiers_AC3_authoringShapeMatchesTheLibraryFingerprint(t *testing.T) {
	f := newFixture(t)
	dir := seedAuthoredSIP(t, f)

	rec := register(t, f, authtest.TokenT1QA, pathSIP)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: %d %s", rec.Code, rec.Body.String())
	}
	v := decode[verifierView](t, rec)

	loaded, err := verifiers.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if v.Fingerprint != loaded.Fingerprint {
		t.Errorf("fingerprint %s differs from verifiers.Load %s", v.Fingerprint, loaded.Fingerprint)
	}
	want := loaded.Common()
	got := v.Manifest
	if got.Command != want.Command || strings.Join(got.Inputs, ",") != "expected,observed" || strings.Join(got.Outputs, ",") != "out/results.xml,out/diff.json" {
		t.Errorf("manifest = %+v, want command %q", got, want.Command)
	}
}

func TestVerifiers_AC5_registeringAgainKeepsApprovalOnlyForTheSameFolder(t *testing.T) {
	f := newFixture(t)
	seedPackSIP(t, f)
	v := decode[verifierView](t, register(t, f, authtest.TokenT1QA, pathSIP))
	if rec := f.do(http.MethodPost, "/v1/verifiers/"+v.ID+"/approve", authtest.TokenT1Approver, ""); rec.Code != http.StatusOK {
		t.Fatalf("approve: %d", rec.Code)
	}

	same := decode[verifierView](t, register(t, f, authtest.TokenT1QA, pathSIP))
	if same.ID != v.ID || !same.Approved || same.Fingerprint != v.Fingerprint {
		t.Errorf("unchanged folder lost its approval: %+v", same)
	}

	edited := strings.Replace(string(readFile(t, "testdata", "pack-sip-header-diff.json")), `"timeoutMs": 60000`, `"timeoutMs": 120000`, 1)
	f.scm.SetFile("main", pathSIP, []byte(edited))
	changed := decode[verifierView](t, register(t, f, authtest.TokenT1QA, pathSIP))
	if changed.ID != v.ID || changed.Approved || changed.Fingerprint == v.Fingerprint || changed.Manifest.TimeoutMinutes != 2 {
		t.Errorf("edited folder kept its approval or fingerprint: %+v", changed)
	}
}

func TestVerifiers_AC5_approveRefusesAFingerprintThatWasNotReviewed(t *testing.T) {
	f := newFixture(t)
	seedPackSIP(t, f)
	v := decode[verifierView](t, register(t, f, authtest.TokenT1QA, pathSIP))
	approve := "/v1/verifiers/" + v.ID + "/approve"

	if rec := f.do(http.MethodPost, approve, authtest.TokenT1Approver, `{"fingerprint":"deadbeef"}`); rec.Code != http.StatusConflict {
		t.Errorf("stale fingerprint: %d %s, want 409", rec.Code, rec.Body.String())
	}
	if got := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, "/v1/verifiers", authtest.TokenT1Viewer, "")); got.Items[0].Approved {
		t.Error("a refused approval changed the verifier")
	}
	if rec := f.do(http.MethodPost, approve, authtest.TokenT1Approver, `{"fingerprint":"`+v.Fingerprint+`"}`); rec.Code != http.StatusOK {
		t.Errorf("matching fingerprint: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.do(http.MethodPost, "/v1/verifiers/nope/approve", authtest.TokenT1Approver, ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: %d", rec.Code)
	}
}

func TestVerifiers_AC5_invalidPathsAndManifestsAre422(t *testing.T) {
	f := newFixture(t)
	good := string(readFile(t, "testdata", "pack-sip-header-diff.json"))
	f.scm.SetFile("main", "tests/tools/other-tool/verifier.json", []byte(good))
	f.scm.SetFile("main", "tests/tools/no-command/verifier.json", []byte(`{"name":"no-command"}`))
	f.scm.SetFile("main", "tests/tools/not-json/verifier.json", []byte(`{`))
	f.scm.SetFile("main", "tests/tools/no-entry/verifier.json", []byte(`{"name":"no-entry","language":"python","entry":"run.py","outputs":[{"name":"r","kind":"json","path":"out/r.json"}]}`))
	f.scm.SetFile("main", "tests/tools/bad-lang/verifier.json", []byte(`{"name":"bad-lang","language":"cobol","entry":"run.py"}`))
	f.scm.SetFile("main", "tests/tools/bad-lang/run.py", []byte("print()"))

	for path, why := range map[string]string{
		"verifier.json":                          "path outside tests/tools",
		"tests/tools/Bad_Name/verifier.json":     "name not kebab-case",
		"tests/tools/sip-header-diff/other.json": "not a verifier.json",
		"tests/tools/../tools/x/verifier.json":   "path traversal",
		"tests/tools/other-tool/verifier.json":   "name differs from folder",
		"tests/tools/no-command/verifier.json":   "schema: command required",
		"tests/tools/not-json/verifier.json":     "not JSON",
		"tests/tools/no-entry/verifier.json":     "entry not in folder",
		"tests/tools/bad-lang/verifier.json":     "unsupported language",
	} {
		rec := register(t, f, authtest.TokenT1QA, path)
		if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"code":"`+CodeInvalidManifest+`"`) {
			t.Errorf("%s (%s): %d %s, want 422 %s", path, why, rec.Code, rec.Body.String(), CodeInvalidManifest)
		}
	}
	if rec := register(t, f, authtest.TokenT1QA, "tests/tools/missing-tool/verifier.json"); rec.Code != http.StatusNotFound {
		t.Errorf("missing manifest: %d %s, want 404", rec.Code, rec.Body.String())
	}
	if got := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, "/v1/verifiers", authtest.TokenT1Viewer, "")); len(got.Items) != 0 {
		t.Errorf("a refused manifest was stored: %+v", got.Items)
	}
}

func TestVerifiers_AC5_registerNeedsARepositoryConnector(t *testing.T) {
	f := newFixture(t, func(_ *fixture, c *Config) { c.Repo = nil })
	rec := register(t, f, authtest.TokenT1QA, pathSIP)
	if rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), CodeRepoUnavailable) {
		t.Errorf("no connector: %d %s", rec.Code, rec.Body.String())
	}
	if rec := f.do(http.MethodPost, "/v1/verifiers", authtest.TokenT1Viewer, `{"path":"`+pathSIP+`"}`); rec.Code != http.StatusForbidden {
		t.Errorf("viewer register: %d, want 403", rec.Code)
	}
	if rec := f.do(http.MethodPost, "/v1/verifiers", authtest.TokenT1QA, `{"path":"`+pathSIP+`","x":1}`); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: %d, want 400", rec.Code)
	}
}

func TestVerifiers_AC5_deleteIsRefusedWhileRunCasesReferenceTheVerifier(t *testing.T) {
	f := newFixture(t)
	seedPackSIP(t, f)
	v := decode[verifierView](t, register(t, f, authtest.TokenT1QA, pathSIP))
	target := "/v1/verifiers/" + v.ID

	f.usage.Use("p-hos", v.ID)
	rec := f.do(http.MethodDelete, target, authtest.TokenT1Admin, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"code":"conflict"`) {
		t.Fatalf("referenced delete: %d %s, want 409", rec.Code, rec.Body.String())
	}
	if got := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, "/v1/verifiers", authtest.TokenT1Viewer, "")); len(got.Items) != 1 {
		t.Error("a refused delete removed the verifier")
	}

	freeBody := strings.Replace(string(readFile(t, "testdata", "pack-sip-header-diff.json")), "sip-header-diff", "free-tool", 1)
	f.scm.SetFile("main", "tests/tools/free-tool/verifier.json", []byte(freeBody))
	free := decode[verifierView](t, register(t, f, authtest.TokenT1QA, "tests/tools/free-tool/verifier.json"))
	if rec := f.do(http.MethodDelete, "/v1/verifiers/"+free.ID, authtest.TokenT1QA, ""); rec.Code != http.StatusForbidden {
		t.Errorf("qa delete: %d, want 403", rec.Code)
	}
	if rec := f.do(http.MethodDelete, "/v1/verifiers/"+free.ID, authtest.TokenT1Admin, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unreferenced delete: %d %s, want 204", rec.Code, rec.Body.String())
	}
	if got := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, "/v1/verifiers", authtest.TokenT1Viewer, "")); len(got.Items) != 1 || got.Items[0].ID != v.ID {
		t.Errorf("list after delete = %+v", got.Items)
	}
	if rec := f.do(http.MethodDelete, "/v1/verifiers/"+free.ID, authtest.TokenT1Admin, ""); rec.Code != http.StatusNotFound {
		t.Errorf("second delete: %d, want 404", rec.Code)
	}
	var deleted int
	for _, ev := range f.audit.Events() {
		if ev.Action == ActionVerifierDeleted && ev.Payload["verifierId"] == free.ID {
			deleted++
		}
	}
	if deleted != 1 {
		t.Errorf("%d delete audit rows, want 1", deleted)
	}
}

func TestVerifiers_AC5_otherProjectsCannotSeeOrChangeAVerifier(t *testing.T) {
	f := newFixture(t)
	seedPackSIP(t, f)
	v := decode[verifierView](t, register(t, f, authtest.TokenT1QA, pathSIP))

	if got := decode[httpx.Page[verifierView]](t, f.doAs(http.MethodGet, "/v1/verifiers", authtest.TokenT1Loom, authtest.ProjectLoom, "")); len(got.Items) != 0 {
		t.Errorf("other project lists %d verifiers", len(got.Items))
	}
	for _, c := range []struct{ method, path string }{{http.MethodPost, "/approve"}, {http.MethodDelete, ""}} {
		token := authtest.TokenT1Admin
		if rec := f.doAs(c.method, "/v1/verifiers/"+v.ID+c.path, token, authtest.ProjectLoom, ""); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s from another project: %d, want 404", c.method, c.path, rec.Code)
		}
	}
}

func TestVerifiers_AC5_listPaginatesByName(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"charlie", "alpha", "bravo"} {
		body := strings.Replace(string(readFile(t, "testdata", "pack-sip-header-diff.json")), "sip-header-diff", name, 1)
		f.scm.SetFile("main", "tests/tools/"+name+"/verifier.json", []byte(body))
		if rec := register(t, f, authtest.TokenT1QA, "tests/tools/"+name+"/verifier.json"); rec.Code != http.StatusCreated {
			t.Fatalf("register %s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	var names []string
	cursor := ""
	for page := 0; page < 5; page++ {
		target := "/v1/verifiers?limit=2"
		if cursor != "" {
			target += "&cursor=" + cursor
		}
		p := decode[httpx.Page[verifierView]](t, f.do(http.MethodGet, target, authtest.TokenT1Viewer, ""))
		for _, it := range p.Items {
			names = append(names, it.Name)
		}
		if p.NextCursor == nil {
			break
		}
		cursor = *p.NextCursor
	}
	if strings.Join(names, ",") != "alpha,bravo,charlie" {
		t.Errorf("names = %v", names)
	}
}

func TestVerifiers_AC5_mountRefusesAnIncompleteConfig(t *testing.T) {
	if err := Mount(nil, Config{}); err == nil {
		t.Error("Mount accepted an empty Config")
	}
}
