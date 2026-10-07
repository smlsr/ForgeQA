package gitlab_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/gitlab"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

var ctx = context.Background()

func TestGitlab_AC1_GetPRAndUpsertCommentFromCassette(t *testing.T) {
	fake := newFakeGitLab(t)
	a, sp := newAdapter(t, "ac1_mr5", fake, projectConfig())
	headSHA := fakeSHA("feature/FQA-12-login")

	pr, err := a.GetPR(ctx, "5")
	if err != nil {
		t.Fatalf("GetPR: %v", err)
	}
	want := common.PullRequest{
		ID: "5", Title: "FQA-12 Add login", Head: "feature/FQA-12-login", Base: "main",
		HeadSHA: headSHA, URL: "https://gitlab.com/acme/app/-/merge_requests/5", State: "open",
	}
	if pr != want {
		t.Errorf("GetPR = %+v\nwant   %+v", pr, want)
	}

	mr, err := a.GetMergeRequest(ctx, "5")
	if err != nil {
		t.Fatalf("GetMergeRequest: %v", err)
	}
	if mr.IID != 5 || mr.Head != "feature/FQA-12-login" || mr.HeadSHA != headSHA {
		t.Errorf("merge request = iid %d head %q sha %q", mr.IID, mr.Head, mr.HeadSHA)
	}
	wantChanges := []common.ChangedFile{
		{Path: "src/login.go", Status: "modified"},
		{Path: "src/form.go", Status: "added"},
		{Path: "docs/readme.md", OldPath: "old/readme.md", Status: "renamed"},
		{Path: "src/legacy.go", Status: "deleted"},
	}
	if len(mr.Changes) != len(wantChanges) {
		t.Fatalf("changes = %+v", mr.Changes)
	}
	for i, c := range wantChanges {
		if mr.Changes[i] != c {
			t.Errorf("change %d = %+v, want %+v", i, mr.Changes[i], c)
		}
	}
	if len(mr.Notes) != 3 || mr.Notes[0].ID != "9001" || !mr.Notes[0].System || mr.Notes[2].Author != "forge-qa-bot" ||
		!strings.Contains(mr.Notes[2].Body, gitlab.MarkerComment("forge-qa:verdict")) {
		t.Errorf("notes = %+v", mr.Notes)
	}

	const marker = "forge-qa:verdict"
	id, err := a.UpsertPRComment(ctx, "5", marker, "QA verdict: PASS")
	if err != nil {
		t.Fatalf("UpsertPRComment: %v", err)
	}
	if id != "9003" {
		t.Errorf("update returned note %q, want the marker note 9003", id)
	}
	puts := sp.find(http.MethodPut, "/merge_requests/5/notes/9003")
	if len(puts) != 1 {
		t.Fatalf("PUT calls = %d, want one update in place", len(puts))
	}
	var sent map[string]string
	if err := json.Unmarshal([]byte(puts[0].Body), &sent); err != nil || sent["body"] != "<!-- forge-qa:verdict -->\nQA verdict: PASS" {
		t.Errorf("PUT body = %q (%v)", puts[0].Body, err)
	}
	if posts := sp.find(http.MethodPost, "/notes"); len(posts) != 0 {
		t.Errorf("the marker note was updated, yet %d notes were added", len(posts))
	}

	id, err = a.UpsertPRComment(ctx, "5", "forge-qa:coverage", "coverage 91%")
	if err != nil || id != "9101" {
		t.Errorf("new marker: id %q err %v, want a new note 9101", id, err)
	}
	if posts := sp.find(http.MethodPost, "/merge_requests/5/notes"); len(posts) != 1 {
		t.Errorf("POST calls = %d, want 1", len(posts))
	}

	for _, id := range []string{"999", "abc", "0"} {
		if _, err := a.GetPR(ctx, id); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("GetPR(%q) err = %v, want ErrNotFound", id, err)
		}
	}
}

