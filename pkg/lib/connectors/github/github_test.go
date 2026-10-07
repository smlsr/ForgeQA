package github_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os/exec"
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

func TestGithub_AC1_InstallationTokenMintedOnceAndRefreshedFiveMinutesBeforeExpiry(t *testing.T) {
	h := newApp(t)
	for i := 0; i < 3; i++ {
		if p, err := h.adapter.Probe(h.ctx); err != nil || !p.OK {
			t.Fatalf("probe %d = %+v, %v", i, p, err)
		}
	}
	if _, err := h.adapter.ListPRs(h.ctx); err != nil {
		t.Fatal(err)
	}
	if h.mints != 1 || h.adapter.InstallationTokenMints() != 1 {
		t.Fatalf("mints after 4 calls = server %d adapter %d, want 1", h.mints, h.adapter.InstallationTokenMints())
	}

	h.clk.Advance(54 * time.Minute) // 6 minutes before expiry: still the same token
	if _, err := h.adapter.ListPRs(h.ctx); err != nil {
		t.Fatal(err)
	}
	if h.mints != 1 {
		t.Errorf("token re-minted 6 minutes before expiry: mints = %d", h.mints)
	}

	h.clk.Advance(time.Minute + time.Second) // 4m59s before expiry: inside the margin
	if _, err := h.adapter.ListPRs(h.ctx); err != nil {
		t.Fatal(err)
	}
	if h.mints != 2 {
		t.Errorf("token not refreshed inside the 5 minute margin: mints = %d", h.mints)
	}

	if len(h.jwtClaims) != 2 {
		t.Fatalf("jwt claims = %v", h.jwtClaims)
	}
	c := h.jwtClaims[0]
	iat, exp := c["iat"].(float64), c["exp"].(float64)
	if c["iss"] != testAppID || exp-iat > 600+60 || exp <= iat {
		t.Errorf("jwt claims = %v: want iss %s and a lifetime under ten minutes", c, testAppID)
	}
}

func TestGithub_AC1_ARevokedTokenIsReplacedOnce(t *testing.T) {
	h := newApp(t)
	if _, err := h.adapter.ListPRs(h.ctx); err != nil {
		t.Fatal(err)
	}
	h.revokeTokens()
	if _, err := h.adapter.ListPRs(h.ctx); err != nil {
		t.Fatalf("after revocation: %v", err)
	}
	if h.mints != 2 {
		t.Errorf("mints = %d, want 2 (the 401 forces one new token)", h.mints)
	}
}

func TestGithub_AC1_PATNeedsNoInstallationToken(t *testing.T) {
	h := newPAT(t)
	if _, err := h.adapter.ListPRs(h.ctx); err != nil {
		t.Fatal(err)
	}
	if h.reqCount("POST /app/installations") != 0 || h.adapter.InstallationTokenMints() != 0 {
		t.Error("a PAT connector must not mint installation tokens")
	}
	bad, err := github.New(h.config(), "wrong-token-value", github.Options{HTTP: h.httpClient(), Clock: h.clk})
	if err != nil {
		t.Fatal(err)
	}
	p, err := bad.Probe(h.ctx)
	if err != nil || p.OK || !strings.Contains(p.Detail, "401") {
		t.Errorf("probe with a bad token = %+v, %v", p, err)
	}
}

func TestGithub_AC2_RiskVerdictCreatesNeutralCheckRunThenUpdatesIt(t *testing.T) {
	h := newApp(t)
	summary := "## forge-qa\n\nVerdict **RISK**: 2 steps unverified."
	if err := h.adapter.SetStatus(h.ctx, headSHA, "forge-qa", "neutral", "https://qa.example/run/7", summary); err != nil {
		t.Fatal(err)
	}
	if len(h.checks) != 1 {
		t.Fatalf("check runs = %d, want 1", len(h.checks))
	}
	c := h.checks[0]
	out := c.Body["output"].(map[string]any)
	if c.Body["name"] != "forge-qa" || c.Body["conclusion"] != "neutral" || c.Body["status"] != "completed" ||
		c.Body["head_sha"] != headSHA || out["summary"] != summary || c.Body["details_url"] != "https://qa.example/run/7" {
		t.Errorf("check run = %v", c.Body)
	}
	id := c.ID

	if err := h.adapter.SetCheck(h.ctx, github.CheckInput{SHA: headSHA, State: "success", Title: "Verified", Summary: "all steps passed"}); err != nil {
		t.Fatal(err)
	}
	if len(h.checks) != 1 || h.checks[0].ID != id {
		t.Fatalf("second call must update check run %d, have %d runs", id, len(h.checks))
	}
	if h.checks[0].Body["conclusion"] != "success" || h.checks[0].Body["output"].(map[string]any)["title"] != "Verified" {
		t.Errorf("updated check run = %v", h.checks[0].Body)
	}
	if h.reqCount("POST /repos/ttec/shop/check-runs") != 1 || h.reqCount("PATCH /repos/ttec/shop/check-runs/") != 1 {
		t.Errorf("requests = %v", h.reqs)
	}
	if len(h.statuses) != 0 {
		t.Errorf("no commit status expected when checks work: %v", h.statuses)
	}
}

