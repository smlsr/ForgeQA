package gitlab_test

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/gitlab"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

var update = flag.Bool("update", false, "rewrite golden files")

var ctx = context.Background()

func mustNil(t *testing.T, err error, what string) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func TestGitlab_AC1_GetPRReturnsMRAndUpsertUpdatesMarkerNote(t *testing.T) {
	a := newCassetteAdapter(t, "mr5", gitlab.Config{})

	pr, err := a.GetPR(ctx, "5")
	mustNil(t, err, "GetPR")
	want := common.PullRequest{ID: "5", Title: "FQA-12 Add login", Head: branchFeat, Base: "main", HeadSHA: shaFeature,
		URL: testHost + "/group/app/-/merge_requests/5", State: "open"}
	if pr != want {
		t.Errorf("GetPR = %+v, want %+v", pr, want)
	}

	mr, err := a.GetMergeRequest(ctx, "!5")
	mustNil(t, err, "GetMergeRequest")
	if mr.IID != 5 || mr.Head != branchFeat || mr.HeadSHA != shaFeature || mr.Description != "Adds the login form." {
		t.Errorf("GetMergeRequest = iid %d head %q sha %q desc %q", mr.IID, mr.Head, mr.HeadSHA, mr.Description)
	}
	wantChanges := []common.ChangedFile{
		{Path: "cmd/app/main.go", Status: "modified"},
		{Path: "cmd/app/login.go", Status: "added"},
		{Path: "docs/guide.md", OldPath: "docs/old.md", Status: "renamed"},
	}
	if len(mr.Changes) != len(wantChanges) {
		t.Fatalf("Changes = %+v, want %+v", mr.Changes, wantChanges)
	}
	for i, c := range wantChanges {
		if mr.Changes[i] != c {
			t.Errorf("Changes[%d] = %+v, want %+v", i, mr.Changes[i], c)
		}
	}
	if len(mr.Notes) != 3 || !mr.Notes[0].System || mr.Notes[1].Author != "alice" || !strings.Contains(mr.Notes[2].Body, "older verdict") {
		t.Errorf("Notes = %+v, want the system note, alice's note and the marker note", mr.Notes)
	}

	id, err := a.UpsertPRComment(ctx, "5", "forge-qa:verdict", "PASS: 12 of 12 cases")
	mustNil(t, err, "UpsertPRComment")
	if id != "103" {
		t.Errorf("UpsertPRComment id = %q, want the existing marker note 103", id)
	}
	after, err := a.GetMergeRequest(ctx, "5")
	mustNil(t, err, "GetMergeRequest after upsert")
	if len(after.Notes) != 3 || after.Notes[2].ID != "103" || after.Notes[2].Body != "<!-- forge-qa:verdict -->\nPASS: 12 of 12 cases" {
		t.Errorf("after upsert notes = %+v, want note 103 edited in place", after.Notes)
	}

	other, err := a.UpsertPRComment(ctx, "5", "forge-qa:other", "second marker")
	mustNil(t, err, "UpsertPRComment other marker")
	if other == "103" || other == "" {
		t.Errorf("a new marker returned note id %q, want a new note", other)
	}
}

func TestGitlab_AC1_UpsertEditsInPlaceAndSkipsUnchangedBodies(t *testing.T) {
	a, f := newFakeAdapter(t, gitlab.Config{})
	id, err := a.UpsertPRComment(ctx, "5", "forge-qa:verdict", "new verdict")
	mustNil(t, err, "first upsert")
	again, err := a.UpsertPRComment(ctx, "5", "forge-qa:verdict", "new verdict")
	mustNil(t, err, "second upsert")
	if id != "103" || again != id {
		t.Errorf("ids = %q, %q, want 103 twice", id, again)
	}
	notes := f.noteList(5)
	if len(notes) != 3 || notes[2].Body != "<!-- forge-qa:verdict -->\nnew verdict" {
		t.Errorf("notes = %+v, want 3 with the marker note edited", notes)
	}
	var writes int
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "PUT ") || strings.HasPrefix(r, "POST ") {
			writes++
		}
	}
	if writes != 1 {
		t.Errorf("writes = %d, want exactly one PUT (the unchanged second upsert writes nothing)", writes)
	}

	tagged := "<!-- forge-qa:verdict -->\nalready tagged"
	if _, err := a.UpsertPRComment(ctx, "5", "forge-qa:verdict", tagged); err != nil {
		t.Fatal(err)
	}
	if got := f.noteList(5)[2].Body; got != tagged {
		t.Errorf("a body that carries the tag is stored as is, got %q", got)
	}

	if _, err := a.UpsertPRComment(ctx, "999", "m", "x"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown merge request err = %v, want ErrNotFound", err)
	}
	if _, err := a.UpsertPRComment(ctx, "5", "bad --> marker", "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("marker closing the tag err = %v, want ErrInvalid", err)
	}
}