func TestGitlab_AC2_SetStatusMapsVerdictToGitlabStates(t *testing.T) {
	fake := newFakeGitLab(t)
	a, sp := newAdapter(t, "ac2_status", fake, projectConfig())
	sha := fakeSHA("feature/FQA-12-login")
	const console = "https://qa.example.test/console/runs/R-7"

	cases := []struct{ in, want string }{
		{"success", "success"}, {"failure", "failed"}, {"error", "canceled"},
		{"pass", "success"}, {"fail", "failed"}, {"risk", "canceled"},
	}
	for _, c := range cases {
		if err := a.SetStatus(ctx, sha, "", c.in, console, "QA verdict "+c.in); err != nil {
			t.Fatalf("SetStatus(%s): %v", c.in, err)
		}
	}
	posts := sp.find(http.MethodPost, "/statuses/"+sha)
	if len(posts) != len(cases) {
		t.Fatalf("status calls = %d, want %d", len(posts), len(cases))
	}
	for i, c := range cases {
		var got map[string]string
		if err := json.Unmarshal([]byte(posts[i].Body), &got); err != nil {
			t.Fatal(err)
		}
		if got["state"] != c.want || got["name"] != "forge-qa" || got["target_url"] != console {
			t.Errorf("%s: sent %v, want state %s, name forge-qa, target_url %s", c.in, got, c.want, console)
		}
	}
	if err := a.SetStatus(ctx, sha, "forge-qa", "pending", "", ""); err != nil {
		t.Fatalf("pending: %v", err)
	}
	if err := a.SetStatus(ctx, sha, "forge-qa", "pending", "", ""); err != nil {
		t.Errorf("repeating the pending state must not fail: %v", err)
	}
	if err := a.SetStatus(ctx, sha, "forge-qa", "bogus", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown state err = %v, want ErrInvalid", err)
	}
	if err := a.SetStatus(ctx, "", "forge-qa", "success", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty sha err = %v, want ErrInvalid", err)
	}
}

func hookRequest(t *testing.T, token, fixture string) *http.Request {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "webhooks", fixture))
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/hooks/gitlab", strings.NewReader(string(body)))
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set(gitlab.TokenHeader, token)
	}
	return r
}

func TestGitlab_AC3_WebhookVerifyRejectsBadTokenAndDecodesMergeRequest(t *testing.T) {
	fake := newFakeGitLab(t)
	a := newLiveAdapter(t, fake, projectConfig(), gitlab.WithWebhookToken(connectors.NewSecret(webhookToken)))

	for _, token := range []string{"", "wrong-token", webhookToken + "x", strings.ToUpper(webhookToken)} {
		_, err := a.WebhookVerify(ctx, hookRequest(t, token, "mr_update.json"))
		if !errors.Is(err, gitlab.ErrBadSignature) {
			t.Errorf("token %q: err = %v, want ErrBadSignature", token, err)
		}
	}

	ev, err := a.ParseWebhook(ctx, hookRequest(t, webhookToken, "mr_update.json"))
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	want := gitlab.Event{
		ScmEvent: common.ScmEvent{
			Kind: "pr_updated", Repo: "acme/app", PRID: "5", Ref: "feature/FQA-12-login",
			SHA: "9f3c1a7e5b2d4c6a8e0f1b3d5c7a9e1f3b5d7c9a", Actor: "jdoe",
		},
		HeadSHA: "9f3c1a7e5b2d4c6a8e0f1b3d5c7a9e1f3b5d7c9a", Branch: "feature/FQA-12-login", TicketKey: "FQA-12", Action: "update",
	}
	if ev != want {
		t.Errorf("event = %+v\nwant    %+v", ev, want)
	}

	port, err := a.WebhookVerify(ctx, hookRequest(t, webhookToken, "mr_update.json"))
	if err != nil || port != want.ScmEvent {
		t.Errorf("WebhookVerify = %+v, %v", port, err)
	}
}