func TestGithub_AC2_StatesMapToConclusions(t *testing.T) {
	cases := map[string][2]string{
		"pending": {"in_progress", ""}, "success": {"completed", "success"}, "failure": {"completed", "failure"},
		"error": {"completed", "failure"}, "neutral": {"completed", "neutral"}, "risk": {"completed", "neutral"},
	}
	for state, want := range cases {
		h := newPAT(t)
		if err := h.adapter.SetStatus(h.ctx, headSHA, "", state, "", "d"); err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		b := h.checks[0].Body
		got, _ := b["conclusion"].(string)
		if b["status"] != want[0] || got != want[1] || b["name"] != "forge-qa" {
			t.Errorf("%s -> status %v conclusion %q, want %v", state, b["status"], got, want)
		}
	}
	h := newPAT(t)
	if err := h.adapter.SetStatus(h.ctx, headSHA, "forge-qa", "bogus", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unknown state err = %v, want ErrInvalid", err)
	}
	if err := h.adapter.SetStatus(h.ctx, "", "forge-qa", "success", "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty sha err = %v, want ErrInvalid", err)
	}
}

func TestGithub_AC3_BadSignatureRejectedAndRetestCommandDecoded(t *testing.T) {
	h := newApp(t)
	body := issueCommentBody(7, "/forge-qa retest", "octocat")

	req := hook("issue_comment", body, "sha256="+strings.Repeat("0", 64))
	if _, err := h.adapter.WebhookVerify(h.ctx, req); !errors.Is(err, github.ErrBadSignature) {
		t.Fatalf("wrong signature err = %v, want ErrBadSignature", err)
	}
	for name, sig := range map[string]string{"missing": "", "not hex": "sha256=zz", "wrong scheme": "sha1=abcd"} {
		if _, err := h.adapter.WebhookVerify(h.ctx, hook("issue_comment", body, sig)); !errors.Is(err, github.ErrBadSignature) {
			t.Errorf("%s signature err = %v, want ErrBadSignature", name, err)
		}
	}
	tampered := hook("issue_comment", append([]byte(nil), body...), github.Sign(testHookKey, []byte("other body")))
	if _, err := h.adapter.Verify(h.ctx, tampered); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a signature of another body must be ErrBadSignature (an ErrInvalid), got %v", err)
	}

	ev, err := h.adapter.Verify(h.ctx, hook("issue_comment", body, github.Sign(testHookKey, body)))
	if err != nil {
		t.Fatal(err)
	}
	want := github.Event{
		ScmEvent: common.ScmEvent{Kind: "command", Repo: "ttec/shop", PRID: "7", Actor: "octocat"},
		Command:  "retest",
	}
	if ev != want {
		t.Errorf("event = %+v, want %+v", ev, want)
	}
	port, err := h.adapter.WebhookVerify(h.ctx, hook("issue_comment", body, github.Sign(testHookKey, body)))
	if err != nil || port.Kind != "command" || port.Ref != "retest" || port.PRID != "7" {
		t.Errorf("port event = %+v, %v", port, err)
	}
}

func TestGithub_AC4_MissingChecksPermissionFallsBackToCommitStatusLoggedOnce(t *testing.T) {
	h := newPAT(t)
	h.checks403 = true
	if err := h.adapter.SetStatus(h.ctx, headSHA, "forge-qa", "neutral", "https://qa.example/run/7", "2 steps unverified"); err != nil {
		t.Fatal(err)
	}
	if err := h.adapter.SetStatus(h.ctx, headSHA, "forge-qa", "failure", "https://qa.example/run/7", "gate failed"); err != nil {
		t.Fatal(err)
	}
	if len(h.statuses) != 2 {
		t.Fatalf("statuses = %v, want 2", h.statuses)
	}
	first := h.statuses[0]
	if first["context"] != "forge-qa" || first["state"] != "success" || first["sha"] != headSHA ||
		!strings.HasPrefix(first["description"].(string), "RISK: ") || first["target_url"] != "https://qa.example/run/7" {
		t.Errorf("first status = %v", first)
	}
	if h.statuses[1]["state"] != "failure" {
		t.Errorf("second status = %v", h.statuses[1])
	}
	if n := strings.Count(h.logText(), "checks_permission_missing"); n != 1 {
		t.Errorf("checks_permission_missing logged %d times, want once:\n%s", n, h.logText())
	}
	if h.reqCount("GET /repos/ttec/shop/commits/"+headSHA+"/check-runs") != 1 {
		t.Errorf("after the first 403 the adapter must stop trying checks: %v", h.reqs)
	}
	long := strings.Repeat("é", 300)
	if err := h.adapter.SetStatus(h.ctx, headSHA, "forge-qa", "success", "", long); err != nil {
		t.Fatal(err)
	}
	if got := h.statuses[2]["description"].(string); len([]rune(got)) != 140 {
		t.Errorf("description has %d runes, want it cut to 140", len([]rune(got)))
	}
}