func TestGitlab_AC2_SetStatusMapsVerdictToCommitStatus(t *testing.T) {
	const consoleURL = "https://qa.example.test/runs/r-1"
	cases := []struct{ verdict, state, want string }{
		{"pass", "success", "success"},
		{"fail", "failure", "failed"},
		{"risk", "error", "canceled"},
	}
	a, f := newFakeAdapter(t, gitlab.Config{})
	for _, c := range cases {
		if err := a.SetStatus(ctx, shaFeature, "forge-qa", c.state, consoleURL, c.verdict); err != nil {
			t.Fatalf("SetStatus(%s): %v", c.state, err)
		}
	}
	got := f.statusLog()
	if len(got) != len(cases) {
		t.Fatalf("statuses = %+v, want %d", got, len(cases))
	}
	for i, c := range cases {
		s := got[i]
		if s.SHA != shaFeature || s.Name != "forge-qa" || s.State != c.want || s.URL != consoleURL || s.Desc != c.verdict {
			t.Errorf("status %d = %+v, want forge-qa %s on %s with target_url %s", i, s, c.want, shaFeature, consoleURL)
		}
	}

	replay := newCassetteAdapter(t, "statuses", gitlab.Config{})
	for _, c := range cases {
		if err := replay.SetStatus(ctx, shaFeature, "forge-qa", c.state, consoleURL, c.verdict); err != nil {
			t.Errorf("recorded SetStatus(%s): %v", c.state, err)
		}
	}
}

func TestGitlab_AC2_VerdictNamesGitLabNamesAndDefaults(t *testing.T) {
	a, f := newFakeAdapter(t, gitlab.Config{})
	for _, st := range []string{"PASS", "fail", "Risk", "failed", "canceled", "cancelled", "running", "pending"} {
		if err := a.SetStatus(ctx, shaMain, "", st, "", ""); err != nil {
			t.Fatalf("SetStatus(%q): %v", st, err)
		}
		if st == "running" || st == "pending" {
			if err := a.SetStatus(ctx, shaMain, "", "success", "", ""); err != nil {
				t.Fatalf("closing %q: %v", st, err)
			}
		}
	}
	var states []string
	for _, s := range f.statusLog() {
		if s.Name != "forge-qa" {
			t.Errorf("empty name stored as %q, want forge-qa", s.Name)
		}
		states = append(states, s.State)
	}
	want := "success failed canceled failed canceled canceled success success"
	if strings.Join(states, " ") != want {
		t.Errorf("states = %v, want %s", states, want)
	}

	for _, bad := range []struct{ sha, state string }{{shaMain, "weird"}, {"not-a-sha", "success"}, {"", "success"}} {
		if err := a.SetStatus(ctx, bad.sha, "forge-qa", bad.state, "", ""); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("SetStatus(%q, %q) err = %v, want ErrInvalid", bad.sha, bad.state, err)
		}
	}

	long := strings.Repeat("é", 400)
	mustNil(t, a.SetStatus(ctx, shaMain, "forge-qa", "success", "", long), "long description")
	last := f.statusLog()
	if n := len([]rune(last[len(last)-1].Desc)); n != 255 {
		t.Errorf("description has %d runes, want 255", n)
	}
}

func TestGitlab_AC2_RepeatedNonTerminalStateIsIdempotent(t *testing.T) {
	a, f := newFakeAdapter(t, gitlab.Config{})
	for i := 0; i < 2; i++ {
		if err := a.SetStatus(ctx, shaMain, "forge-qa", "pending", "", ""); err != nil {
			t.Fatalf("pending #%d: %v", i+1, err)
		}
	}
	if n := len(f.statusLog()); n != 1 {
		t.Errorf("statuses = %d, want 1 after a repeated pending", n)
	}
	mustNil(t, a.SetStatus(ctx, shaMain, "forge-qa", "running", "", ""), "pending to running")
	if err := a.SetStatus(ctx, shaMain, "forge-qa", "pending", "", ""); !errors.Is(err, ports.ErrConflict) {
		t.Errorf("running back to pending err = %v, want ErrConflict", err)
	}
}