func TestGitlab_AC3_WebhookEventKinds(t *testing.T) {
	fake := newFakeGitLab(t)
	a := newLiveAdapter(t, fake, projectConfig(), gitlab.WithWebhookToken(connectors.NewSecret(webhookToken)))

	cases := []struct {
		fixture string
		want    gitlab.Event
	}{
		{"mr_open.json", gitlab.Event{
			ScmEvent: common.ScmEvent{Kind: "pr_opened", Repo: "acme/app", PRID: "6", Ref: "fix/PAY-77-rounding", SHA: "1111111111111111111111111111111111111111", Actor: "asmith"},
			HeadSHA:  "1111111111111111111111111111111111111111", Branch: "fix/PAY-77-rounding", TicketKey: "PAY-77", Action: "open",
		}},
		{"mr_merge.json", gitlab.Event{
			ScmEvent: common.ScmEvent{Kind: "pr_updated", Repo: "acme/app", PRID: "5", Ref: "feature/login", SHA: "2222222222222222222222222222222222222222", Actor: "jdoe"},
			HeadSHA:  "2222222222222222222222222222222222222222", Branch: "feature/login", TicketKey: "FQA-12", Action: "merge",
		}},
		{"push.json", gitlab.Event{
			ScmEvent: common.ScmEvent{Kind: "push", Repo: "acme/app", Ref: "feature/OPS-9-cache", SHA: "3333333333333333333333333333333333333333", Actor: "jdoe"},
			HeadSHA:  "3333333333333333333333333333333333333333", Branch: "feature/OPS-9-cache", TicketKey: "OPS-9",
		}},
		{"note_command.json", gitlab.Event{
			ScmEvent: common.ScmEvent{Kind: "comment", Repo: "acme/app", PRID: "5", Ref: "feature/FQA-12-login", SHA: "9f3c1a7e5b2d4c6a8e0f1b3d5c7a9e1f3b5d7c9a", Actor: "reviewer"},
			HeadSHA:  "9f3c1a7e5b2d4c6a8e0f1b3d5c7a9e1f3b5d7c9a", Branch: "feature/FQA-12-login", TicketKey: "FQA-12", Command: "run --strategy smoke",
		}},
	}
	for _, c := range cases {
		ev, err := a.ParseWebhook(ctx, hookRequest(t, webhookToken, c.fixture))
		if err != nil {
			t.Errorf("%s: %v", c.fixture, err)
			continue
		}
		if ev != c.want {
			t.Errorf("%s:\n got %+v\nwant %+v", c.fixture, ev, c.want)
		}
	}

	for _, f := range []string{"mr_close.json", "note_plain.json", "note_issue.json", "push_tag.json"} {
		if _, err := a.WebhookVerify(ctx, hookRequest(t, webhookToken, f)); !errors.Is(err, gitlab.ErrUnsupportedEvent) {
			t.Errorf("%s: err = %v, want ErrUnsupportedEvent", f, err)
		}
	}

	bad := httptest.NewRequest(http.MethodPost, "/hooks/gitlab", strings.NewReader("{not json"))
	bad.Header.Set(gitlab.TokenHeader, webhookToken)
	if _, err := a.WebhookVerify(ctx, bad); !errors.Is(err, ports.ErrInvalid) || errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("malformed body err = %v, want ErrInvalid", err)
	}
}

func TestGitlab_AC3_NoConfiguredTokenRejectsEverything(t *testing.T) {
	fake := newFakeGitLab(t)
	a := newLiveAdapter(t, fake, projectConfig())
	for _, token := range []string{"", "anything"} {
		if _, err := a.WebhookVerify(ctx, hookRequest(t, token, "mr_update.json")); !errors.Is(err, gitlab.ErrBadSignature) {
			t.Errorf("token %q: err = %v, want ErrBadSignature", token, err)
		}
	}
}

func TestGitlab_AC3_TicketKeyExtraction(t *testing.T) {
	cases := []struct {
		texts []string
		want  string
	}{
		{[]string{"feature/FQA-12-login"}, "FQA-12"},
		{[]string{"main", "Fix PAY-77: rounding", "FQA-1"}, "PAY-77"},
		{[]string{"", "no key here", "Closes OPS_X-9."}, "OPS_X-9"},
		{[]string{"release/utf-8", "lowercase abc-12"}, ""},
		{[]string{"A-1"}, ""},
		{[]string{"FQA-12-FQA-13"}, "FQA-12"},
		{nil, ""},
	}
	for _, c := range cases {
		if got := gitlab.ExtractTicketKey(c.texts...); got != c.want {
			t.Errorf("ExtractTicketKey(%q) = %q, want %q", c.texts, got, c.want)
		}
	}
}