func TestGithub_AC4_PendingStateFallsBackAsPendingStatus(t *testing.T) {
	h := newPAT(t)
	h.checks403 = true
	if err := h.adapter.SetStatus(h.ctx, headSHA, "forge-qa", "pending", "", "queued"); err != nil {
		t.Fatal(err)
	}
	if len(h.statuses) != 1 || h.statuses[0]["state"] != "pending" || h.statuses[0]["context"] != "forge-qa" {
		t.Errorf("statuses = %v", h.statuses)
	}
}

func TestGithub_AC5_ScmPortConformance(t *testing.T) {
	portstest.ScmSuite(t, func() ports.Scm {
		h := newPAT(t)
		return h.adapter
	})
}

func TestGithub_AC5_ActionShellTest(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not available")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not available")
	}
	out, err := exec.Command(bash, "../../../../deploy/ci/github-action/test.sh").CombinedOutput()
	if err != nil {
		t.Fatalf("action shell test failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "all checks passed") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestGithub_AC5_ListFilesAndGetFile(t *testing.T) {
	h := newPAT(t)
	big := strings.Repeat("x", 1<<20+5)
	h.files["README.md"] = "# shop\n"
	h.files["src/a.go"] = "package a\n"
	h.files["src/deep/b.go"] = "package b\n"
	h.files["data/big.bin"] = big

	root, err := h.adapter.ListFiles(h.ctx, "main", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(root) != 3 || root[0].Path != "README.md" || root[2].Path != "src" || !root[2].IsDir || root[0].Size != 7 {
		t.Errorf("root = %+v", root)
	}
	src, _ := h.adapter.ListFiles(h.ctx, "main", "src")
	if len(src) != 2 || src[0].Path != "src/a.go" || src[1].Path != "src/deep" || !src[1].IsDir {
		t.Errorf("src = %+v", src)
	}
	if _, err := h.adapter.ListFiles(h.ctx, "nope", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown ref err = %v", err)
	}

	b, err := h.adapter.GetFile(h.ctx, "main", "src/a.go")
	if err != nil || string(b) != "package a\n" {
		t.Errorf("GetFile = %q, %v", b, err)
	}
	b, err = h.adapter.GetFile(h.ctx, "main", "data/big.bin")
	if err != nil || len(b) != len(big) {
		t.Errorf("a file above 1 MiB must be read raw: %d bytes, %v", len(b), err)
	}
	if _, err := h.adapter.GetFile(h.ctx, "main", "missing.txt"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing file err = %v", err)
	}
	if _, err := h.adapter.GetFile(h.ctx, "main", "src"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a directory err = %v, want ErrInvalid", err)
	}
}

func TestGithub_AC5_BlameThroughGraphQL(t *testing.T) {
	h := newPAT(t)
	h.blame = `{"data":{"repository":{"object":{"blame":{"ranges":[
	  {"startingLine":1,"endingLine":2,"commit":{"oid":"c1","author":{"name":"Ada","user":{"login":"ada"}}}},
	  {"startingLine":3,"endingLine":3,"commit":{"oid":"c2","author":{"name":"","user":{"login":"grace"}}}}]}}}}}`
	lines, err := h.adapter.Blame(h.ctx, "main", "src/a.go")
	if err != nil {
		t.Fatal(err)
	}
	want := []common.BlameLine{{Line: 1, Author: "Ada", Commit: "c1"}, {Line: 2, Author: "Ada", Commit: "c1"}, {Line: 3, Author: "grace", Commit: "c2"}}
	if len(lines) != 3 || lines[0] != want[0] || lines[1] != want[1] || lines[2] != want[2] {
		t.Errorf("blame = %+v", lines)
	}
	if _, err := h.adapter.Blame(h.ctx, "main", "src/none.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("blame of a missing path err = %v", err)
	}
	if _, err := h.adapter.Blame(h.ctx, "", "src/a.go"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("blame without ref err = %v", err)
	}
}

func TestGithub_AC5_GHESBaseURLDerivesTheGraphQLEndpoint(t *testing.T) {
	h := newPAT(t)
	h.blame = `{"data":{"repository":{"object":{"blame":{"ranges":[{"startingLine":1,"endingLine":1,"commit":{"oid":"c1","author":{"name":"Ada"}}}]}}}}}`
	// A GHES root ends in /api/v3 and its GraphQL endpoint is /api/graphql.
	mux := http.NewServeMux()
	var graphqlPath string
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		graphqlPath = r.URL.Path
		r.URL.Path = "/graphql"
		h.srv.Config.Handler.ServeHTTP(w, r)
	})
	ghes := httptest.NewServer(mux)
	defer ghes.Close()
	cfg := h.config()
	cfg.BaseURL = ghes.URL + "/api/v3"
	a, err := github.New(cfg, testPAT, github.Options{HTTP: h.httpClient(), Clock: h.clk})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Blame(h.ctx, "main", "src/a.go"); err != nil {
		t.Fatal(err)
	}
	if graphqlPath != "/api/graphql" {
		t.Errorf("GHES graphql path = %q, want /api/graphql", graphqlPath)
	}
}