func TestGitlab_AC3_WebhookVerifyRejectsBadTokenAndDecodesMRUpdate(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	update := map[string]any{
		"object_kind": "merge_request",
		"user":        map[string]string{"username": "alice"},
		"project":     map[string]string{"path_with_namespace": testProject},
		"object_attributes": map[string]any{
			"iid": 5, "title": "Add login", "source_branch": branchFeat, "target_branch": "main",
			"action": "update", "state": "opened", "last_commit": map[string]string{"id": shaFeature},
		},
	}
	for _, tok := range []string{"", "wrong-token", webhookSecret + "x", webhookSecret[:5]} {
		_, err := a.WebhookVerify(ctx, hookRequest(t, tok, update))
		if !errors.Is(err, gitlab.ErrBadSignature) {
			t.Errorf("token %q err = %v, want ErrBadSignature", tok, err)
		}
	}

	ev, err := a.VerifyWebhook(ctx, hookRequest(t, webhookSecret, update))
	mustNil(t, err, "VerifyWebhook")
	want := gitlab.Event{
		ScmEvent:  common.ScmEvent{Kind: "pr_updated", Repo: testProject, PRID: "5", Ref: branchFeat, SHA: shaFeature, Actor: "alice"},
		TicketKey: "FQA-12", Action: "update",
	}
	if ev != want {
		t.Errorf("event = %+v, want %+v", ev, want)
	}

	port, err := a.WebhookVerify(ctx, hookRequest(t, webhookSecret, update))
	mustNil(t, err, "WebhookVerify")
	if port != want.ScmEvent {
		t.Errorf("port event = %+v, want %+v", port, want.ScmEvent)
	}
}

func TestGitlab_AC3_NoSecretConfiguredFailsClosed(t *testing.T) {
	a, err := gitlab.New(gitlab.Config{ProjectPath: testProject}, connectors.NewSecret(testToken), nil)
	mustNil(t, err, "New")
	_, err = a.WebhookVerify(ctx, hookRequest(t, "anything", `{"object_kind":"push"}`))
	if !errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("err = %v, want ErrBadSignature without a configured secret", err)
	}
	empty := newAdapter(t, nil, gitlab.Config{}, gitlab.WithWebhookSecret(secretValue("").get))
	if _, err := empty.WebhookVerify(ctx, hookRequest(t, "", `{}`)); !errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("empty secret and empty token err = %v, want ErrBadSignature", err)
	}
}

func TestGitlab_AC3_WebhookSecretIsReadThroughTheResolverOnEachDelivery(t *testing.T) {
	vault := fakes.NewSecretResolver().Set("store:webhook-gitlab", "first-secret-value")
	a := newAdapter(t, nil, gitlab.Config{}, gitlab.WithWebhookSecretRef(vault, "store:webhook-gitlab"))
	body := `{"object_kind":"push","ref":"refs/heads/main","after":"` + shaMain + `"}`
	if _, err := a.VerifyWebhook(ctx, hookRequest(t, "first-secret-value", body)); err != nil {
		t.Fatalf("first secret: %v", err)
	}
	vault.Set("store:webhook-gitlab", "rotated-secret-value")
	if _, err := a.VerifyWebhook(ctx, hookRequest(t, "first-secret-value", body)); !errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("old secret after rotation err = %v, want ErrBadSignature", err)
	}
	if _, err := a.VerifyWebhook(ctx, hookRequest(t, "rotated-secret-value", body)); err != nil {
		t.Errorf("rotated secret: %v", err)
	}
	broken := newAdapter(t, nil, gitlab.Config{}, gitlab.WithWebhookSecretRef(vault, "store:missing"))
	if _, err := broken.VerifyWebhook(ctx, hookRequest(t, "x", body)); err == nil || errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("an unresolvable secret err = %v, want a resolver error", err)
	}
}

type failingBody struct{ t *testing.T }

func (b failingBody) Read([]byte) (int, error) {
	b.t.Error("the body was read before the token was checked")
	return 0, errors.New("unreachable")
}

func TestGitlab_AC3_TokenIsCheckedBeforeTheBodyIsRead(t *testing.T) {
	a := newAdapter(t, nil, gitlab.Config{})
	req := httptest.NewRequest(http.MethodPost, "/hooks/gitlab", failingBody{t})
	req.Header.Set(gitlab.HeaderToken, "wrong")
	if _, err := a.WebhookVerify(ctx, req); !errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("err = %v, want ErrBadSignature", err)
	}
}

func TestGitlab_AC4_SelfManagedPathPrefixURLsGolden(t *testing.T) {
	cfg := gitlab.Config{BaseURL: "https://git.corp.example/gitlab/", ProjectPath: "platform/sub group/app"}
	a, f := newFakeAdapterForProject(t, cfg, "platform/sub group/app")

	_, err := a.Probe(ctx)
	mustNil(t, err, "Probe")
	_, err = a.ListFiles(ctx, "main", "cmd/app")
	mustNil(t, err, "ListFiles")
	_, err = a.GetFile(ctx, "main", "cmd/app/main.go")
	mustNil(t, err, "GetFile")
	_, err = a.Blame(ctx, "main", "README.md")
	mustNil(t, err, "Blame")
	_, err = a.Diff(ctx, "main", branchFeat)
	mustNil(t, err, "Diff")
	_, err = a.GetPR(ctx, "5")
	mustNil(t, err, "GetPR")
	_, err = a.UpsertPRComment(ctx, "5", "forge-qa:verdict", "v")
	mustNil(t, err, "UpsertPRComment")
	mustNil(t, a.SetStatus(ctx, shaFeature, "forge-qa", "success", "https://qa.example.test/r/1", "ok"), "SetStatus")
	mustNil(t, a.CreateBranch(ctx, "qa/FQA-1/pass1", "main"), "CreateBranch")
	_, err = a.OpenPR(ctx, "qa/FQA-1/pass1", "main", "QA: FQA-1", "body")
	mustNil(t, err, "OpenPR")
	_, err = a.Search(ctx, "needle-in-util")
	mustNil(t, err, "Search")

	got := strings.Join(f.requests(), "\n") + "\n"
	golden := filepath.Join("testdata", "urls.golden")
	if *update {
		mustNil(t, os.MkdirAll("testdata", 0o755), "mkdir")
		mustNil(t, os.WriteFile(golden, []byte(got), 0o644), "write golden")
	}
	want, err := os.ReadFile(golden)
	mustNil(t, err, "read golden")
	if got != string(want) {
		t.Errorf("request URLs differ from %s (go test -run AC4 -update rewrites it):\n%s", golden, got)
	}
	for _, line := range f.requests() {
		if !strings.Contains(line, "/gitlab/api/v4/projects/platform%2Fsub%20group%2Fapp") {
			t.Errorf("request %q does not use the prefix, API v4 and the escaped project path", line)
		}
	}
}