func TestGitlab_AC4_SelfManagedPathPrefixURLsMatchGolden(t *testing.T) {
	st := &stubTransport{reply: func(r *http.Request) (int, string) {
		switch p := r.URL.Path; {
		case r.Method != http.MethodGet:
			return http.StatusCreated, `{"id":1,"iid":1}`
		case strings.HasSuffix(p, "/raw"):
			return http.StatusOK, "x"
		case strings.HasSuffix(p, "/compare"):
			return http.StatusOK, `{"diffs":[]}`
		case strings.HasSuffix(p, "/merge_requests/5"), strings.HasSuffix(p, "/projects/group/sub/app"):
			return http.StatusOK, `{"iid":5}`
		default:
			return http.StatusOK, `[]`
		}
	}}
	hc := connectors.NewHTTPClient(connectors.HTTPOptions{Transport: st, RatePerSecond: -1, MaxAttempts: 1})
	cfg := gitlab.Config{BaseURL: "https://git.corp.test/gitlab/", ProjectPath: "group/sub/app", AdvancedSearch: true}
	a, err := gitlab.New(cfg, connectors.NewSecret(fakeToken), hc)
	if err != nil {
		t.Fatal(err)
	}
	sha := fakeSHA("x")
	steps := []struct {
		name string
		run  func() error
	}{
		{"ListFiles", func() error { _, err := a.ListFiles(ctx, "main", "src"); return err }},
		{"GetFile", func() error { _, err := a.GetFile(ctx, "main", "src/my file.go"); return err }},
		{"Blame", func() error { _, err := a.Blame(ctx, "main", "src/main.go"); return err }},
		{"Diff", func() error { _, err := a.Diff(ctx, "main", "feature/x"); return err }},
		{"ListPRs", func() error { _, err := a.ListPRs(ctx); return err }},
		{"GetPR", func() error { _, err := a.GetPR(ctx, "5"); return err }},
		{"GetMergeRequest", func() error { _, err := a.GetMergeRequest(ctx, "5"); return err }},
		{"UpsertPRComment", func() error { _, err := a.UpsertPRComment(ctx, "5", "m", "b"); return err }},
		{"SetStatus", func() error { return a.SetStatus(ctx, sha, "", "success", "", "") }},
		{"CreateBranch", func() error { return a.CreateBranch(ctx, "qa/T-1", "main") }},
		{"OpenPR", func() error { _, err := a.OpenPR(ctx, "qa/T-1", "main", "t", "b"); return err }},
		{"Search", func() error { _, err := a.Search(ctx, "needle"); return err }},
		{"Probe", func() error { _, err := a.Probe(ctx); return err }},
		{"Poll", func() error { _, err := a.NewPoller().Poll(ctx); return err }},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			t.Fatalf("%s: %v", s.name, err)
		}
	}

	var lines []string
	for _, c := range st.calls {
		if !strings.HasPrefix(c.URL, "https://git.corp.test/gitlab/api/v4/projects/group%2Fsub%2Fapp") {
			t.Errorf("URL outside the instance prefix or API v4: %s", c.URL)
		}
		if rest := strings.TrimPrefix(c.URL, "https://"); strings.Contains(rest, "//") {
			t.Errorf("double slash in %s", c.URL)
		}
		if c.Header.Get("PRIVATE-TOKEN") != fakeToken {
			t.Errorf("%s %s: PRIVATE-TOKEN header missing", c.Method, c.URL)
		}
		if strings.Contains(c.URL, fakeToken) {
			t.Errorf("token in URL %s", c.URL)
		}
		lines = append(lines, c.Method+" "+c.URL)
	}
	got := strings.Join(lines, "\n") + "\n"
	golden := filepath.Join("testdata", "urls.golden")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("URLs differ from %s (UPDATE_GOLDEN=1 rewrites it)\n--- got\n%s--- want\n%s", golden, got, want)
	}
}