func TestGithub_AC5_DiffPatchAndRenameAwareFiles(t *testing.T) {
	h := newPAT(t)
	h.patch = "diff --git a/x b/x\n+new\n"
	h.compare = []map[string]any{
		{"filename": "a.go", "status": "added"},
		{"filename": "b.go", "status": "removed"},
		{"filename": "c.go", "previous_filename": "old/c.go", "status": "renamed"},
		{"filename": "d.go", "status": "changed"},
	}
	for i := 0; i < 100; i++ { // force a second page of 100 files
		h.compare = append(h.compare, map[string]any{"filename": "gen/f" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + ".go", "status": "modified"})
	}
	d, err := h.adapter.Diff(h.ctx, "main", headSHA)
	if err != nil {
		t.Fatal(err)
	}
	if d.Patch != h.patch {
		t.Errorf("patch = %q", d.Patch)
	}
	if len(d.Files) != 104 {
		t.Fatalf("files = %d, want 104 over two pages", len(d.Files))
	}
	want := []common.ChangedFile{{Path: "a.go", Status: "added"}, {Path: "b.go", Status: "deleted"}, {Path: "c.go", OldPath: "old/c.go", Status: "renamed"}, {Path: "d.go", Status: "modified"}}
	for i, w := range want {
		if d.Files[i] != w {
			t.Errorf("file %d = %+v, want %+v", i, d.Files[i], w)
		}
	}
	if _, err := h.adapter.Diff(h.ctx, "main", "no-such-branch"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("diff against an unknown ref err = %v", err)
	}
}