// requestRecorder keeps the URL of every request and answers 404.
type requestRecorder struct{ urls []string }

func (r *requestRecorder) RoundTrip(req *http.Request) (*http.Response, error) {
	r.urls = append(r.urls, req.URL.String())
	rec := httptest.NewRecorder()
	rec.WriteHeader(http.StatusNotFound)
	return rec.Result(), nil
}

func TestGitlab_AC4_BaseURLForms(t *testing.T) {
	cases := []struct{ name, base, want string }{
		{"default is gitlab.com", "", "https://gitlab.com/api/v4/projects/group%2Fapp"},
		{"trailing slash", "https://git.corp.example/", "https://git.corp.example/api/v4/projects/group%2Fapp"},
		{"path prefix", "https://git.corp.example/tools/gitlab", "https://git.corp.example/tools/gitlab/api/v4/projects/group%2Fapp"},
		{"api suffix already there", "https://git.corp.example/gitlab/api/v4/", "https://git.corp.example/gitlab/api/v4/projects/group%2Fapp"},
		{"port", "http://localhost:8929", "http://localhost:8929/api/v4/projects/group%2Fapp"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := &requestRecorder{}
			a, err := gitlab.New(gitlab.Config{BaseURL: c.base, ProjectPath: "group/app"}, connectors.NewSecret(testToken), newClient(rec))
			mustNil(t, err, "New")
			_, _ = a.Probe(ctx)
			if len(rec.urls) != 1 || rec.urls[0] != c.want {
				t.Errorf("urls = %v, want [%s]", rec.urls, c.want)
			}
		})
	}
}

func TestGitlab_AC4_BadBaseURLAndMissingInputsAreRefused(t *testing.T) {
	secret := connectors.NewSecret(testToken)
	for _, base := range []string{"ftp://git.example", "git.example", "https://user:pw@git.example", "https://git.example/?x=1", "https://git.example/#f"} {
		if _, err := gitlab.New(gitlab.Config{BaseURL: base, ProjectPath: "g/a"}, secret, nil); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("baseUrl %q err = %v, want ErrInvalid", base, err)
		}
	}
	if _, err := gitlab.New(gitlab.Config{}, secret, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no projectPath err = %v, want ErrInvalid", err)
	}
	if _, err := gitlab.New(gitlab.Config{ProjectPath: "g/a"}, connectors.Secret{}, nil); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no token err = %v, want ErrInvalid", err)
	}
}

func TestGitlab_AC5_ConformsToTheScmSuite(t *testing.T) {
	portstest.ScmSuite(t, func() ports.Scm {
		a, _ := newFakeAdapter(t, gitlab.Config{})
		return a
	})
}