func TestGitlab_AC4_DefaultsToGitlabComAndRejectsBadBaseURL(t *testing.T) {
	st := &stubTransport{reply: func(*http.Request) (int, string) { return http.StatusOK, `{"path_with_namespace":"acme/app"}` }}
	hc := connectors.NewHTTPClient(connectors.HTTPOptions{Transport: st, RatePerSecond: -1, MaxAttempts: 1})
	a, err := gitlab.New(projectConfig(), connectors.NewSecret(fakeToken), hc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Probe(ctx); err != nil {
		t.Fatal(err)
	}
	if got := st.calls[0].URL; got != "https://gitlab.com/api/v4/projects/acme%2Fapp" {
		t.Errorf("default URL = %s", got)
	}
	for _, bad := range []string{"ftp://x.test", "git.corp.test", "https://"} {
		if _, err := gitlab.New(gitlab.Config{BaseURL: bad, ProjectPath: "a/b"}, connectors.NewSecret(fakeToken), hc); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("baseUrl %q: err = %v, want ErrInvalid", bad, err)
		}
	}
	if _, err := gitlab.New(gitlab.Config{}, connectors.NewSecret(fakeToken), hc); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("missing projectPath: %v", err)
	}
	if _, err := gitlab.New(projectConfig(), connectors.Secret{}, hc); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("missing token: %v", err)
	}
}

func TestGitlab_AC5_BrowseFromCassette(t *testing.T) {
	fake := newFakeGitLab(t)
	a, _ := newAdapter(t, "browse", fake, projectConfig())

	root, err := a.ListFiles(ctx, "main", "")
	if err != nil {
		t.Fatal(err)
	}
	var dirs []string
	for _, f := range root {
		if f.IsDir {
			dirs = append(dirs, f.Path)
		}
	}
	if len(root) != 3 || strings.Join(dirs, ",") != "gen,src" {
		t.Errorf("root = %+v", root)
	}
	gen, err := a.ListFiles(ctx, "main", "gen")
	if err != nil || len(gen) != 105 {
		t.Errorf("gen listing: %d entries, err %v; want 105 across two pages", len(gen), err)
	}

	b, err := a.GetFile(ctx, "main", "src/main.go")
	if err != nil || string(b) != "package main\n\nfunc main() {}\n" {
		t.Errorf("GetFile = %q, %v", b, err)
	}
	if _, err := a.GetFile(ctx, "main", "src/missing.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing file err = %v, want ErrNotFound", err)
	}
	if _, err := a.GetFile(ctx, "no-such-branch", "src/main.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing ref err = %v, want ErrNotFound", err)
	}

	blame, err := a.Blame(ctx, "main", "src/main.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(blame) != 3 || blame[0] != (common.BlameLine{Line: 1, Author: "Ada Lovelace", Commit: fakeSHA("c1")}) ||
		blame[2] != (common.BlameLine{Line: 3, Author: "Grace Hopper", Commit: fakeSHA("c2")}) {
		t.Errorf("blame = %+v", blame)
	}

	d, err := a.Diff(ctx, "main", "feature/FQA-12-login")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Files) != 4 || d.Files[2].OldPath != "old/readme.md" {
		t.Errorf("files = %+v", d.Files)
	}
	for _, frag := range []string{
		"diff --git a/src/login.go b/src/login.go\n--- a/src/login.go\n+++ b/src/login.go\n@@ -1,2 +1,3 @@",
		"--- /dev/null\n+++ b/src/form.go\n",
		"diff --git a/old/readme.md b/docs/readme.md\n",
		"--- a/src/legacy.go\n+++ /dev/null\n",
	} {
		if !strings.Contains(d.Patch, frag) {
			t.Errorf("patch lacks %q:\n%s", frag, d.Patch)
		}
	}
}

