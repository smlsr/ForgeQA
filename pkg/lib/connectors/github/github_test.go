package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/github"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestGitHub_AC1_InstallationTokenMintedOnceAndReusedUntilFiveMinutesBeforeExpiry(t *testing.T) {
	r := newRig(t)
	a := r.app()

	for i := 0; i < 3; i++ {
		if _, err := a.GetPR(r.ctx, "999"); !errors.Is(err, ports.ErrNotFound) {
			t.Fatalf("GetPR: %v, want ErrNotFound (any API call will do)", err)
		}
	}
	if got := r.fake.mintCount(); got != 1 {
		t.Fatalf("mints after 3 calls = %d, want 1", got)
	}

	// A second adapter built for the same connector, as the registry does for
	// every request, reuses the cached token.
	if _, err := r.app().ListPRs(r.ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.fake.mintCount(); got != 1 {
		t.Fatalf("mints after a second adapter = %d, want 1", got)
	}

	// The token lives one hour: still reused 54 minutes in, replaced 56 minutes in.
	r.clock.Advance(54 * time.Minute)
	if _, err := a.ListPRs(r.ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.fake.mintCount(); got != 1 {
		t.Errorf("mints at +54m = %d, want 1 (more than 5 minutes left)", got)
	}
	r.clock.Advance(2 * time.Minute)
	if _, err := a.ListPRs(r.ctx); err != nil {
		t.Fatal(err)
	}
	if got := r.fake.mintCount(); got != 2 {
		t.Errorf("mints at +56m = %d, want 2 (inside the 5 minute margin)", got)
	}

	if strings.Contains(r.logText(), "inst-token-") {
		t.Error("log leaks an installation token")
	}
}

func TestGitHub_AC1_RevokedInstallationTokenIsReplacedOnce(t *testing.T) {
	r := newRig(t)
	a := r.app()
	if _, err := a.ListPRs(r.ctx); err != nil {
		t.Fatal(err)
	}
	r.fake.mu.Lock()
	r.fake.revokeNext = true
	r.fake.mu.Unlock()
	if _, err := a.ListPRs(r.ctx); err != nil {
		t.Fatalf("a 401 should mint a fresh token and retry: %v", err)
	}
	if got := r.fake.mintCount(); got != 2 {
		t.Errorf("mints = %d, want 2", got)
	}
}

func TestGitHub_AC1_PKCS8KeyAndEscapedNewlinesAreAccepted(t *testing.T) {
	r := newRig(t)
	cfg := r.config(func(c *github.Config) { c.Auth = github.AuthApp; c.AppID = testApp; c.InstallationID = testInst })
	a := r.adapter(cfg, pkcs8PEM(t, testKey(t)))
	if _, err := a.ListPRs(r.ctx); err != nil {
		t.Fatalf("pkcs8: %v", err)
	}
	b := r.adapter(cfg, strings.ReplaceAll(pkcs1PEM(testKey(t)), "\n", `\n`))
	if _, err := b.ListPRs(r.ctx); err != nil {
		t.Fatalf("escaped newlines: %v", err)
	}
	bad := r.adapter(cfg, "not a key")
	if _, err := bad.ListPRs(r.ctx); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("garbage key err = %v, want ErrInvalid", err)
	}
}

func TestGitHub_AC1_PATIsSentAsBearerAndNeverMints(t *testing.T) {
	r := newRig(t)
	if _, err := r.pat().ListPRs(r.ctx); err != nil {
		t.Fatal(err)
	}
	if r.fake.mintCount() != 0 || r.fake.count("POST /app/") != 0 {
		t.Error("a PAT connector must not call the installation token API")
	}
	if got := r.fake.authSeen[0]; got != "Bearer "+testPAT {
		t.Errorf("Authorization = %q", got)
	}
	if strings.Contains(r.logText(), testPAT) {
		t.Error("log leaks the PAT")
	}
}

func TestGitHub_AC2_RiskVerdictCreatesNeutralCheckRunAndSecondCallUpdatesIt(t *testing.T) {
	r := newRig(t)
	a := r.app()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	summary := "## forge-qa\n\nverdict **RISK**: AC-2 has no proof yet"

	if err := a.SetStatus(r.ctx, sha, "forge-qa", "risk", "https://qa.example/runs/1", summary); err != nil {
		t.Fatal(err)
	}
	runs := r.fake.checkRuns()
	if len(runs) != 1 {
		t.Fatalf("check runs = %d, want 1", len(runs))
	}
	c := runs[0]
	if c.Name != "forge-qa" || c.SHA != sha || c.Status != "completed" || c.Conclusion != "neutral" {
		t.Errorf("check run = %+v, want forge-qa on %s, completed, neutral", c, sha)
	}
	if c.Summary != summary || c.DetailsURL != "https://qa.example/runs/1" {
		t.Errorf("summary %q details %q", c.Summary, c.DetailsURL)
	}
	first := c.ID

	if err := a.SetStatus(r.ctx, sha, "forge-qa", "success", "https://qa.example/runs/1", "all good"); err != nil {
		t.Fatal(err)
	}
	runs = r.fake.checkRuns()
	if len(runs) != 1 || runs[0].ID != first {
		t.Fatalf("second call produced %d runs, first id %d, now %+v: want the same check run updated", len(runs), first, runs)
	}
	if runs[0].Conclusion != "success" || runs[0].Summary != "all good" {
		t.Errorf("updated run = %+v", runs[0])
	}
	if r.fake.count("POST /repos/acme/shop/check-runs") != 1 || r.fake.count("PATCH /repos/acme/shop/check-runs/") != 1 {
		t.Errorf("requests: want one create and one update, got %v", r.fake.requests)
	}
}