func TestGitlab_AC5_BrowseListsReadsBlamesAndDiffs(t *testing.T) {
	a := newCassetteAdapter(t, "browse", gitlab.Config{})

	root, err := a.ListFiles(ctx, "main", "")
	mustNil(t, err, "ListFiles root")
	wantRoot := []common.RepoFile{{Path: "README.md"}, {Path: "assets", IsDir: true}, {Path: "cmd", IsDir: true}, {Path: "docs", IsDir: true}}
	if len(root) != len(wantRoot) {
		t.Fatalf("root = %+v, want %+v (two pages)", root, wantRoot)
	}
	for i, w := range wantRoot {
		if root[i] != w {
			t.Errorf("root[%d] = %+v, want %+v", i, root[i], w)
		}
	}
	sub, err := a.ListFiles(ctx, "main", "cmd/app")
	mustNil(t, err, "ListFiles cmd/app")
	if len(sub) != 2 || sub[0].Path != "cmd/app/main.go" || sub[1].Path != "cmd/app/util.go" {
		t.Errorf("cmd/app = %+v", sub)
	}
	if _, err := a.ListFiles(ctx, "main", "nowhere"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing directory err = %v, want ErrNotFound", err)
	}

	content, err := a.GetFile(ctx, "main", "cmd/app/main.go")
	mustNil(t, err, "GetFile")
	if string(content) != "package main\n\nfunc main() {}\n" {
		t.Errorf("content = %q", content)
	}
	if _, err := a.GetFile(ctx, "main", "no/such.txt"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing file err = %v, want ErrNotFound", err)
	}

	blame, err := a.Blame(ctx, "main", "cmd/app/main.go")
	mustNil(t, err, "Blame")
	wantBlame := []common.BlameLine{
		{Line: 1, Author: "Alice Example", Commit: shaMain},
		{Line: 2, Author: "Alice Example", Commit: shaMain},
		{Line: 3, Author: "Bob Example", Commit: shaFeature},
	}
	if len(blame) != len(wantBlame) {
		t.Fatalf("blame = %+v, want %+v", blame, wantBlame)
	}
	for i, w := range wantBlame {
		if blame[i] != w {
			t.Errorf("blame[%d] = %+v, want %+v", i, blame[i], w)
		}
	}

	diff, err := a.Diff(ctx, "main", branchFeat)
	mustNil(t, err, "Diff")
	wantFiles := []common.ChangedFile{
		{Path: "cmd/app/main.go", Status: "modified"},
		{Path: "cmd/app/login.go", Status: "added"},
		{Path: "docs/guide.md", OldPath: "docs/old.md", Status: "renamed"},
		{Path: "legacy.txt", Status: "deleted"},
	}
	if len(diff.Files) != len(wantFiles) {
		t.Fatalf("diff files = %+v, want %+v", diff.Files, wantFiles)
	}
	for i, w := range wantFiles {
		if diff.Files[i] != w {
			t.Errorf("diff.Files[%d] = %+v, want %+v", i, diff.Files[i], w)
		}
	}
	for _, frag := range []string{
		"diff --git a/cmd/app/main.go b/cmd/app/main.go\n--- a/cmd/app/main.go\n+++ b/cmd/app/main.go\n@@ -1,3 +1,3 @@",
		"diff --git a/cmd/app/login.go b/cmd/app/login.go\nnew file mode 100644\n--- /dev/null\n+++ b/cmd/app/login.go\n",
		"diff --git a/docs/old.md b/docs/guide.md\nrename from docs/old.md\nrename to docs/guide.md\n",
		"diff --git a/legacy.txt b/legacy.txt\ndeleted file mode 100644\n--- a/legacy.txt\n+++ /dev/null\n",
	} {
		if !strings.Contains(diff.Patch, frag) {
			t.Errorf("patch lacks %q:\n%s", frag, diff.Patch)
		}
	}
	if _, err := a.Diff(ctx, "main", "unknown-ref"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown ref err = %v, want ErrNotFound", err)
	}
	if _, err := a.Diff(ctx, "", "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty base err = %v, want ErrInvalid", err)
	}

	hits, err := a.Search(ctx, "needle-in-util")
	mustNil(t, err, "Search")
	if len(hits) != 1 || hits[0].Path != "cmd/app/util.go" {
		t.Errorf("Search = %+v, want util.go once", hits)
	}
}

func TestGitlab_AC5_BrowseRefusesIncompleteArguments(t *testing.T) {
	a, _ := newFakeAdapter(t, gitlab.Config{})
	if _, err := a.GetFile(ctx, "", "README.md"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("GetFile without ref err = %v", err)
	}
	if _, err := a.GetFile(ctx, "main", "/"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("GetFile without path err = %v", err)
	}
	if _, err := a.Blame(ctx, "main", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Blame without path err = %v", err)
	}
	if _, err := a.Search(ctx, "  "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Search without query err = %v", err)
	}
}

func TestGitlab_AC5_SearchWalksALocalCloneUnlessAdvancedSearchIsOn(t *testing.T) {
	root := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(root, rel)
		mustNil(t, os.MkdirAll(filepath.Dir(p), 0o755), "mkdir")
		mustNil(t, os.WriteFile(p, []byte(content), 0o644), "write")
	}
	write("src/a.go", "package a // clone-needle\n")
	write("src/b.go", "package b\n")
	write(".git/config", "clone-needle in git metadata\n")
	write("bin/blob", "clone-needle\x00binary")
	write("big.txt", strings.Repeat("x", 1<<20)+"clone-needle")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	mustNil(t, os.WriteFile(outside, []byte("clone-needle"), 0o644), "write outside")
	if err := os.Symlink(outside, filepath.Join(root, "link.txt")); err != nil {
		t.Fatal(err)
	}

	local, f := newFakeAdapter(t, gitlab.Config{LocalClonePath: root})
	hits, err := local.Search(ctx, "clone-needle")
	mustNil(t, err, "local Search")
	if len(hits) != 1 || hits[0].Path != "src/a.go" || hits[0].Size == 0 {
		t.Errorf("local hits = %+v, want only src/a.go (no .git, binary, oversized or symlinked files)", hits)
	}
	if n := len(f.requests()); n != 0 {
		t.Errorf("local search made %d API calls, want none", n)
	}

	advanced, f2 := newFakeAdapter(t, gitlab.Config{LocalClonePath: root, AdvancedSearch: true})
	if _, err := advanced.Search(ctx, "needle-in-util"); err != nil {
		t.Fatal(err)
	}
	if n := len(f2.requests()); n == 0 {
		t.Errorf("advancedSearch should go to the API")
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := local.Search(canceled, "clone-needle"); err == nil {
		t.Errorf("a canceled context should stop the local search")
	}
}