func TestGitlab_AC5_BranchAndMergeRequestFlow(t *testing.T) {
	fake := newFakeGitLab(t)
	a, _ := newAdapter(t, "mr_flow", fake, projectConfig())

	for i := 0; i < 2; i++ {
		if err := a.CreateBranch(ctx, "qa/FQA-12/pass1", "main"); err != nil {
			t.Fatalf("CreateBranch #%d: %v", i+1, err)
		}
	}
	if err := a.CreateBranch(ctx, "qa/x", "no-such-ref"); err == nil {
		t.Error("CreateBranch from an unknown ref succeeded")
	}
	first, err := a.OpenPR(ctx, "qa/FQA-12/pass1", "main", "QA: FQA-12", "evidence")
	if err != nil {
		t.Fatalf("OpenPR: %v", err)
	}
	second, err := a.OpenPR(ctx, "qa/FQA-12/pass1", "main", "QA: FQA-12", "evidence")
	if err != nil || second.ID != first.ID {
		t.Errorf("second OpenPR = %+v, %v; want the open one %s", second, err, first.ID)
	}
	if first.ID != "6" || first.Head != "qa/FQA-12/pass1" || first.Base != "main" || first.State != "open" {
		t.Errorf("OpenPR = %+v", first)
	}
	list, err := a.ListPRs(ctx)
	if err != nil || len(list) != 2 {
		t.Errorf("ListPRs = %+v, %v; want MR 5 and the new one", list, err)
	}
}

func TestGitlab_AC5_AdvancedSearchFromCassette(t *testing.T) {
	fake := newFakeGitLab(t)
	cfg := projectConfig()
	cfg.AdvancedSearch = true
	a, sp := newAdapter(t, "search", fake, cfg)
	files, err := a.Search(ctx, "needle")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Path != "src/util.go" {
		t.Errorf("Search = %+v", files)
	}
	if got := sp.find(http.MethodGet, "scope=blobs&search=needle"); len(got) != 1 {
		t.Errorf("search calls = %d", len(got))
	}
	if _, err := a.Search(ctx, " "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("blank query err = %v", err)
	}
}

func TestGitlab_AC5_CloneSearchUsesRipgrep(t *testing.T) {
	dir := t.TempDir()
	var gotDir, gotName string
	var gotArgs []string
	run := func(_ context.Context, d, name string, args ...string) ([]byte, error) {
		gotDir, gotName, gotArgs = d, name, args
		return []byte("./src/b.go\x00./a.txt\x00"), nil
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("12345"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := newFakeGitLab(t)
	a := newLiveAdapter(t, fake, gitlab.Config{ProjectPath: fakeProject, CloneDir: dir}, gitlab.WithRunner(run))
	files, err := a.Search(ctx, "-needle")
	if err != nil {
		t.Fatal(err)
	}
	if gotDir != dir || gotName != "rg" || !containsSeq(gotArgs, "-e", "-needle") || gotArgs[len(gotArgs)-2] != "--" {
		t.Errorf("rg call = %s %s %q", gotDir, gotName, gotArgs)
	}
	if len(files) != 2 || files[0] != (common.RepoFile{Path: "a.txt", Size: 5}) || files[1].Path != "src/b.go" {
		t.Errorf("files = %+v", files)
	}

	failing := newLiveAdapter(t, fake, gitlab.Config{ProjectPath: fakeProject, CloneDir: dir},
		gitlab.WithRunner(func(context.Context, string, string, ...string) ([]byte, error) {
			return nil, errors.New("exec: rg: not found")
		}))
	if _, err := failing.Search(ctx, "x"); err == nil || !strings.Contains(err.Error(), "ripgrep") {
		t.Errorf("runner failure err = %v", err)
	}
	none := newLiveAdapter(t, fake, projectConfig())
	if _, err := none.Search(ctx, "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no cloneDir and no advancedSearch: err = %v, want ErrInvalid", err)
	}
}

func containsSeq(args []string, a, b string) bool {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == a && args[i+1] == b {
			return true
		}
	}
	return false
}

func TestGitlab_AC5_CloneSearchWithRealRipgrep(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep is not installed")
	}
	dir := t.TempDir()
	for p, c := range map[string]string{"src/a.go": "needle here\n", "src/b.go": "nothing\n", ".git/config": "needle\n", "c.txt": "a needle\n"} {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fake := newFakeGitLab(t)
	a := newLiveAdapter(t, fake, gitlab.Config{ProjectPath: fakeProject, CloneDir: dir})
	files, err := a.Search(ctx, "needle")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Path != "c.txt" || files[1].Path != "src/a.go" {
		t.Errorf("files = %+v", files)
	}
	none, err := a.Search(ctx, "absent-term")
	if err != nil || len(none) != 0 {
		t.Errorf("no match = %+v, %v", none, err)
	}
}