func TestGitHub_AC2_StatesMapToCheckConclusions(t *testing.T) {
	r := newRig(t)
	a := r.app()
	want := map[string][2]string{
		"pending": {"in_progress", ""},
		"success": {"completed", "success"},
		"failure": {"completed", "failure"},
		"error":   {"completed", "failure"},
		"risk":    {"completed", "neutral"},
		"neutral": {"completed", "neutral"},
	}
	i := 0
	for state, w := range want {
		i++
		sha := strings.Repeat(string(rune('a'+i)), 40)
		if err := a.SetStatus(r.ctx, sha, "", state, "", "d"); err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		var got *fakeCheck
		for _, c := range r.fake.checkRuns() {
			if c.SHA == sha {
				c := c
				got = &c
			}
		}
		if got == nil || got.Status != w[0] || got.Conclusion != w[1] || got.Name != "forge-qa" {
			t.Errorf("%s -> %+v, want status %s conclusion %q named forge-qa", state, got, w[0], w[1])
		}
	}
	if err := a.SetStatus(r.ctx, "abc", "forge-qa", "bogus", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown state err = %v", err)
	}
	if err := a.SetStatus(r.ctx, "", "forge-qa", "success", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty sha err = %v", err)
	}
}

func TestGitHub_AC3_BadSignatureIsErrBadSignatureAndRetestCommentIsACommandEvent(t *testing.T) {
	r := newRig(t)
	a := r.pat()

	req := delivery(t, "issue_comment", commentPayload(42, "ana", "/forge-qa retest", true), "some-other-secret")
	if _, err := a.WebhookVerify(r.ctx, req); !errors.Is(err, github.ErrBadSignature) {
		t.Fatalf("wrong signature: err = %v, want ErrBadSignature", err)
	}
	for name, header := range map[string]string{"missing": "", "no prefix": "abcdef", "not hex": "sha256=zz", "short": "sha256=00"} {
		req := delivery(t, "issue_comment", commentPayload(42, "ana", "/forge-qa retest", true), webhookKey)
		req.Header.Set("X-Hub-Signature-256", header)
		if _, err := a.WebhookVerify(r.ctx, req); !errors.Is(err, github.ErrBadSignature) {
			t.Errorf("%s signature: err = %v, want ErrBadSignature", name, err)
		}
	}

	req = delivery(t, "issue_comment", commentPayload(42, "ana", "/forge-qa retest", true), webhookKey)
	ev, err := a.Verify(r.ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != "command" || ev.Command != "retest" || ev.PRID != "42" || ev.Actor != "ana" || ev.Repo != "acme/shop" {
		t.Errorf("event = %+v, want command retest on PR 42 by ana", ev)
	}
	if len(ev.Args) != 0 {
		t.Errorf("args = %v, want none", ev.Args)
	}

	port, err := a.WebhookVerify(r.ctx, delivery(t, "issue_comment", commentPayload(42, "ana", `/forge-qa fix "make it faster"`, true), webhookKey))
	if err != nil {
		t.Fatal(err)
	}
	if port.Kind != "command" || port.PRID != "42" || port.Ref != `fix "make it faster"` {
		t.Errorf("port event = %+v", port)
	}
}

func TestGitHub_AC3_WebhookWithoutASecretIsRefused(t *testing.T) {
	r := newRig(t)
	a, err := github.New(r.config(nil), github.Options{HTTP: r.http, Secret: connectors.NewSecret(testPAT)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Verify(r.ctx, delivery(t, "push", map[string]any{}, webhookKey))
	if !errors.Is(err, github.ErrNoWebhookSecret) {
		t.Errorf("err = %v, want ErrNoWebhookSecret", err)
	}
}

func TestGitHub_AC3_DeliveriesDecodeToEvents(t *testing.T) {
	r := newRig(t)
	a := r.pat()
	repo := map[string]string{"full_name": "acme/shop"}
	sender := map[string]string{"login": "ana"}
	pr := func(action string) map[string]any {
		return map[string]any{"action": action, "repository": repo, "sender": sender,
			"pull_request": map[string]any{"number": 7, "head": map[string]string{"ref": "feature/FQA-7-x", "sha": "deadbeef"}, "base": map[string]string{"ref": "main"}}}
	}
	cases := []struct {
		name    string
		event   string
		payload any
		want    common.ScmEvent
		ignored bool
	}{
		{"opened", "pull_request", pr("opened"), common.ScmEvent{Kind: "pr_opened", Repo: "acme/shop", PRID: "7", Ref: "feature/FQA-7-x", SHA: "deadbeef", Actor: "ana"}, false},
		{"reopened", "pull_request", pr("reopened"), common.ScmEvent{Kind: "pr_opened", Repo: "acme/shop", PRID: "7", Ref: "feature/FQA-7-x", SHA: "deadbeef", Actor: "ana"}, false},
		{"synchronize", "pull_request", pr("synchronize"), common.ScmEvent{Kind: "pr_updated", Repo: "acme/shop", PRID: "7", Ref: "feature/FQA-7-x", SHA: "deadbeef", Actor: "ana"}, false},
		{"closed", "pull_request", pr("closed"), common.ScmEvent{Kind: "pr_closed", Repo: "acme/shop", PRID: "7", Ref: "feature/FQA-7-x", SHA: "deadbeef", Actor: "ana"}, false},
		{"labeled", "pull_request", pr("labeled"), common.ScmEvent{}, true},
		{"push", "push", map[string]any{"ref": "refs/heads/main", "after": "cafe01", "repository": repo, "sender": sender}, common.ScmEvent{Kind: "push", Repo: "acme/shop", Ref: "refs/heads/main", SHA: "cafe01", Actor: "ana"}, false},
		{"branch deleted", "push", map[string]any{"ref": "refs/heads/x", "deleted": true, "repository": repo}, common.ScmEvent{}, true},
		{"plain comment", "issue_comment", commentPayload(7, "ana", "looks good", true), common.ScmEvent{Kind: "comment", Repo: "acme/shop", PRID: "7", Actor: "ana"}, false},
		{"comment on an issue", "issue_comment", commentPayload(7, "ana", "/forge-qa retest", false), common.ScmEvent{}, true},
		{"ping", "ping", map[string]any{"zen": "hi"}, common.ScmEvent{}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := a.WebhookVerify(r.ctx, delivery(t, c.event, c.payload, webhookKey))
			if c.ignored {
				if !errors.Is(err, github.ErrEventIgnored) {
					t.Fatalf("err = %v, want ErrEventIgnored", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("event = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestGitHub_AC3_CommandParsing(t *testing.T) {
	cases := []struct {
		body string
		cmd  string
		args []string
		ok   bool
	}{
		{"/forge-qa retest", "retest", nil, true},
		{"  \n/forge-qa  RETEST  \nthanks", "retest", nil, true},
		{`/forge-qa accept-risk AC-2 "known flaky, ticket FQA-9"`, "accept-risk", []string{"AC-2", "known flaky, ticket FQA-9"}, true},
		{`/forge-qa answer 1 "yes"`, "answer", []string{"1", "yes"}, true},
		{"/forge-qa", "", nil, false},
		{"/forge-qatest", "", nil, false},
		{"please /forge-qa retest", "", nil, false},
		{"", "", nil, false},
	}
	for _, c := range cases {
		cmd, args, ok := github.ParseCommand(c.body)
		if cmd != c.cmd || ok != c.ok || strings.Join(args, "|") != strings.Join(c.args, "|") {
			t.Errorf("ParseCommand(%q) = %q %v %v, want %q %v %v", c.body, cmd, args, ok, c.cmd, c.args, c.ok)
		}
	}
}

func TestGitHub_AC4_MissingChecksPermissionFallsBackToCommitStatusAndLogsOnce(t *testing.T) {
	r := newRig(t)
	r.fake.checksForbidden = true
	a := r.pat()
	const sha = "fedcba9876543210fedcba9876543210fedcba98"

	if err := a.SetStatus(r.ctx, sha, "forge-qa", "risk", "https://qa.example/runs/2", "## forge-qa\nverdict RISK"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetStatus(r.ctx, sha, "forge-qa", "failure", "https://qa.example/runs/2", "AC-1 failed"); err != nil {
		t.Fatal(err)
	}
	// A new adapter for the same connector, as the registry builds per request.
	if err := r.pat().SetStatus(r.ctx, sha, "forge-qa", "success", "", "pass"); err != nil {
		t.Fatal(err)
	}

	st := r.fake.commitStatuses()
	if len(st) != 3 {
		t.Fatalf("commit statuses = %d, want 3: %+v", len(st), st)
	}
	for _, s := range st {
		if s.Context != "forge-qa" || s.SHA != sha {
			t.Errorf("status = %+v, want context forge-qa on %s", s, sha)
		}
	}
	if st[0].State != "success" || st[0].Description != "RISK: forge-qa" || st[0].TargetURL != "https://qa.example/runs/2" {
		t.Errorf("risk fallback = %+v, want success with a RISK description", st[0])
	}
	if st[1].State != "failure" || st[2].State != "success" {
		t.Errorf("states = %s, %s", st[1].State, st[2].State)
	}
	if n := strings.Count(r.logText(), "checks_permission_missing"); n != 1 {
		t.Errorf("checks_permission_missing logged %d times, want 1:\n%s", n, r.logText())
	}
	if len(r.fake.checkRuns()) != 0 {
		t.Error("no check run can exist without the permission")
	}

	// Permission restored: the next call writes a check run and re-arms the warning.
	r.fake.checksForbidden = false
	if err := a.SetStatus(r.ctx, sha, "forge-qa", "success", "", "pass"); err != nil {
		t.Fatal(err)
	}
	if len(r.fake.checkRuns()) != 1 {
		t.Errorf("check runs = %d after the permission came back, want 1", len(r.fake.checkRuns()))
	}
}

func TestGitHub_AC4_LongDescriptionIsTruncatedForCommitStatus(t *testing.T) {
	r := newRig(t)
	r.fake.checksForbidden = true
	if err := r.pat().SetStatus(r.ctx, "abc123", "forge-qa", "success", "", strings.Repeat("y", 500)); err != nil {
		t.Fatal(err)
	}
	if d := r.fake.commitStatuses()[0].Description; len(d) != 140 {
		t.Errorf("description length = %d, want 140", len(d))
	}
}

func TestGitHub_AC5_ScmSuite(t *testing.T) {
	portstest.ScmSuite(t, func() ports.Scm {
		r := newRig(t)
		return r.app()
	})
}

func TestGitHub_AC5_ListFilesGetFileAndBlame(t *testing.T) {
	r := newRig(t)
	a := r.pat()

	root, err := a.ListFiles(r.ctx, "main", "")
	if err != nil {
		t.Fatal(err)
	}
	wantRoot := []common.RepoFile{{Path: "README.md", Size: 7}, {Path: "assets", IsDir: true}, {Path: "src", IsDir: true}}
	if len(root) != len(wantRoot) {
		t.Fatalf("root = %+v", root)
	}
	for i := range wantRoot {
		if root[i] != wantRoot[i] {
			t.Errorf("root[%d] = %+v, want %+v", i, root[i], wantRoot[i])
		}
	}
	src, err := a.ListFiles(r.ctx, "main", "src/")
	if err != nil || len(src) != 2 || src[0].Path != "src/main.go" || src[1].Path != "src/util" || !src[1].IsDir {
		t.Errorf("src = %+v err %v", src, err)
	}
	one, err := a.ListFiles(r.ctx, "main", "README.md")
	if err != nil || len(one) != 1 || one[0].Path != "README.md" {
		t.Errorf("file listing = %+v err %v", one, err)
	}
	if _, err := a.ListFiles(r.ctx, "main", "nope"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing dir err = %v", err)
	}

	got, err := a.GetFile(r.ctx, "main", "src/main.go")
	if err != nil || string(got) != "package main\n\nfunc main() {}\n" {
		t.Errorf("GetFile = %q, %v", got, err)
	}
	big, err := a.GetFile(r.ctx, "main", "assets/big.bin")
	if err != nil || string(big) != strings.Repeat("x", 64) {
		t.Errorf("large file = %q, %v", big, err)
	}
	if r.fake.count("GET /repos/acme/shop/contents/assets/big.bin") != 2 {
		t.Errorf("large file should be requested twice (json, then raw): %v", r.fake.requests)
	}
	if _, err := a.GetFile(r.ctx, "main", "src"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("directory err = %v, want ErrInvalid", err)
	}
	if _, err := a.GetFile(r.ctx, "main", "missing.txt"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing file err = %v", err)
	}

	lines, err := a.Blame(r.ctx, "main", "src/main.go")
	if err != nil {
		t.Fatal(err)
	}
	want := []common.BlameLine{{Line: 1, Author: "ana", Commit: "c1"}, {Line: 2, Author: "ana", Commit: "c1"}, {Line: 3, Author: "Bo Dev", Commit: "c2"}}
	if len(lines) != 3 || lines[0] != want[0] || lines[1] != want[1] || lines[2] != want[2] {
		t.Errorf("blame = %+v, want %+v", lines, want)
	}
	if _, err := a.Blame(r.ctx, "main", "missing.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("blame of a missing file err = %v", err)
	}
}

func TestGitHub_AC5_GHESBaseURLUsesTheEnterpriseGraphQLEndpoint(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		_, _ = w.Write([]byte(`{"data":{"repository":{"object":{"blame":{"ranges":[]}}}}}`))
	}))
	defer srv.Close()
	r := newRig(t)
	a := r.adapter(github.Config{BaseURL: srv.URL + "/api/v3/", Owner: "o", Repo: "r"}, testPAT)
	if _, err := a.Blame(r.ctx, "main", "a.go"); err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != "/api/graphql" {
		t.Errorf("graphql path = %v, want /api/graphql", paths)
	}
	if a.Config().BaseURL != srv.URL+"/api/v3" {
		t.Errorf("base url = %q", a.Config().BaseURL)
	}
}

func TestGitHub_AC5_Diff(t *testing.T) {
	r := newRig(t)
	d, err := r.pat().Diff(r.ctx, "main", "main")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(d.Patch, "diff --git a/src/main.go") {
		t.Errorf("patch = %q", d.Patch)
	}
	want := []common.ChangedFile{
		{Path: "src/main.go", Status: "modified"}, {Path: "docs/new.md", Status: "added"},
		{Path: "old.txt", Status: "deleted"}, {Path: "src/renamed.go", OldPath: "src/old.go", Status: "renamed"},
	}
	if len(d.Files) != len(want) {
		t.Fatalf("files = %+v", d.Files)
	}
	for i := range want {
		if d.Files[i] != want[i] {
			t.Errorf("file %d = %+v, want %+v", i, d.Files[i], want[i])
		}
	}
	if _, err := r.pat().Diff(r.ctx, "nope", "main"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown base err = %v", err)
	}
}

func TestGitHub_AC5_PullRequests(t *testing.T) {
	r := newRig(t)
	a := r.pat()
	p := r.fake.addPR(5, "feature/FQA-5-cart", "main", "FQA-5 cart", "Closes FQA-5 and ABC-9")
	p.Files = []map[string]string{{"filename": "cart.go", "status": "added"}, {"filename": "new.go", "previous_filename": "old.go", "status": "renamed"}}
	p.Reviews = []map[string]any{{"id": 11, "user": map[string]string{"login": "bo"}, "state": "APPROVED"}}
	r.fake.addPR(6, "feature/other", "main", "other", "")
	r.fake.prs[1].State = "closed"
	r.fake.addComment(5, "bo", "nice")

	list, err := a.ListPRs(r.ctx)
	if err != nil || len(list) != 1 || list[0].ID != "5" || list[0].Head != "feature/FQA-5-cart" || list[0].Base != "main" || list[0].State != "open" || list[0].HeadSHA == "" {
		t.Fatalf("ListPRs = %+v, %v", list, err)
	}
	one, err := a.GetPR(r.ctx, "5")
	if err != nil || one.Title != "FQA-5 cart" || !strings.HasSuffix(one.URL, "/pull/5") {
		t.Fatalf("GetPR = %+v, %v", one, err)
	}
	closed, _ := a.GetPR(r.ctx, "6")
	if closed.State != "closed" {
		t.Errorf("closed PR state = %q", closed.State)
	}
	r.fake.prs[1].Merged = true
	merged, _ := a.GetPR(r.ctx, "6")
	if merged.State != "merged" {
		t.Errorf("merged PR state = %q", merged.State)
	}
	for _, id := range []string{"999", "abc", "0", ""} {
		if _, err := a.GetPR(r.ctx, id); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("GetPR(%q) err = %v, want ErrNotFound", id, err)
		}
	}

	d, err := a.GetPRDetails(r.ctx, "5")
	if err != nil {
		t.Fatal(err)
	}
	if d.Body != "Closes FQA-5 and ABC-9" || len(d.Files) != 2 || d.Files[1] != (common.ChangedFile{Path: "new.go", OldPath: "old.go", Status: "renamed"}) {
		t.Errorf("details = %+v", d)
	}
	if len(d.Reviews) != 1 || d.Reviews[0] != (github.Review{ID: "11", User: "bo", State: "APPROVED"}) {
		t.Errorf("reviews = %+v", d.Reviews)
	}
	if len(d.Comments) != 1 || d.Comments[0].User != "bo" || d.Comments[0].Body != "nice" {
		t.Errorf("comments = %+v", d.Comments)
	}
}

func TestGitHub_AC5_ListPRsWalksEveryPage(t *testing.T) {
	r := newRig(t)
	for i := 1; i <= 230; i++ {
		r.fake.addPR(i, "b"+string(rune('a'+i%26))+strings.Repeat("x", i%7), "main", "t", "")
	}
	list, err := r.pat().ListPRs(r.ctx)
	if err != nil || len(list) != 230 {
		t.Fatalf("ListPRs = %d items, err %v, want 230", len(list), err)
	}
}

func TestGitHub_AC5_UpsertPRCommentEditsTheMarkedCommentInPlace(t *testing.T) {
	r := newRig(t)
	a := r.pat()
	r.fake.addPR(5, "f", "main", "t", "")
	r.fake.addComment(5, "bo", "unrelated")

	first, err := a.UpsertPRComment(r.ctx, "5", "qa:verdict", "run 1: RISK")
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.UpsertPRComment(r.ctx, "5", "qa:plan", "plan")
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.UpsertPRComment(r.ctx, "5", "qa:verdict", "run 2: PASS")
	if err != nil {
		t.Fatal(err)
	}
	if first != second || first == other {
		t.Errorf("ids first=%s second=%s other=%s: same marker must reuse the id, another marker must not", first, second, other)
	}
	var texts []string
	for _, c := range r.fake.comments {
		texts = append(texts, c.Body)
	}
	if len(texts) != 3 {
		t.Fatalf("comments = %q, want unrelated + two marked", texts)
	}
	if !strings.HasPrefix(texts[1], "<!-- forge-qa:qa:verdict -->\n") || !strings.HasSuffix(texts[1], "run 2: PASS") {
		t.Errorf("verdict comment = %q", texts[1])
	}
	if _, err := a.UpsertPRComment(r.ctx, "5", "", "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty marker err = %v", err)
	}
	if _, err := a.UpsertPRComment(r.ctx, "404", "m", "x"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown PR err = %v", err)
	}
}

func TestGitHub_AC5_BranchesAndPullRequestsAreIdempotent(t *testing.T) {
	r := newRig(t)
	a := r.pat()
	if err := a.CreateBranch(r.ctx, "qa/T-1/pass1", "main"); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateBranch(r.ctx, "qa/T-1/pass1", "main"); err != nil {
		t.Fatalf("existing branch: %v", err)
	}
	if r.fake.count("POST /repos/acme/shop/git/refs") != 1 {
		t.Errorf("branch created %d times", r.fake.count("POST /repos/acme/shop/git/refs"))
	}
	if r.fake.branches["qa/T-1/pass1"] != r.fake.branches["main"] {
		t.Error("branch must start at the sha of main")
	}
	if err := a.CreateBranch(r.ctx, "qa/x", "no-such-ref"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown fromRef err = %v", err)
	}

	p1, err := a.OpenPR(r.ctx, "qa/T-1/pass1", "main", "QA: T-1", "body")
	if err != nil {
		t.Fatal(err)
	}
	p2, err := a.OpenPR(r.ctx, "qa/T-1/pass1", "main", "QA: T-1", "body")
	if err != nil || p1.ID != p2.ID || p1.Head != "qa/T-1/pass1" || p1.Base != "main" || p1.State != "open" {
		t.Errorf("OpenPR = %+v then %+v, %v", p1, p2, err)
	}
	if r.fake.count("POST /repos/acme/shop/pulls") != 1 {
		t.Error("the second OpenPR must find the open pull request instead of creating one")
	}
	if _, err := a.OpenPR(r.ctx, "qa/missing", "main", "t", "b"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("OpenPR from a missing branch err = %v, want ErrInvalid", err)
	}
	if _, err := a.OpenPR(r.ctx, "", "main", "t", "b"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("OpenPR without head err = %v", err)
	}
}

func TestGitHub_AC5_SearchWaitsOutAShortRateLimitWindow(t *testing.T) {
	r := newRig(t)
	a := r.pat()
	got, err := a.Search(r.ctx, "package")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Path != "src/main.go" || got[1].Path != "src/util/util.go" {
		t.Errorf("search = %+v", got)
	}
	if !strings.Contains(r.fake.requests[len(r.fake.requests)-1], "/search/code") {
		t.Fatal("expected a code search request")
	}

	r.fake.searchBlocked = r.clock.Now().Add(20 * time.Second)
	before := len(r.clock.Sleeps())
	got, err = a.Search(r.ctx, "package")
	if err != nil || len(got) != 2 {
		t.Fatalf("search after a 20s window = %+v, %v", got, err)
	}
	sleeps := r.clock.Sleeps()[before:]
	if len(sleeps) == 0 || sleeps[0] < 20*time.Second || sleeps[0] > 25*time.Second {
		t.Errorf("slept %v, want ~21s until the window reopened", sleeps)
	}
	if r.fake.searchHits != 3 {
		t.Errorf("search hits = %d, want 3 (ok, limited, ok)", r.fake.searchHits)
	}

	r.fake.searchBlocked = r.clock.Now().Add(10 * time.Minute)
	if _, err := a.Search(r.ctx, "package"); !errors.Is(err, github.ErrRateLimited) {
		t.Errorf("long window err = %v, want ErrRateLimited", err)
	}
	if _, err := a.Search(r.ctx, "  "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty query err = %v", err)
	}
}

func TestGitHub_AC5_ProbeReportsAuthentication(t *testing.T) {
	r := newRig(t)
	p, err := r.pat().Probe(r.ctx)
	if err != nil || !p.OK || !strings.Contains(p.Detail, "acme/shop") || !strings.Contains(p.Detail, "main") {
		t.Errorf("probe = %+v, %v", p, err)
	}
	bad := r.adapter(r.config(nil), "revoked-token-value")
	p, err = bad.Probe(r.ctx)
	if err != nil || p.OK || !strings.Contains(p.Detail, "401") {
		t.Errorf("bad credential probe = %+v, %v, want not OK with the status", p, err)
	}
	if strings.Contains(p.Detail, "revoked-token-value") {
		t.Error("probe detail leaks the credential")
	}
}

func TestGitHub_AC5_TicketKeyExtraction(t *testing.T) {
	cases := []struct {
		project string
		texts   []string
		want    []string
	}{
		{"", []string{"feature/FQA-12-cart", "FQA-12 add cart", "also ABC-7 and fqa-3"}, []string{"FQA-12", "ABC-7"}},
		{"FQA", []string{"feature/FQA-12-cart", "see ABC-7 and FQA-30."}, []string{"FQA-12", "FQA-30"}},
		{"", []string{"xFQA-1 FQA-12a FQA-12_retry"}, []string{"FQA-12"}},
		{"", []string{"FQA-1,FQA-2;(FQA-3)"}, []string{"FQA-1", "FQA-2", "FQA-3"}},
		{"", []string{"A-1 1ABC-2 no key here (ABC-2)", ""}, []string{"ABC-2"}},
		{"HOS", []string{"FQA-1"}, nil},
	}
	for _, c := range cases {
		got := github.ExtractTicketKeys(c.project, c.texts...)
		if strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("ExtractTicketKeys(%q, %q) = %v, want %v", c.project, c.texts, got, c.want)
		}
	}

	r := newRig(t)
	r.fake.addPR(5, "feature/FQA-5-cart", "main", "cart", "Relates to ABC-9")
	any, err := r.pat().TicketKeys(r.ctx, "5")
	if err != nil || strings.Join(any, ",") != "FQA-5,ABC-9" {
		t.Errorf("TicketKeys = %v, %v", any, err)
	}
	scoped := r.adapter(r.config(func(c *github.Config) { c.TicketKeyProject = "ABC" }), testPAT)
	only, err := scoped.TicketKeys(r.ctx, "5")
	if err != nil || strings.Join(only, ",") != "ABC-9" {
		t.Errorf("scoped TicketKeys = %v, %v", only, err)
	}
	if _, err := r.pat().TicketKeys(r.ctx, "77"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown PR err = %v", err)
	}
}

func TestGitHub_AC5_PollEventsIsTheFallbackWithoutWebhooks(t *testing.T) {
	r := newRig(t)
	a := r.pat()
	since := r.clock.Now()

	r.clock.Advance(time.Minute)
	r.fake.addPR(8, "feature/new", "main", "new", "")
	old := r.fake.addPR(3, "feature/old", "main", "old", "")
	old.CreatedAt = since.Add(-time.Hour)
	old.UpdatedAt = r.clock.Now()
	quiet := r.fake.addPR(2, "feature/quiet", "main", "quiet", "")
	quiet.CreatedAt, quiet.UpdatedAt = since.Add(-time.Hour), since.Add(-time.Hour)
	closed := r.fake.addPR(4, "feature/closed", "main", "closed", "")
	closed.State = "closed"
	r.clock.Advance(time.Minute)
	r.fake.addComment(8, "ana", "/forge-qa retest")
	r.fake.addComment(8, "bo", "hello")
	r.fake.addComment(4, "bo", "/forge-qa retest")

	events, mark, err := a.PollEvents(r.ctx, since)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Kind+":"+e.PRID+":"+e.Command)
	}
	want := "pr_opened:8:,pr_updated:3:,command:8:retest,comment:8:"
	if !equalSets(strings.Join(got, ","), want) {
		t.Errorf("events = %v, want %s", got, want)
	}
	if !mark.Equal(r.clock.Now()) {
		t.Errorf("watermark = %v, want %v", mark, r.clock.Now())
	}

	again, mark2, err := a.PollEvents(r.ctx, mark)
	if err != nil || len(again) != 0 || !mark2.Equal(mark) {
		t.Errorf("poll after the watermark = %+v, %v, %v, want nothing", again, mark2, err)
	}
}

func equalSets(a, b string) bool {
	x, y := strings.Split(a, ","), strings.Split(b, ",")
	if len(x) != len(y) {
		return false
	}
	seen := map[string]int{}
	for _, v := range x {
		seen[v]++
	}
	for _, v := range y {
		seen[v]--
	}
	for _, n := range seen {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestGitHub_AC5_ConfigValidation(t *testing.T) {
	bad := map[string]string{
		`{"owner":"","repo":"r"}`:                           "needs owner and repo",
		`{"owner":"o","repo":"r","auth":"oauth"}`:           "pat or app",
		`{"owner":"o","repo":"r","auth":"app"}`:             "appId and installationId",
		`{"owner":"o","repo":"r","auth":"app","appId":"1"}`: "appId and installationId",
		`not json`: "github config",
	}
	for raw, want := range bad {
		_, err := github.ParseConfig(json.RawMessage(raw))
		if !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseConfig(%s) = %v, want ErrInvalid containing %q", raw, err, want)
		}
	}
	c, err := github.ParseConfig(json.RawMessage(`{"owner":"o","repo":"r"}`))
	if err != nil || c.BaseURL != github.DefaultBaseURL || c.Auth != github.AuthPAT {
		t.Errorf("defaults = %+v, %v", c, err)
	}
	if _, err := github.New(github.Config{Owner: "o", Repo: "r"}, github.Options{}); err == nil {
		t.Error("New without an HTTP client must fail")
	}
	if _, err := github.New(github.Config{Owner: "o", Repo: "r"}, github.Options{HTTP: connectors.NewHTTPClient(connectors.HTTPOptions{})}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("New without a credential err = %v", err)
	}
}

func TestGitHub_AC5_SchemaAcceptsAndRejectsConfigs(t *testing.T) {
	ok := []string{
		`{"owner":"o","repo":"r"}`,
		`{"owner":"o","repo":"r","baseUrl":"https://ghe.example/api/v3","auth":"pat","webhookSecretRef":"store:gh-hook","ticketKeyProject":"FQA"}`,
		`{"owner":"o","repo":"r","auth":"app","appId":"12","installationId":"34"}`,
	}
	for _, c := range ok {
		if err := connectors.ValidateConfig(github.Kind, []byte(c)); err != nil {
			t.Errorf("ValidateConfig(%s) = %v", c, err)
		}
	}
	bad := []string{
		`{"owner":"o"}`,
		`{"owner":"o","repo":"r","auth":"basic"}`,
		`{"owner":"o","repo":"r","auth":"app"}`,
		`{"owner":"o","repo":"r","auth":"app","appId":"12"}`,
		`{"owner":"o","repo":"r","ticketKeyProject":"lower"}`,
	}
	for _, c := range bad {
		if err := connectors.ValidateConfig(github.Kind, []byte(c)); !errors.Is(err, connectors.ErrInvalidConfig) {
			t.Errorf("ValidateConfig(%s) = %v, want ErrInvalidConfig", c, err)
		}
	}
}

func TestGitHub_AC5_RegistryBuildsTheConnectorAndResolvesTheWebhookSecret(t *testing.T) {
	r := newRig(t)
	vault := fakes.NewSecretResolver()
	vault.Set("store:gh-key", pkcs1PEM(testKey(t)))
	vault.Set("store:gh-hook", webhookKey)
	cfg, _ := json.Marshal(map[string]string{
		"baseUrl": r.fake.url(), "owner": testOwner, "repo": testRepo,
		"auth": "app", "appId": testApp, "installationId": testInst, "webhookSecretRef": "store:gh-hook",
	})
	store := connectors.NewMemoryStore(connectors.Row{ID: "c1", ProjectID: "p1", Kind: github.Kind, Name: "gh", SecretRef: "store:gh-key", Config: cfg, Enabled: true})
	reg := connectors.NewRegistry(store, vault, connectors.WithHTTPClient(r.http), connectors.WithClock(r.clock))
	github.Register(reg, vault, github.WithClock(r.clock))

	for i := 0; i < 2; i++ {
		res, err := reg.ForProject(r.ctx, "p1")
		if err != nil || res.Scm == nil || len(res.Skipped) != 0 {
			t.Fatalf("ForProject = %+v, %v", res, err)
		}
		if _, err := res.Scm.ListPRs(r.ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := res.Scm.WebhookVerify(r.ctx, delivery(t, "push", map[string]any{"ref": "refs/heads/main", "after": "c0ffee"}, webhookKey)); err != nil {
			t.Errorf("webhook through the registry's adapter: %v", err)
		}
	}
	if got := r.fake.mintCount(); got != 1 {
		t.Errorf("mints across two ForProject calls = %d, want 1 (token cache shared between adapters)", got)
	}
	probe, err := reg.Probe(r.ctx, "p1", "c1")
	if err != nil || !probe.OK {
		t.Errorf("registry probe = %+v, %v", probe, err)
	}

	vault.Set("store:gh-hook", "")
	store2 := connectors.NewMemoryStore(connectors.Row{ID: "c2", ProjectID: "p2", Kind: github.Kind, SecretRef: "store:missing", Config: cfg, Enabled: true})
	reg2 := connectors.NewRegistry(store2, vault)
	github.Register(reg2, vault)
	res, err := reg2.ForProject(r.ctx, "p2")
	if err != nil || res.Scm != nil || len(res.Skipped) != 1 {
		t.Errorf("missing secret: %+v, %v, want the row skipped", res, err)
	}
}

func TestGitHub_AC5_RateLimitedErrorsAreTypedNotRetriedForever(t *testing.T) {
	r := newRig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "9999999999")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	}))
	defer srv.Close()
	a := r.adapter(github.Config{BaseURL: srv.URL, Owner: "o", Repo: "r"}, testPAT)
	_, err := a.ListPRs(context.Background())
	if !errors.Is(err, github.ErrRateLimited) {
		t.Errorf("err = %v, want ErrRateLimited", err)
	}
}

func TestGitHub_AC5_SecondaryRateLimitHonoursRetryAfterOnce(t *testing.T) {
	r := newRig(t)
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		if hits == 1 {
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"You have exceeded a secondary rate limit"}`))
			return
		}
		_, _ = w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	a := r.adapter(github.Config{BaseURL: srv.URL, Owner: "o", Repo: "r"}, testPAT)
	if _, err := a.ListPRs(r.ctx); err != nil {
		t.Fatal(err)
	}
	if hits != 2 {
		t.Errorf("hits = %d, want 2", hits)
	}
	if s := r.clock.Sleeps(); len(s) != 1 || s[0] != 7*time.Second {
		t.Errorf("sleeps = %v, want [7s]", s)
	}
}

func TestGitHub_AC5_CompositeActionShellTestPasses(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash is not installed")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "deploy", "ci", "github-action", "test.sh"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(bash, script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s failed: %v\n%s", script, err, out)
	}
	if !strings.Contains(string(out), " 0 failed") {
		t.Errorf("unexpected output tail:\n%s", out)
	}
}