func TestGitlab_AC5_ListPRsFollowsPagesAndOpenPRIsIdempotent(t *testing.T) {
	a, f := newFakeAdapter(t, gitlab.Config{})
	list, err := a.ListPRs(ctx)
	mustNil(t, err, "ListPRs")
	var ids []string
	for _, p := range list {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "5,6,7" {
		t.Errorf("open merge requests = %v, want 5,6,7 across two pages (the merged !4 is not listed)", ids)
	}

	existing, err := a.OpenPR(ctx, branchFeat, "main", "ignored", "ignored")
	mustNil(t, err, "OpenPR existing")
	if existing.ID != "5" || existing.Title != "FQA-12 Add login" {
		t.Errorf("OpenPR for an open pair = %+v, want !5 untouched", existing)
	}

	mustNil(t, a.CreateBranch(ctx, "qa/FQA-9/pass1", "main"), "CreateBranch")
	mustNil(t, a.CreateBranch(ctx, "qa/FQA-9/pass1", "main"), "CreateBranch again")
	first, err := a.OpenPR(ctx, "qa/FQA-9/pass1", "main", "QA: FQA-9", "body")
	mustNil(t, err, "OpenPR")
	second, err := a.OpenPR(ctx, "qa/FQA-9/pass1", "main", "QA: FQA-9", "body")
	mustNil(t, err, "OpenPR again")
	if first.ID == "" || first.ID != second.ID || first.State != "open" || first.HeadSHA != shaMain {
		t.Errorf("OpenPR = %+v then %+v, want one open merge request on main's head", first, second)
	}
	var posts int
	for _, r := range f.requests() {
		if strings.HasPrefix(r, "POST ") && strings.Contains(r, "/merge_requests") {
			posts++
		}
	}
	if posts != 1 {
		t.Errorf("merge request POSTs = %d, want 1", posts)
	}

	if err := a.CreateBranch(ctx, "qa/x", "no-such-ref"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("CreateBranch from an unknown ref err = %v, want ErrNotFound", err)
	}
	for _, id := range []string{"999", "abc", "0", "-3", "5/notes"} {
		if _, err := a.GetPR(ctx, id); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("GetPR(%q) err = %v, want ErrNotFound", id, err)
		}
	}
	if _, err := a.OpenPR(ctx, "", "main", "t", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("OpenPR without head err = %v, want ErrInvalid", err)
	}
	if err := a.CreateBranch(ctx, "", "main"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("CreateBranch without name err = %v, want ErrInvalid", err)
	}
}

type step struct {
	method string
	status int
	body   string
}

// scriptedGitLab answers a fixed list of steps in order.
type scriptedGitLab struct {
	t     *testing.T
	steps []step
	n     int
}

func repeatStep(n int, st step) []step {
	out := make([]step, n)
	for i := range out {
		out[i] = st
	}
	return out
}

func (s *scriptedGitLab) RoundTrip(req *http.Request) (*http.Response, error) {
	if s.n >= len(s.steps) {
		s.t.Fatalf("unexpected request %s %s", req.Method, req.URL)
	}
	st := s.steps[s.n]
	s.n++
	if req.Method != st.method {
		s.t.Errorf("step %d: method %s, want %s", s.n, req.Method, st.method)
	}
	rec := httptest.NewRecorder()
	rec.WriteHeader(st.status)
	_, _ = rec.WriteString(st.body)
	return rec.Result(), nil
}

func TestGitlab_AC5_OpenPRRecoversFromARaceOnConflict(t *testing.T) {
	mr := `[{"iid":11,"title":"t","source_branch":"b","target_branch":"main","sha":"` + shaMain + `","state":"opened"}]`
	rt := &scriptedGitLab{t: t, steps: []step{
		{http.MethodGet, 200, `[]`},
		{http.MethodPost, 409, `{"message":"Another open merge request already exists"}`},
		{http.MethodGet, 200, mr},
	}}
	a := newAdapter(t, rt, gitlab.Config{})
	pr, err := a.OpenPR(ctx, "b", "main", "t", "")
	mustNil(t, err, "OpenPR")
	if pr.ID != "11" || rt.n != 3 {
		t.Errorf("pr = %+v after %d calls, want the merge request that won the race", pr, rt.n)
	}
}