func TestGitlab_AC5_PollerReportsOpenedAndUpdated(t *testing.T) {
	fake := newFakeGitLab(t)
	a, _ := newAdapter(t, "poll", fake, projectConfig())
	p := a.NewPoller()

	evs, err := p.Poll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	head := fakeSHA("feature/FQA-12-login")
	want := gitlab.Event{
		ScmEvent: common.ScmEvent{Kind: "pr_opened", Repo: fakeProject, PRID: "5", Ref: "feature/FQA-12-login", SHA: head},
		HeadSHA:  head, Branch: "feature/FQA-12-login", TicketKey: "FQA-12",
	}
	if len(evs) != 1 || evs[0] != want {
		t.Fatalf("first poll = %+v, want %+v", evs, want)
	}
	if evs, err = p.Poll(ctx); err != nil || len(evs) != 0 {
		t.Fatalf("unchanged poll = %+v, %v", evs, err)
	}
	fake.moveHead(5, "push-2")
	evs, err = p.Poll(ctx)
	if err != nil || len(evs) != 1 || evs[0].Kind != "pr_updated" || evs[0].HeadSHA != fakeSHA("push-2") || evs[0].PRID != "5" {
		t.Fatalf("after a push: %+v, %v", evs, err)
	}
}

func TestGitlab_AC5_ProbeAndErrorMapping(t *testing.T) {
	fake := newFakeGitLab(t)
	a, _ := newAdapter(t, "probe", fake, projectConfig())
	p, err := a.Probe(ctx)
	if err != nil || !p.OK || !strings.Contains(p.Detail, fakeProject) {
		t.Errorf("Probe = %+v, %v", p, err)
	}

	missing, err := gitlab.New(gitlab.Config{ProjectPath: "acme/other"}, connectors.NewSecret(fakeToken),
		connectors.NewHTTPClient(connectors.HTTPOptions{Transport: toFake{fake.srv.URL}, RatePerSecond: -1, MaxAttempts: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := missing.Probe(ctx); err != nil || p.OK || !strings.Contains(p.Detail, "not found") {
		t.Errorf("unknown project probe = %+v, %v", p, err)
	}

	const wrong = "glpat-wrong-wrong-wrong-0"
	bad, err := gitlab.New(projectConfig(), connectors.NewSecret(wrong),
		connectors.NewHTTPClient(connectors.HTTPOptions{Transport: toFake{fake.srv.URL}, RatePerSecond: -1, MaxAttempts: 1}))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := bad.Probe(ctx); err != nil || p.OK || !strings.Contains(p.Detail, "token rejected") {
		t.Errorf("bad token probe = %+v, %v", p, err)
	}
	_, err = bad.GetFile(ctx, "main", "README.md")
	if !errors.Is(err, gitlab.ErrUnauthorized) {
		t.Errorf("err = %v, want ErrUnauthorized", err)
	}
	if err != nil && strings.Contains(err.Error(), wrong) {
		t.Errorf("error leaks the token: %v", err)
	}
}

func TestGitlab_AC5_APIErrorCarriesRedactedMessage(t *testing.T) {
	st := &stubTransport{reply: func(*http.Request) (int, string) {
		return http.StatusUnprocessableEntity, `{"message":{"base":["bad request bearer abc.def.ghi"]}}`
	}}
	hc := connectors.NewHTTPClient(connectors.HTTPOptions{Transport: st, RatePerSecond: -1, MaxAttempts: 1})
	a, err := gitlab.New(projectConfig(), connectors.NewSecret(fakeToken), hc)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.OpenPR(ctx, "h", "b", "t", "")
	var ae *gitlab.APIError
	if !errors.As(err, &ae) || ae.Status != http.StatusUnprocessableEntity || ae.Path == "" {
		t.Fatalf("err = %v, want APIError 422", err)
	}
	if strings.Contains(err.Error(), "abc.def.ghi") {
		t.Errorf("error leaks a bearer value: %v", err)
	}
}

func TestGitlab_AC5_RegistrationBuildsTheAdapterForTheRegistry(t *testing.T) {
	fake := newFakeGitLab(t)
	secrets := fakes.NewSecretResolver().Set("env:GITLAB_PAT", fakeToken).Set("env:GITLAB_HOOK", webhookToken)
	cfg, _ := json.Marshal(map[string]any{"baseUrl": fake.srv.URL, "projectPath": fakeProject, "webhookSecretRef": "env:GITLAB_HOOK"})
	store := connectors.NewMemoryStore(
		connectors.Row{ID: "c1", ProjectID: "p1", Kind: "gitlab", Name: "gl", SecretRef: "env:GITLAB_PAT", Config: cfg, Enabled: true},
		connectors.Row{ID: "c2", ProjectID: "p2", Kind: "gitlab", Name: "gl", SecretRef: "env:GITLAB_PAT", Config: []byte(`{"baseUrl":"https://x.test"}`), Enabled: true},
	)
	reg := connectors.NewRegistry(store, secrets, connectors.WithHTTPClient(connectors.NewHTTPClient(connectors.HTTPOptions{RatePerSecond: -1, MaxAttempts: 1})))
	reg.Register(gitlab.Registration(secrets))

	res, err := reg.ForProject(ctx, "p1")
	if err != nil || res.Scm == nil || len(res.Skipped) != 0 {
		t.Fatalf("ForProject = %+v, %v", res, err)
	}
	if _, err := res.Scm.GetPR(ctx, "5"); err != nil {
		t.Errorf("GetPR through the registry: %v", err)
	}
	if _, err := res.Scm.WebhookVerify(ctx, hookRequest(t, webhookToken, "mr_update.json")); err != nil {
		t.Errorf("webhook token from webhookSecretRef: %v", err)
	}
	probe, err := reg.Probe(ctx, "p1", "c1")
	if err != nil || !probe.OK {
		t.Errorf("registry Probe = %+v, %v", probe, err)
	}

	res, err = reg.ForProject(ctx, "p2")
	if err != nil || res.Scm != nil || len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0].Reason, "projectPath") {
		t.Errorf("config without projectPath: %+v, %v", res, err)
	}

	broken := connectors.NewMemoryStore(connectors.Row{ID: "c3", ProjectID: "p3", Kind: "gitlab", SecretRef: "env:GITLAB_PAT", Config: cfg, Enabled: true})
	reg2 := connectors.NewRegistry(broken, fakes.NewSecretResolver().Set("env:GITLAB_PAT", fakeToken))
	reg2.Register(gitlab.Registration(nil))
	res, err = reg2.ForProject(ctx, "p3")
	if err != nil || res.Scm == nil {
		t.Fatalf("an unresolved webhook secret must not drop the connector: %+v, %v", res, err)
	}
	if _, err := res.Scm.WebhookVerify(ctx, hookRequest(t, webhookToken, "mr_update.json")); !errors.Is(err, gitlab.ErrBadSignature) {
		t.Errorf("webhook without a token err = %v, want ErrBadSignature", err)
	}
}

func TestGitlab_AC5_ConfigSchema(t *testing.T) {
	ok := []string{
		`{"projectPath":"acme/app"}`,
		`{"projectPath":"acme/team/app","baseUrl":"https://git.corp.test/gitlab","advancedSearch":true,"cloneDir":"/srv/clone","webhookSecretRef":"env:H"}`,
		`{"projectPath":"1234"}`,
	}
	for _, c := range ok {
		if err := connectors.ValidateConfig("gitlab", []byte(c)); err != nil {
			t.Errorf("%s: %v", c, err)
		}
	}
	bad := []string{`{}`, `{"projectPath":"app"}`, `{"projectPath":"/acme/app"}`, `{"projectPath":"a/b","baseUrl":"ssh://x"}`, `{"projectPath":"a/b","advancedSearch":"yes"}`}
	for _, c := range bad {
		if err := connectors.ValidateConfig("gitlab", []byte(c)); !errors.Is(err, connectors.ErrInvalidConfig) {
			t.Errorf("%s: err = %v, want ErrInvalidConfig", c, err)
		}
	}
}

func TestGitlab_AC5_PassesTheScmSuite(t *testing.T) {
	portstest.ScmSuite(t, func() ports.Scm { return newLiveAdapter(t, newFakeGitLab(t), projectConfig()) })
}