func TestGithub_AC5_PullRequestsReviewsAndComments(t *testing.T) {
	h := newPAT(t)
	h.addPR("feature/FQA-12-login", "main", "FQA-12 login")
	h.addPR("feature/b", "main", "second")
	h.addPR("feature/c", "main", "third")
	h.mu.Lock()
	h.prs[1].State, h.prs[1].Merged = "closed", true
	h.compare = []map[string]any{{"filename": "a.go", "status": "added"}, {"filename": "b.go", "status": "modified"}, {"filename": "c.go", "status": "removed"}}
	h.reviews[1] = []map[string]any{{"id": 5, "state": "APPROVED", "body": "ok", "commit_id": headSHA, "user": map[string]string{"login": "rev"}}}
	h.mu.Unlock()

	prs, err := h.adapter.ListPRs(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(prs) != 2 || prs[0].ID != "1" || prs[1].ID != "3" {
		t.Fatalf("open pull requests = %+v (the stub pages by 2: both pages must be read)", prs)
	}
	pr, err := h.adapter.GetPR(h.ctx, "2")
	if err != nil || pr.State != "merged" || pr.Head != "feature/b" || pr.Base != "main" || pr.HeadSHA != headSHA || !strings.Contains(pr.URL, "/pull/2") {
		t.Errorf("GetPR = %+v, %v", pr, err)
	}
	if _, err := h.adapter.GetPR(h.ctx, "999"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown pr err = %v", err)
	}
	if _, err := h.adapter.GetPR(h.ctx, "abc"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("non numeric id err = %v", err)
	}

	files, err := h.adapter.PRFiles(h.ctx, "1")
	if err != nil || len(files) != 3 || files[2].Status != "deleted" {
		t.Errorf("PRFiles = %+v, %v", files, err)
	}
	revs, err := h.adapter.PRReviews(h.ctx, "1")
	if err != nil || len(revs) != 1 || revs[0] != (github.Review{ID: 5, User: "rev", State: "APPROVED", Body: "ok", SHA: headSHA}) {
		t.Errorf("PRReviews = %+v, %v", revs, err)
	}
	if _, err := h.adapter.UpsertPRComment(h.ctx, "1", "m", "hello"); err != nil {
		t.Fatal(err)
	}
	cs, err := h.adapter.PRComments(h.ctx, "1")
	if err != nil || len(cs) != 1 || cs[0].User != "forge-qa[bot]" || !strings.HasSuffix(cs[0].Body, "hello") {
		t.Errorf("PRComments = %+v, %v", cs, err)
	}
}

func TestGithub_AC5_UpsertPRCommentUpdatesInPlaceByMarker(t *testing.T) {
	h := newPAT(t)
	h.addPR("feature/a", "main", "t")
	h.mu.Lock()
	for i := 0; i < 3; i++ { // 3 foreign comments push the marker onto page 2
		h.comments = append(h.comments, &stubComment{ID: h.newID(), Body: "human " + string(rune('a'+i)), Login: "p", Issue: 1, At: h.clk.Now()})
	}
	h.mu.Unlock()

	a, err := h.adapter.UpsertPRComment(h.ctx, "1", "qa:verdict", "first")
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.adapter.UpsertPRComment(h.ctx, "1", "qa:verdict", "second")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := h.adapter.UpsertPRComment(h.ctx, "1", "qa:other", "third")
	if a != b || a == c {
		t.Errorf("ids %s %s %s: same marker must update in place, another marker must add", a, b, c)
	}
	if len(h.comments) != 5 {
		t.Errorf("comments = %d, want 3 human + 2 markers", len(h.comments))
	}
	if !strings.Contains(h.comments[3].Body, "second") || !strings.Contains(h.comments[3].Body, "<!-- forge-qa:qa:verdict -->") {
		t.Errorf("updated body = %q", h.comments[3].Body)
	}
	before := h.reqCount("PATCH")
	if _, err := h.adapter.UpsertPRComment(h.ctx, "1", "qa:verdict", "second"); err != nil {
		t.Fatal(err)
	}
	if h.reqCount("PATCH") != before {
		t.Error("an identical body must not be written again")
	}
	if _, err := h.adapter.UpsertPRComment(h.ctx, "404", "m", "x"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown pr err = %v", err)
	}
}

func TestGithub_AC5_BranchAndPullRequestAreIdempotent(t *testing.T) {
	h := newPAT(t)
	if err := h.adapter.CreateBranch(h.ctx, "qa/FQA-1/pass1", "main"); err != nil {
		t.Fatal(err)
	}
	if err := h.adapter.CreateBranch(h.ctx, "qa/FQA-1/pass1", "main"); err != nil {
		t.Fatalf("an existing branch is left as is: %v", err)
	}
	if h.branches["qa/FQA-1/pass1"] != h.branches["main"] {
		t.Errorf("branches = %v", h.branches)
	}
	if err := h.adapter.CreateBranch(h.ctx, "x", "no-such-ref"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown source err = %v", err)
	}
	if err := h.adapter.CreateBranch(h.ctx, "", "main"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty name err = %v", err)
	}
	a, err := h.adapter.OpenPR(h.ctx, "qa/FQA-1/pass1", "main", "QA", "body")
	if err != nil {
		t.Fatal(err)
	}
	b, err := h.adapter.OpenPR(h.ctx, "qa/FQA-1/pass1", "main", "QA", "body")
	if err != nil || a.ID != b.ID || a.Head != "qa/FQA-1/pass1" {
		t.Errorf("OpenPR twice = %+v / %+v, %v", a, b, err)
	}
	if h.reqCount("POST /repos/ttec/shop/pulls") != 1 {
		t.Errorf("the second OpenPR must find the open one first: %v", h.reqs)
	}
}

func TestGithub_AC5_SearchScopesToTheRepoAndWaitsOutTheCodeSearchLimit(t *testing.T) {
	h := newPAT(t)
	h.searchHits = []string{"src/a.go", "src/b.go", "src/a.go"}
	files, err := h.adapter.Search(h.ctx, "func Login")
	if err != nil || len(files) != 2 || files[0].Path != "src/a.go" {
		t.Fatalf("Search = %+v, %v", files, err)
	}

	h.searchRL = 1 // first call is refused with x-ratelimit-remaining 0, reset in 20 s
	files, err = h.adapter.Search(h.ctx, "func Login")
	if err != nil || len(files) != 2 {
		t.Fatalf("Search after a rate limit = %+v, %v", files, err)
	}
	sleeps := h.clk.Sleeps()
	if len(sleeps) != 1 || sleeps[0] < 20*time.Second || sleeps[0] > 22*time.Second {
		t.Errorf("fake clock slept %v, want one wait until the reset", sleeps)
	}
	if !strings.Contains(h.logText(), "github_rate_limit_wait") {
		t.Error("the wait must be logged")
	}

	h.searchRL = 2 // refused again after the wait: the error goes back to the caller
	_, err = h.adapter.Search(h.ctx, "func Login")
	var rl *github.RateLimitError
	if !errors.As(err, &rl) || rl.Resource != "code_search" {
		t.Errorf("err = %v, want a RateLimitError for code_search", err)
	}
}

func TestGithub_AC5_ProbeNamesTheRepository(t *testing.T) {
	h := newApp(t)
	p, err := h.adapter.Probe(h.ctx)
	if err != nil || !p.OK || p.Detail != "github ttec/shop" {
		t.Errorf("probe = %+v, %v", p, err)
	}
}

func TestGithub_AC5_WebhookDeliveries(t *testing.T) {
	h := newPAT(t)
	pull := func(action string) []byte {
		return mustJSON(map[string]any{
			"action": action, "number": 12,
			"pull_request": map[string]any{"number": 12, "head": map[string]string{"ref": "feature/FQA-5-x", "sha": headSHA}},
			"repository":   map[string]string{"full_name": "ttec/shop"}, "sender": map[string]string{"login": "dev"},
		})
	}
	cases := []struct {
		name  string
		event string
		body  []byte
		want  common.ScmEvent
		cmd   string
		args  string
		err   error
	}{
		{"opened", "pull_request", pull("opened"), common.ScmEvent{Kind: "pr_opened", Repo: "ttec/shop", PRID: "12", Ref: "feature/FQA-5-x", SHA: headSHA, Actor: "dev"}, "", "", nil},
		{"reopened", "pull_request", pull("reopened"), common.ScmEvent{Kind: "pr_opened", Repo: "ttec/shop", PRID: "12", Ref: "feature/FQA-5-x", SHA: headSHA, Actor: "dev"}, "", "", nil},
		{"synchronize", "pull_request", pull("synchronize"), common.ScmEvent{Kind: "pr_updated", Repo: "ttec/shop", PRID: "12", Ref: "feature/FQA-5-x", SHA: headSHA, Actor: "dev"}, "", "", nil},
		{"closed", "pull_request", pull("closed"), common.ScmEvent{Kind: "pr_closed", Repo: "ttec/shop", PRID: "12", Ref: "feature/FQA-5-x", SHA: headSHA, Actor: "dev"}, "", "", nil},
		{"labeled is ignored", "pull_request", pull("labeled"), common.ScmEvent{}, "", "", github.ErrEventIgnored},
		{"push", "push", mustJSON(map[string]any{"ref": "refs/heads/main", "after": headSHA, "repository": map[string]string{"full_name": "ttec/shop"}, "pusher": map[string]string{"name": "pusher"}}),
			common.ScmEvent{Kind: "push", Repo: "ttec/shop", Ref: "refs/heads/main", SHA: headSHA, Actor: "pusher"}, "", "", nil},
		{"branch delete is ignored", "push", mustJSON(map[string]any{"ref": "refs/heads/x", "deleted": true}), common.ScmEvent{}, "", "", github.ErrEventIgnored},
		{"command with args", "issue_comment", issueCommentBody(3, "thanks\n/FORGE-QA Accept-Risk because legacy", "lead"),
			common.ScmEvent{Kind: "command", Repo: "ttec/shop", PRID: "3", Actor: "lead"}, "accept-risk", "because legacy", nil},
		{"plain comment is ignored", "issue_comment", issueCommentBody(3, "looks good", "lead"), common.ScmEvent{}, "", "", github.ErrEventIgnored},
		{"a prefix of another word is no command", "issue_comment", issueCommentBody(3, "/forge-qamera", "lead"), common.ScmEvent{}, "", "", github.ErrEventIgnored},
		{"comment on an issue is ignored", "issue_comment", mustJSON(map[string]any{"action": "created", "issue": map[string]any{"number": 4}, "comment": map[string]any{"body": "/forge-qa retest"}}), common.ScmEvent{}, "", "", github.ErrEventIgnored},
		{"ping is ignored", "ping", []byte(`{"zen":"x"}`), common.ScmEvent{}, "", "", github.ErrEventIgnored},
		{"no event header", "", []byte(`{}`), common.ScmEvent{}, "", "", ports.ErrInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ev, err := h.adapter.Verify(h.ctx, hook(c.event, c.body, github.Sign(testHookKey, c.body)))
			if c.err != nil {
				if !errors.Is(err, c.err) {
					t.Fatalf("err = %v, want %v", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if ev.ScmEvent != c.want || ev.Command != c.cmd || ev.Args != c.args {
				t.Errorf("event = %+v, want %+v cmd %q args %q", ev, c.want, c.cmd, c.args)
			}
		})
	}

	none, _ := github.New(h.config(), testPAT, github.Options{HTTP: h.httpClient()})
	if _, err := none.WebhookVerify(h.ctx, hook("ping", []byte("{}"), github.Sign(testHookKey, []byte("{}")))); !errors.Is(err, github.ErrBadSignature) {
		t.Errorf("a connector without a webhook secret must reject every delivery: %v", err)
	}
	failing, _ := github.New(h.config(), testPAT, github.Options{HTTP: h.httpClient(), WebhookSecret: func(context.Context) (string, error) { return "", ports.ErrNotFound }})
	if _, err := failing.WebhookVerify(h.ctx, hook("ping", []byte("{}"), "sha256=00")); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("a secret that cannot be resolved is an error, not a verdict: %v", err)
	}
}

func TestGithub_AC5_TicketKeyExtraction(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{[]string{"feature/FQA-123-login", "Fix login"}, "FQA-123"},
		{[]string{"main", "FQA-1 and HOS-22: both, FQA-1 again"}, "FQA-1,HOS-22"},
		{[]string{"bugfix/lower-123", "no key"}, ""},
		{[]string{"ABCDEFGHIJKLMNOP-12", "v1-2"}, ""},
		{[]string{"x_FQA-9"}, ""},
		{[]string{"(FQA-9)", "[A1-2]"}, "FQA-9,A1-2"},
	}
	for _, c := range cases {
		if got := strings.Join(github.ExtractTicketKeys(c.in...), ","); got != c.want {
			t.Errorf("ExtractTicketKeys(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	pr := common.PullRequest{Head: "feature/FQA-7-x", Title: "FQA-8 change"}
	if got := strings.Join(github.PRTicketKeys(pr), ","); got != "FQA-7,FQA-8" {
		t.Errorf("PRTicketKeys = %q", got)
	}
}

func TestGithub_AC5_PollingFallbackReportsWhatWebhooksWould(t *testing.T) {
	h := newPAT(t)
	h.addPR("feature/a", "main", "A")
	h.addPR("feature/b", "main", "B")

	evs, st, err := h.adapter.Poll(h.ctx, github.PollState{})
	if err != nil || len(evs) != 2 || evs[0].Kind != "pr_opened" || evs[0].PRID != "1" || evs[0].Ref != "feature/a" {
		t.Fatalf("first poll = %+v, %v", evs, err)
	}
	evs, st, err = h.adapter.Poll(h.ctx, st)
	if err != nil || len(evs) != 0 {
		t.Fatalf("an unchanged repo must report nothing: %+v, %v", evs, err)
	}

	h.clk.Advance(time.Minute)
	h.mu.Lock()
	h.prs[0].SHA = "ffffffffffffffffffffffffffffffffffffffff"
	h.prs[1].State = "closed"
	h.comments = append(h.comments,
		&stubComment{ID: h.newID(), Body: "/forge-qa retest", Login: "lead", Issue: 1, At: h.clk.Now()},
		&stubComment{ID: h.newID(), Body: "/forge-qa fix", Login: "lead", Issue: 2, At: h.clk.Now()},
		&stubComment{ID: h.newID(), Body: "just chatting", Login: "lead", Issue: 1, At: h.clk.Now()})
	h.mu.Unlock()
	evs, st, err = h.adapter.Poll(h.ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range evs {
		got = append(got, e.Kind+":"+e.PRID+":"+e.Command)
	}
	if strings.Join(got, " ") != "pr_updated:1: pr_closed:2: command:1:retest" {
		t.Errorf("events = %v (a command on a closed pull request is dropped)", got)
	}
	evs, _, err = h.adapter.Poll(h.ctx, st)
	if err != nil || len(evs) != 0 {
		t.Errorf("a comment is handled once: %+v, %v", evs, err)
	}
}

func TestGithub_AC5_ConfigAndFactory(t *testing.T) {
	bad := map[string]string{
		"not json":            `{`,
		"no owner":            `{"repo":"r"}`,
		"app without install": `{"owner":"o","repo":"r","appId":"1"}`,
		"install without app": `{"owner":"o","repo":"r","installationId":"1"}`,
		"relative url":        `{"owner":"o","repo":"r","baseUrl":"api.github.com"}`,
		"non http scheme":     `{"owner":"o","repo":"r","baseUrl":"ftp://x"}`,
	}
	for name, raw := range bad {
		if _, err := github.ParseConfig([]byte(raw)); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	c, err := github.ParseConfig([]byte(`{"owner":"o","repo":"r"}`))
	if err != nil || c.BaseURL != github.DefaultBaseURL || c.UsesApp() {
		t.Errorf("defaults = %+v, %v", c, err)
	}
	if _, err := github.New(github.Config{Owner: "o", Repo: "r"}, "", github.Options{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no credential err = %v", err)
	}
	if _, err := github.New(github.Config{Owner: "o", Repo: "r", AppID: "1", InstallationID: "2"}, "not a pem", github.Options{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("a garbage private key err = %v", err)
	}
	pemKey, _ := fixtureKey(t)
	escaped := strings.ReplaceAll(strings.TrimSpace(pemKey), "\n", `\n`)
	if _, err := github.New(github.Config{Owner: "o", Repo: "r", AppID: "1", InstallationID: "2"}, escaped, github.Options{}); err != nil {
		t.Errorf("a key with literal \\n (single-line secret stores) must parse: %v", err)
	}
}

func TestGithub_AC5_RegistryBuildsTheConnectorAndProbes(t *testing.T) {
	s := newStub(t)
	pemKey, _ := fixtureKey(t)
	vault := fakes.NewSecretResolver().Set("env:GH_KEY", pemKey).Set("env:GH_HOOK", testHookKey)
	cfg, _ := json.Marshal(map[string]string{
		"baseUrl": s.srv.URL, "owner": testOwner, "repo": testRepo, "appId": testAppID, "installationId": testInstall, "webhookSecretRef": "env:GH_HOOK",
	})
	store := connectors.NewMemoryStore(connectors.Row{ID: "c-gh", ProjectID: "p1", Kind: "github", Name: "gh", SecretRef: "env:GH_KEY", Config: cfg, Enabled: true})
	logs := &bytes.Buffer{}
	ctx := newCtx(logs)
	reg := connectors.NewRegistry(store, vault, connectors.WithHTTPClient(s.httpClient()), connectors.WithClock(s.clk))
	github.Register(reg, vault, s.clk)

	res, err := reg.ForProject(ctx, "p1")
	if err != nil || res.Scm == nil || len(res.Skipped) != 0 {
		t.Fatalf("ForProject = %+v, %v", res, err)
	}
	probe, err := reg.Probe(ctx, "p1", "c-gh")
	if err != nil || !probe.OK {
		t.Fatalf("probe = %+v, %v", probe, err)
	}
	body := issueCommentBody(2, "/forge-qa retest", "lead")
	ev, err := res.Scm.WebhookVerify(ctx, hook("issue_comment", body, github.Sign(testHookKey, body)))
	if err != nil || ev.Kind != "command" {
		t.Errorf("webhook through the registry = %+v, %v", ev, err)
	}
	if strings.Contains(logs.String(), "BEGIN RSA PRIVATE KEY") || strings.Contains(logs.String(), "ghs_installation_token") {
		t.Errorf("log leaks a credential:\n%s", logs.String())
	}

	noSecret := connectors.NewMemoryStore(connectors.Row{ID: "c2", ProjectID: "p1", Kind: "github", Name: "gh", Config: cfg, Enabled: true})
	reg2 := connectors.NewRegistry(noSecret, vault)
	github.Register(reg2, vault, nil)
	res2, _ := reg2.ForProject(ctx, "p1")
	if res2.Scm != nil || len(res2.Skipped) != 1 || !strings.Contains(res2.Skipped[0].Reason, "secret_ref") {
		t.Errorf("a row without secret_ref must be skipped: %+v", res2)
	}

	if err := connectors.ValidateConfig("github", cfg); err != nil {
		t.Errorf("schema rejects the App config: %v", err)
	}
	if err := connectors.ValidateConfig("github", []byte(`{"owner":"o","repo":"r","appId":7}`)); err == nil {
		t.Error("schema must reject a numeric appId")
	}
}

func TestGithub_AC5_ErrorsNeverCarryTokensOrBodies(t *testing.T) {
	h := newPAT(t)
	_, err := h.adapter.GetPR(h.ctx, "999")
	if err == nil || strings.Contains(err.Error(), testPAT) {
		t.Errorf("err = %v", err)
	}
	var ae *github.APIError
	if !errors.As(err, &ae) || ae.Status != 404 {
		t.Errorf("want an APIError 404, got %v", err)
	}
	if strings.Contains(h.logText(), testPAT) {
		t.Errorf("log carries the PAT:\n%s", h.logText())
	}
}

func hook(event string, body []byte, sig string) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/hooks/github", bytes.NewReader(body))
	if event != "" {
		r.Header.Set("X-GitHub-Event", event)
	}
	if sig != "" {
		r.Header.Set("X-Hub-Signature-256", sig)
	}
	return r
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func issueCommentBody(pr int, comment, login string) []byte {
	return mustJSON(map[string]any{
		"action":     "created",
		"issue":      map[string]any{"number": pr, "pull_request": map[string]string{"url": "https://api.github.example/pulls/1"}},
		"comment":    map[string]any{"body": comment, "user": map[string]string{"login": login}},
		"repository": map[string]string{"full_name": "ttec/shop"},
		"sender":     map[string]string{"login": login},
	})
}