func TestGitlab_AC5_ErrorsMapToPortSentinelsAndNeverCarryTheToken(t *testing.T) {
	steps := func(status int, body string) *scriptedGitLab {
		return &scriptedGitLab{t: t, steps: repeatStep(4, step{http.MethodGet, status, body})}
	}
	cases := []struct {
		status int
		body   string
		want   error
	}{
		{401, `{"message":"401 Unauthorized"}`, gitlab.ErrAuth},
		{403, `{"message":"403 Forbidden"}`, gitlab.ErrAuth},
		{404, `{"message":"404 Not Found"}`, ports.ErrNotFound},
		{400, `{"error":"ref is invalid"}`, ports.ErrInvalid},
		{409, `{"message":["a","b"]}`, ports.ErrConflict},
	}
	for _, c := range cases {
		a := newAdapter(t, steps(c.status, c.body), gitlab.Config{})
		_, err := a.GetFile(ctx, "main", "x")
		if !errors.Is(err, c.want) {
			t.Errorf("status %d err = %v, want %v", c.status, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), testToken) {
			t.Errorf("error leaks the token: %v", err)
		}
	}
	a := newAdapter(t, steps(500, strings.Repeat("x", 100)), gitlab.Config{})
	if _, err := a.GetFile(ctx, "main", "x"); err == nil || errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a 500 should be a plain error, got %v", err)
	}
}

func TestGitlab_AC5_ProbeReportsProjectAuthAndMissingProject(t *testing.T) {
	a, _ := newFakeAdapter(t, gitlab.Config{})
	p, err := a.Probe(ctx)
	mustNil(t, err, "Probe")
	if !p.OK || p.Detail != "project group/app, default branch main" {
		t.Errorf("Probe = %+v", p)
	}

	for _, c := range []struct {
		status int
		detail string
	}{{401, "authentication failed (http 401)"}, {403, "authentication failed (http 403)"}, {404, "project not found, or the token cannot see it"}} {
		rt := &scriptedGitLab{t: t, steps: []step{{http.MethodGet, c.status, `{"message":"x"}`}}}
		res, err := newAdapter(t, rt, gitlab.Config{}).Probe(ctx)
		if err != nil || res.OK || res.Detail != c.detail {
			t.Errorf("status %d: Probe = %+v, %v; want not OK with %q", c.status, res, err, c.detail)
		}
	}
	rt := &scriptedGitLab{t: t, steps: repeatStep(4, step{http.MethodGet, 502, `oops`})}
	if _, err := newAdapter(t, rt, gitlab.Config{}).Probe(ctx); err == nil {
		t.Errorf("a persistent 502 should be an error")
	}
}

func TestGitlab_AC5_PollEventsIsTheWebhookFallback(t *testing.T) {
	a, _ := newFakeAdapter(t, gitlab.Config{})
	since := time.Date(2026, 10, 6, 8, 0, 0, 0, time.UTC)
	events, next, err := a.PollEvents(ctx, since)
	mustNil(t, err, "PollEvents")
	if len(events) != 3 {
		t.Fatalf("events = %+v, want !5 !6 !7", events)
	}
	first := events[0]
	if first.Kind != "pr_opened" || first.Action != "open" || first.PRID != "5" || first.Ref != branchFeat || first.SHA != shaFeature || first.TicketKey != "FQA-12" || first.Repo != testProject {
		t.Errorf("first event = %+v", first)
	}
	if events[2].TicketKey != "HOS-77" || events[2].PRID != "7" {
		t.Errorf("third event = %+v, want the key from the description", events[2])
	}
	wantNext := time.Date(2026, 10, 6, 12, 0, 0, int(time.Millisecond), time.UTC)
	if !next.Equal(wantNext) {
		t.Errorf("next = %s, want %s", next, wantNext)
	}

	again, next2, err := a.PollEvents(ctx, next)
	mustNil(t, err, "PollEvents again")
	if len(again) != 0 || !next2.Equal(next) {
		t.Errorf("a second poll returned %+v, next %s; want nothing and the same cursor", again, next2)
	}

	mid, _, err := a.PollEvents(ctx, time.Date(2026, 10, 6, 10, 30, 0, 0, time.UTC))
	mustNil(t, err, "PollEvents mid")
	if len(mid) != 2 || mid[0].Kind != "pr_updated" || mid[0].Action != "update" || mid[0].PRID != "6" {
		t.Errorf("events after 10:30 = %+v, want !6 and !7 as updates", mid)
	}
}

func TestGitlab_AC5_RegisteredFactoryBuildsTheAdapterAndProbesThroughTheRegistry(t *testing.T) {
	f := newFakeGitLab("")
	vault := fakes.NewSecretResolver().Set("store:gitlab", testToken).Set("store:hook", webhookSecret)
	store := connectors.NewMemoryStore(
		connectors.Row{ID: "c-gl", ProjectID: "p-1", Kind: "gitlab", Name: "gitlab", SecretRef: "store:gitlab", Enabled: true,
			Config: []byte(`{"baseUrl":"` + testHost + `","projectPath":"group/app"}`)},
		connectors.Row{ID: "c-bad", ProjectID: "p-2", Kind: "gitlab", Name: "gitlab", SecretRef: "store:gitlab", Enabled: true,
			Config: []byte(`{"baseUrl":"` + testHost + `"}`)},
		connectors.Row{ID: "c-notoken", ProjectID: "p-3", Kind: "gitlab", Name: "gitlab", Enabled: true,
			Config: []byte(`{"projectPath":"group/app"}`)},
	)
	reg := connectors.NewRegistry(store, vault,
		connectors.WithClock(clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))),
		connectors.WithHTTPClient(newClient(handlerTransport{f})))
	gitlab.Register(reg, gitlab.WithWebhookSecretRef(vault, "store:hook"))
	if got := strings.Join(reg.Kinds(), ","); got != "gitlab" {
		t.Fatalf("kinds = %s", got)
	}

	res, err := reg.ForProject(ctx, "p-1")
	mustNil(t, err, "ForProject")
	if res.Scm == nil || len(res.Skipped) != 0 {
		t.Fatalf("Resolved = %+v, want a gitlab Scm", res)
	}
	if _, ok := res.Scm.(*gitlab.Adapter); !ok {
		t.Errorf("Scm is %T, want *gitlab.Adapter", res.Scm)
	}
	probe, err := reg.Probe(ctx, "p-1", "c-gl")
	mustNil(t, err, "Probe")
	if !probe.OK {
		t.Errorf("Probe = %+v, want OK", probe)
	}

	bad, err := reg.ForProject(ctx, "p-2")
	mustNil(t, err, "ForProject bad config")
	if bad.Scm != nil || len(bad.Skipped) != 1 || !strings.Contains(bad.Skipped[0].Reason, "projectPath") {
		t.Errorf("a config without projectPath should be skipped by the schema: %+v", bad)
	}
	noTok, err := reg.ForProject(ctx, "p-3")
	mustNil(t, err, "ForProject without a secret")
	if noTok.Scm != nil || len(noTok.Skipped) != 1 {
		t.Errorf("a connector without a token should be skipped: %+v", noTok)
	}
}

func TestGitlab_AC5_SchemaAcceptsTheSearchOptions(t *testing.T) {
	ok := `{"baseUrl":"https://git.corp.example/gitlab","projectPath":"g/a","advancedSearch":true,"localClonePath":"/var/clones/a"}`
	if err := connectors.ValidateConfig("gitlab", []byte(ok)); err != nil {
		t.Errorf("valid config rejected: %v", err)
	}
	for _, bad := range []string{`{"projectPath":"g/a","advancedSearch":"yes"}`, `{"projectPath":"g/a","baseUrl":"ftp://x"}`, `{"projectPath":""}`} {
		if err := connectors.ValidateConfig("gitlab", []byte(bad)); !errors.Is(err, connectors.ErrInvalidConfig) {
			t.Errorf("config %s err = %v, want ErrInvalidConfig", bad, err)
		}
	}
}

func TestGitlab_AC5_ExtractTicketKey(t *testing.T) {
	cases := []struct {
		name  string
		texts []string
		want  string
	}{
		{"branch", []string{"feature/FQA-12-login"}, "FQA-12"},
		{"branch wins over title", []string{"feature/FQA-12-x", "HOS-9 title"}, "FQA-12"},
		{"title when the branch has none", []string{"hotfix/login", "HOS-9: fix login"}, "HOS-9"},
		{"description last", []string{"x", "y", "Closes ABC_D-77."}, "ABC_D-77"},
		{"bare key", []string{"FQA-1"}, "FQA-1"},
		{"bracketed", []string{"[FQA-1] thing"}, "FQA-1"},
		{"underscore prefix", []string{"fix_FQA-3"}, "FQA-3"},
		{"digits in project key", []string{"A2B-5"}, "A2B-5"},
		{"lower case is not a key", []string{"fqa-12 and utf-8"}, ""},
		{"glued to letters", []string{"XFQA-12y", "SHA256-1a"}, ""},
		{"one letter project", []string{"qa/T-1/pass1"}, ""},
		{"no digits", []string{"FQA-"}, ""},
		{"empty", nil, ""},
	}
	for _, c := range cases {
		if got := gitlab.ExtractTicketKey(c.texts...); got != c.want {
			t.Errorf("%s: ExtractTicketKey(%q) = %q, want %q", c.name, c.texts, got, c.want)
		}
	}
}
