package repo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestRepo_AC1_treeAndFileOverLocalFS(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))

	tree := decode[TreeResponse](t, e.get("/v1/repo/tree?path=cmd"), http.StatusOK)
	if tree.Ref != "main" || tree.Path != "cmd" {
		t.Fatalf("ref/path = %q/%q, want the default branch and cmd", tree.Ref, tree.Path)
	}
	got := map[string]string{}
	for _, en := range tree.Entries {
		got[en.Name] = en.Type
	}
	if len(got) != 2 || got["api"] != "dir" || got["worker"] != "dir" {
		t.Fatalf("entries = %v, want api and worker as dir", tree.Entries)
	}

	file := decode[FileResponse](t, e.get("/v1/repo/file?path=go.mod"), http.StatusOK)
	if file.Language != "go" || !strings.HasPrefix(file.Content, "module example.test/svc") || file.Binary || file.Truncated {
		t.Fatalf("file = %+v, want go.mod content with language go", file)
	}

	root := decode[TreeResponse](t, e.get("/v1/repo/tree"), http.StatusOK)
	types := map[string]string{}
	for _, en := range root.Entries {
		types[en.Name] = en.Type
	}
	if types["cmd"] != "dir" || types["go.mod"] != "file" {
		t.Fatalf("root entries = %v", root.Entries)
	}
}

func TestRepo_AC2_proposeOutsideScopeIsRefused(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))

	rec := e.post("/v1/repo/propose", ProposeRequest{
		Paths:   []File{{Path: "cmd/qa-api/main.go", Content: "package main\n"}},
		Message: "touch main",
	})
	body := decode[apiError](t, rec, http.StatusUnprocessableEntity)
	if body.Code != "outside_write_scope" || body.Path != "cmd/qa-api/main.go" {
		t.Fatalf("body = %+v, want outside_write_scope naming cmd/qa-api/main.go", body)
	}
	if n := len(e.scm.CallsTo("CreateBranch")); n != 0 {
		t.Errorf("CreateBranch called %d times, want 0", n)
	}
	if n := len(e.scm.CallsTo("OpenPR")); n != 0 {
		t.Errorf("OpenPR called %d times, want 0", n)
	}
	if n := len(e.writer.all()); n != 0 {
		t.Errorf("%d commits recorded, want none", n)
	}
}

func TestRepo_AC3_proposeOpensPRWithTrailer(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))

	rec := e.post("/v1/repo/propose", ProposeRequest{
		Paths:     []File{{Path: "tests/api/orders_test.go", Content: "package api\n"}},
		Message:   "add negative case\n\nCovers the empty order.",
		TicketRef: "FQA-77",
	})
	res := decode[ProposeResponse](t, rec, http.StatusCreated)
	if res.PRURL == "" {
		t.Fatalf("response = %+v, want a prUrl", res)
	}
	if !strings.HasPrefix(res.Branch, "qa/propose/") || len(res.Branch) == len("qa/propose/") {
		t.Fatalf("branch = %q, want qa/propose/<id>", res.Branch)
	}

	commits := e.writer.all()
	if len(commits) != 1 {
		t.Fatalf("%d commits, want exactly one", len(commits))
	}
	c := commits[0]
	if c.Branch != res.Branch || c.Trailers["Forge-Ticket"] != "FQA-77" || len(c.Files) != 1 {
		t.Fatalf("commit = %+v", c)
	}
	if got, err := e.scm.GetFile(context.Background(), res.Branch, "tests/api/orders_test.go"); err != nil || string(got) != "package api\n" {
		t.Fatalf("branch file = %q, %v", got, err)
	}
	prs, _ := e.scm.ListPRs(context.Background())
	if len(prs) != 1 || prs[0].Head != res.Branch || prs[0].Base != "main" || prs[0].Title != "add negative case" || prs[0].URL != res.PRURL {
		t.Fatalf("prs = %+v", prs)
	}

	// Without ticketRef no trailer is written.
	rec = e.post("/v1/repo/propose", ProposeRequest{
		Paths:   []File{{Path: "pkg/orders/orders_test.go", Content: "package orders\n"}},
		Message: "second",
	})
	decode[ProposeResponse](t, rec, http.StatusCreated)
	if last := e.writer.all()[1]; len(last.Trailers) != 0 {
		t.Fatalf("trailers = %v, want none without ticketRef", last.Trailers)
	}
}

func TestRepo_AC4_largeFileTruncatedAndBinaryFlagged(t *testing.T) {
	big := strings.Repeat("0123456789abcdef", (3<<20)/16)
	png := string([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0, 0, 0, 0x0D, 'I', 'H', 'D', 'R'})
	e := newEnv(t, fixture(t, map[string]string{"big.txt": big, "logo.png": png}))

	f := decode[FileResponse](t, e.get("/v1/repo/file?path=big.txt"), http.StatusOK)
	if !f.Truncated || len(f.Content) != MaxFileBytes || f.Size != int64(len(big)) || f.Binary {
		t.Fatalf("big: truncated=%v len=%d size=%d binary=%v", f.Truncated, len(f.Content), f.Size, f.Binary)
	}
	if f.Content != big[:MaxFileBytes] {
		t.Fatal("content is not the first 1 MiB")
	}

	p := decode[FileResponse](t, e.get("/v1/repo/file?path=logo.png"), http.StatusOK)
	if !p.Binary || p.Content != "" || p.Truncated {
		t.Fatalf("png = %+v, want binary with no content", p)
	}
}

func TestRepo_AC5_blame(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))
	b := decode[BlameResponse](t, e.get("/v1/repo/blame?path=cmd/api/main.go"), http.StatusOK)
	if len(b.Lines) != 3 || b.Lines[0].Line != 1 || b.Lines[0].Author != "local" {
		t.Fatalf("blame = %+v", b)
	}
	if rec := e.get("/v1/repo/blame?path=missing.go"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing file: status %d, want 404", rec.Code)
	}
	if rec := e.get("/v1/repo/blame"); rec.Code != http.StatusBadRequest {
		t.Fatalf("no path: status %d, want 400", rec.Code)
	}
}

func TestRepo_AC5_prsAndPRDetail(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))
	ctx := context.Background()
	e.scm.SetFile("main", "a.txt", []byte("a\n"))
	e.scm.SetFile("feature", "a.txt", []byte("a\n"))
	e.scm.SetFile("feature", "b.txt", []byte("b\n"))
	pr, err := e.scm.OpenPR(ctx, "feature", "main", "Add b", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.scm.SetStatus(ctx, pr.HeadSHA, "forge-qa", "success", "", ""); err != nil {
		t.Fatal(err)
	}
	e.repo.Meta = staticMeta{scm: e.scm, comments: map[string][]PRComment{pr.ID: {{ID: "c1", Body: "forge-qa: pass"}}}}
	e.mount(newResolver(e.repo))

	list := decode[PRListResponse](t, e.get("/v1/repo/prs"), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].ID != pr.ID || list.Items[0].CheckStatus != "success" {
		t.Fatalf("prs = %+v, want the open PR with check status success", list)
	}

	d := decode[PRDetailResponse](t, e.get("/v1/repo/pr/"+pr.ID), http.StatusOK)
	if d.PR.Title != "Add b" || len(d.Files) != 1 || d.Files[0].Path != "b.txt" || d.Files[0].Status != "added" {
		t.Fatalf("detail = %+v", d)
	}
	if len(d.Comments) != 1 || d.Comments[0].Body != "forge-qa: pass" {
		t.Fatalf("comments = %+v", d.Comments)
	}
	if rec := e.get("/v1/repo/pr/999"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown pr: status %d, want 404", rec.Code)
	}
}

func TestRepo_AC5_prWithoutStatusReportsNone(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))
	e.scm.SetFile("feature", "b.txt", []byte("b\n"))
	if _, err := e.scm.OpenPR(context.Background(), "feature", "main", "Add b", ""); err != nil {
		t.Fatal(err)
	}
	list := decode[PRListResponse](t, e.get("/v1/repo/prs"), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].CheckStatus != "none" {
		t.Fatalf("prs = %+v, want checkStatus none", list)
	}
}

func TestRepo_AC5_searchCapsHitsAndHidesMaskedFiles(t *testing.T) {
	files := map[string]string{"secrets/.env": "TOKEN=needle\n", "keys/server.pem": "needle\n", "docs/private/notes.md": "needle\n", "main.go": "needle\n"}
	for i := 0; i < MaxSearchHits+5; i++ {
		files[fmt.Sprintf("many/f%03d.txt", i)] = "needle\n"
	}
	e := newEnv(t, fixture(t, files), withRepo(func(r *Repo) { r.MaskGlobs = []string{"docs/private/**"} }))

	res := decode[SearchResponse](t, e.get("/v1/repo/search?q=needle"), http.StatusOK)
	if len(res.Items) != MaxSearchHits || !res.Truncated {
		t.Fatalf("hits = %d truncated=%v, want %d and truncated", len(res.Items), res.Truncated, MaxSearchHits)
	}
	for _, h := range res.Items {
		if strings.HasSuffix(h.Path, ".env") || strings.HasSuffix(h.Path, ".pem") || strings.HasPrefix(h.Path, "docs/private/") {
			t.Fatalf("masked path %q in search results", h.Path)
		}
	}

	few := decode[SearchResponse](t, e.get("/v1/repo/search?q=TOKEN"), http.StatusOK)
	if len(few.Items) != 0 || few.Truncated {
		t.Fatalf("search for a secret = %+v, want no hits", few)
	}
	if rec := e.get("/v1/repo/search"); rec.Code != http.StatusBadRequest {
		t.Fatalf("no q: status %d, want 400", rec.Code)
	}
}

type fixedSearcher struct{ hits []Hit }

func (f fixedSearcher) Search(_ context.Context, _ string, limit int) ([]Hit, error) {
	return f.hits[:min(len(f.hits), limit)], nil
}

func TestRepo_AC5_searchTruncatedWhenMaskingDropsTheExtraHit(t *testing.T) {
	hits := make([]Hit, 0, MaxSearchHits+1)
	for i := 0; i < MaxSearchHits; i++ {
		hits = append(hits, Hit{Path: fmt.Sprintf("many/f%03d.txt", i), Line: 1})
	}
	hits = append(hits, Hit{Path: "secrets/.env", Line: 1})
	e := newEnv(t, goServiceFixture(t), withRepo(func(r *Repo) { r.Searcher = fixedSearcher{hits: hits} }))

	res := decode[SearchResponse](t, e.get("/v1/repo/search?q=needle"), http.StatusOK)
	if len(res.Items) != MaxSearchHits || !res.Truncated {
		t.Fatalf("hits = %d truncated=%v, want %d and truncated when the backend returned %d", len(res.Items), res.Truncated, MaxSearchHits, len(hits))
	}

	e = newEnv(t, goServiceFixture(t), withRepo(func(r *Repo) { r.Searcher = fixedSearcher{hits: hits[:MaxSearchHits]} }))
	exact := decode[SearchResponse](t, e.get("/v1/repo/search?q=needle"), http.StatusOK)
	if len(exact.Items) != MaxSearchHits || exact.Truncated {
		t.Fatalf("exactly the cap: hits = %d truncated=%v, want %d and not truncated", len(exact.Items), exact.Truncated, MaxSearchHits)
	}
}

func TestRepo_AC5_searchPrefersTheRepoSearcher(t *testing.T) {
	e := newEnv(t, goServiceFixture(t), withRepo(func(r *Repo) {
		r.Searcher = fixedSearcher{hits: []Hit{{Path: "pkg/orders/orders.go", Line: 3, Snippet: "func Total"}}}
	}))
	res := decode[SearchResponse](t, e.get("/v1/repo/search?q=Total"), http.StatusOK)
	if len(res.Items) != 1 || res.Items[0].Line != 3 || res.Items[0].Snippet != "func Total" {
		t.Fatalf("items = %+v", res.Items)
	}
}

func TestRepo_AC5_maskedFilesAreRedacted(t *testing.T) {
	e := newEnv(t, fixture(t, map[string]string{".env": "TOKEN=abc\n", "deploy/key.pem": "-----BEGIN-----\n", "conf/local.yaml": "password: x\n", "ok.txt": "fine\n"}),
		withRepo(func(r *Repo) { r.MaskGlobs = []string{"conf/*.yaml"} }))
	for _, p := range []string{".env", "deploy/key.pem", "conf/local.yaml"} {
		f := decode[FileResponse](t, e.get("/v1/repo/file?path="+p), http.StatusOK)
		if !f.Redacted || f.Content != "[redacted by policy]" {
			t.Errorf("%s: %+v, want redacted", p, f)
		}
	}
	if f := decode[FileResponse](t, e.get("/v1/repo/file?path=ok.txt"), http.StatusOK); f.Redacted || f.Content != "fine\n" {
		t.Fatalf("ok.txt = %+v", f)
	}
}

func TestRepo_AC5_proposeScopeCases(t *testing.T) {
	t.Run("one denied path refuses the whole proposal", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t))
		rec := e.post("/v1/repo/propose", ProposeRequest{
			Paths:   []File{{Path: "tests/a_test.go", Content: "x"}, {Path: "pkg/orders/orders.go", Content: "y"}},
			Message: "m",
		})
		body := decode[apiError](t, rec, http.StatusUnprocessableEntity)
		if body.Code != "outside_write_scope" || body.Path != "pkg/orders/orders.go" || len(body.Reasons) == 0 {
			t.Fatalf("body = %+v", body)
		}
		if len(e.scm.CallsTo("CreateBranch")) != 0 || len(e.writer.all()) != 0 {
			t.Fatal("something was written for a refused proposal")
		}
	})
	t.Run("unsafe paths are outside the scope", func(t *testing.T) {
		for _, p := range []string{"../etc/passwd", "/abs/x_test.go", "tests/../cmd/main.go", "tests//a_test.go", "tests\\a_test.go", "tests/"} {
			e := newEnv(t, goServiceFixture(t))
			rec := e.post("/v1/repo/propose", ProposeRequest{Paths: []File{{Path: p, Content: "x"}}, Message: "m"})
			body := decode[apiError](t, rec, http.StatusUnprocessableEntity)
			if body.Code != "outside_write_scope" || body.Path != p {
				t.Errorf("%q: body = %+v", p, body)
			}
			if len(e.scm.CallsTo("CreateBranch")) != 0 {
				t.Errorf("%q: a branch was created", p)
			}
		}
	})
	t.Run("no policy means no writes", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t), withRepo(func(r *Repo) { r.Policy = nil }))
		rec := e.post("/v1/repo/propose", ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: "x"}}, Message: "m"})
		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status %d, want 422", rec.Code)
		}
	})
	t.Run("a failing policy fails closed", func(t *testing.T) {
		pol := &failingPolicy{}
		e := newEnv(t, goServiceFixture(t), withRepo(func(r *Repo) { r.Policy = pol }))
		rec := e.post("/v1/repo/propose", ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: "x"}}, Message: "m"})
		if rec.Code != http.StatusInternalServerError || len(e.scm.CallsTo("CreateBranch")) != 0 {
			t.Fatalf("status %d, branches %d; want 500 and none", rec.Code, len(e.scm.CallsTo("CreateBranch")))
		}
	})
	t.Run("a custom base is branched from", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t))
		e.scm.SetFile("develop", "x.txt", []byte("x"))
		rec := e.post("/v1/repo/propose", ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: "x"}}, Message: "m", Base: "develop"})
		res := decode[ProposeResponse](t, rec, http.StatusCreated)
		if got, err := e.scm.GetFile(context.Background(), res.Branch, "x.txt"); err != nil || string(got) != "x" {
			t.Fatalf("branch lacks the develop file: %q, %v", got, err)
		}
	})
}

type failingPolicy struct{}

func (failingPolicy) Evaluate(context.Context, common.PolicyInput) (common.PolicyDecision, error) {
	return common.PolicyDecision{Reasons: []string{"policy_error"}}, errors.New("engine down")
}

func TestRepo_AC5_proposeValidation(t *testing.T) {
	big := strings.Repeat("a", MaxProposeBytes/2+1)
	cases := []struct {
		name string
		req  ProposeRequest
		want int
	}{
		{"no paths", ProposeRequest{Message: "m"}, http.StatusBadRequest},
		{"no message", ProposeRequest{Paths: []File{{Path: "tests/a_test.go"}}}, http.StatusBadRequest},
		{"duplicate path", ProposeRequest{Paths: []File{{Path: "tests/a_test.go"}, {Path: "tests/a_test.go"}}, Message: "m"}, http.StatusBadRequest},
		{"ticketRef with a newline", ProposeRequest{Paths: []File{{Path: "tests/a_test.go"}}, Message: "m", TicketRef: "FQA-1\nSigned-off-by: x"}, http.StatusBadRequest},
		{"over 2 MiB in total", ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: big}, {Path: "tests/b_test.go", Content: big}}, Message: "m"}, http.StatusRequestEntityTooLarge},
		{"exactly 2 MiB", ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: big[:MaxProposeBytes/2]}, {Path: "tests/b_test.go", Content: big[:MaxProposeBytes/2]}}, Message: "m"}, http.StatusCreated},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, goServiceFixture(t))
			if rec := e.post("/v1/repo/propose", tc.req); rec.Code != tc.want {
				t.Fatalf("status %d, want %d; body %.200s", rec.Code, tc.want, rec.Body)
			}
			if tc.want != http.StatusCreated && len(e.scm.CallsTo("CreateBranch")) != 0 {
				t.Fatal("a branch was created for a refused proposal")
			}
		})
	}
	t.Run("unknown fields and bad json", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t))
		if rec := e.do(http.MethodPost, "/v1/repo/propose", `{"paths":[],"message":"m","force":true}`); rec.Code != http.StatusBadRequest {
			t.Fatalf("unknown field: status %d", rec.Code)
		}
		if rec := e.do(http.MethodPost, "/v1/repo/propose", `{`); rec.Code != http.StatusBadRequest {
			t.Fatalf("bad json: status %d", rec.Code)
		}
	})
}

func TestRepo_AC5_proposeFailuresMapToStatuses(t *testing.T) {
	req := ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: "x"}}, Message: "m"}
	t.Run("unknown base is 404", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t))
		r := req
		r.Base = "nope"
		if rec := e.post("/v1/repo/propose", r); rec.Code != http.StatusNotFound {
			t.Fatalf("status %d, want 404", rec.Code)
		}
	})
	t.Run("commit failure is 502", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t))
		e.writer.err = errors.New("push rejected")
		rec := e.post("/v1/repo/propose", req)
		body := decode[apiError](t, rec, http.StatusBadGateway)
		if body.Code != "scm_unavailable" || strings.Contains(rec.Body.String(), "push rejected") {
			t.Fatalf("body = %s", rec.Body)
		}
	})
	t.Run("no writer is 503", func(t *testing.T) {
		e := newEnv(t, goServiceFixture(t), withRepo(func(r *Repo) { r.Writer = nil }))
		if rec := e.post("/v1/repo/propose", req); rec.Code != http.StatusServiceUnavailable || len(e.scm.CallsTo("CreateBranch")) != 0 {
			t.Fatalf("status %d", rec.Code)
		}
	})
}

func TestRepo_AC5_readsAreCachedForSixtySeconds(t *testing.T) {
	root := fixture(t, map[string]string{"a.txt": "one\n"})
	e := newEnv(t, root)
	read := func() string {
		return decode[FileResponse](t, e.get("/v1/repo/file?path=a.txt"), http.StatusOK).Content
	}

	if read() != "one\n" {
		t.Fatal("first read")
	}
	writeFile(t, root, "a.txt", "two\n")
	e.clock.t = e.clock.t.Add(59 * time.Second)
	if got := read(); got != "one\n" {
		t.Fatalf("read at 59s = %q, want the cached content", got)
	}
	if n := len(e.scm.CallsTo("GetFile")); n != 0 {
		t.Fatalf("fake Scm saw %d GetFile calls", n)
	}
	e.clock.t = e.clock.t.Add(2 * time.Second)
	if got := read(); got != "two\n" {
		t.Fatalf("read at 61s = %q, want fresh content", got)
	}
}

func TestRepo_AC5_cacheIsPerRefAndPath(t *testing.T) {
	e := newEnv(t, fixture(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"}))
	a := decode[FileResponse](t, e.get("/v1/repo/file?path=a.txt"), http.StatusOK)
	b := decode[FileResponse](t, e.get("/v1/repo/file?path=b.txt"), http.StatusOK)
	if a.Content != "a\n" || b.Content != "b\n" {
		t.Fatalf("a=%q b=%q", a.Content, b.Content)
	}
	if rec := e.get("/v1/repo/file?path=gone.txt"); rec.Code != http.StatusNotFound {
		t.Fatalf("status %d", rec.Code)
	}
	if rec := e.get("/v1/repo/file?path=gone.txt"); rec.Code != http.StatusNotFound {
		t.Fatalf("an error must not be cached, got %d", rec.Code)
	}
}

func TestRepo_AC5_proposeRefreshesCachedPRList(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))
	if n := len(decode[PRListResponse](t, e.get("/v1/repo/prs"), http.StatusOK).Items); n != 0 {
		t.Fatalf("%d prs before", n)
	}
	decode[ProposeResponse](t, e.post("/v1/repo/propose", ProposeRequest{Paths: []File{{Path: "tests/a_test.go", Content: "x"}}, Message: "m"}), http.StatusCreated)
	if n := len(decode[PRListResponse](t, e.get("/v1/repo/prs"), http.StatusOK).Items); n != 1 {
		t.Fatalf("%d prs after a proposal, want 1", n)
	}
}

func TestRepo_AC5_multiRepoSelectionAndResolverErrors(t *testing.T) {
	e := newEnv(t, fixture(t, map[string]string{"a.txt": "svc\n"}))
	other := Repo{Name: "web", DefaultBranch: "trunk", Scm: &dirScm{Scm: e.scm, root: fixture(t, map[string]string{"a.txt": "web\n"})}}
	e.mount(newResolver(e.repo, other))

	if f := decode[FileResponse](t, e.get("/v1/repo/file?path=a.txt"), http.StatusOK); f.Content != "svc\n" || f.Repo != "svc" {
		t.Fatalf("default repo = %+v, want the first", f)
	}
	f := decode[FileResponse](t, e.get("/v1/repo/file?path=a.txt&repo=web"), http.StatusOK)
	if f.Content != "web\n" || f.Repo != "web" || f.Ref != "trunk" {
		t.Fatalf("?repo=web = %+v", f)
	}
	if rec := e.get("/v1/repo/file?path=a.txt&repo=nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown repo: status %d, want 404", rec.Code)
	}
}

func TestRepo_AC5_requestPreconditions(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))
	for _, p := range []string{"../x", "/etc/passwd", "a\\b", "cmd/../../x"} {
		if rec := e.get("/v1/repo/file?path=" + strings.ReplaceAll(p, "\\", "%5C")); rec.Code != http.StatusBadRequest {
			t.Errorf("path %q: status %d, want 400", p, rec.Code)
		}
	}
	if rec := e.get("/v1/repo/file"); rec.Code != http.StatusBadRequest {
		t.Errorf("file without path: status %d, want 400", rec.Code)
	}

	claims := func(context.Context) (common.Claims, bool) { return common.Claims{TenantID: "t1"}, true }
	project := func(context.Context) string { return testProject }
	for name, tc := range map[string]struct {
		cfg  Config
		want int
	}{
		"no claims":  {Config{Repos: newResolver(e.repo), Project: project, Claims: func(context.Context) (common.Claims, bool) { return common.Claims{}, false }}, http.StatusUnauthorized},
		"no project": {Config{Repos: newResolver(e.repo), Claims: claims, Project: func(context.Context) string { return "" }}, http.StatusBadRequest},
	} {
		if rec := (&env{t: t, h: mountOnly(tc.cfg)}).get("/v1/repo/tree"); rec.Code != tc.want {
			t.Errorf("%s: status %d, want %d", name, rec.Code, tc.want)
		}
	}

	unconfigured := &env{t: t, h: mountOnly(Config{Claims: claims, Project: project})}
	rec := unconfigured.get("/v1/repo/tree")
	if body := decode[apiError](t, rec, http.StatusServiceUnavailable); body.Code != "repo_unavailable" {
		t.Fatalf("body = %+v", body)
	}
}

func TestRepo_AC5_scmFailureIsA502WithoutDetails(t *testing.T) {
	e := newEnv(t, goServiceFixture(t))
	e.scm.FailWith("ListPRs", errors.New("dial tcp 10.0.0.1: token=abc"))
	rec := e.get("/v1/repo/prs")
	body := decode[apiError](t, rec, http.StatusBadGateway)
	if body.Code != "scm_unavailable" || strings.Contains(rec.Body.String(), "token=abc") {
		t.Fatalf("body = %s", rec.Body)
	}
	e.scm.ClearFailures()
	e.scm.FailWith("GetPR", fmt.Errorf("wrapped: %w", ports.ErrInvalid))
	if rec := e.get("/v1/repo/pr/1"); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid argument: status %d, want 400", rec.Code)
	}
}

func TestRepo_AC5_helpers(t *testing.T) {
	t.Run("glob", func(t *testing.T) {
		cases := []struct {
			glob, name string
			want       bool
		}{
			{".env", "app/.env", true},
			{".env.*", ".env.local", true},
			{"*.pem", "a/b/c.pem", true},
			{"*.pem", "a/b/c.pem.txt", false},
			{"conf/*.yaml", "conf/a.yaml", true},
			{"conf/*.yaml", "conf/sub/a.yaml", false},
			{"secrets/**", "secrets/a/b", true},
			{"**/secret.txt", "secret.txt", true},
			{"**/secret.txt", "a/b/secret.txt", true},
			{"a?c", "abc", true},
			{"", "abc", false},
		}
		for _, c := range cases {
			if got := matchGlob(c.glob, c.name); got != c.want {
				t.Errorf("matchGlob(%q, %q) = %v, want %v", c.glob, c.name, got, c.want)
			}
		}
	})
	t.Run("language", func(t *testing.T) {
		for name, want := range map[string]string{"go.mod": "go", "a/b.GO": "go", "x.tsx": "typescript", "Makefile": "make", "Dockerfile": "dockerfile", "unknown.xyz": ""} {
			if got := guessLanguage(name); got != want {
				t.Errorf("guessLanguage(%q) = %q, want %q", name, got, want)
			}
		}
	})
	t.Run("truncation keeps whole runes", func(t *testing.T) {
		in := []byte(strings.Repeat("é", 10))
		out := truncateUTF8(in, 5)
		if string(out) != "éé" {
			t.Fatalf("truncateUTF8 = %q, want two whole runes", out)
		}
		if got := truncateUTF8([]byte("abc"), 5); string(got) != "abc" {
			t.Fatalf("short input changed: %q", got)
		}
	})
	t.Run("binary detection", func(t *testing.T) {
		if looksBinary([]byte("plain text é\n")) || !looksBinary([]byte{0xff, 0xfe, 0x01}) || !looksBinary(bytes.Repeat([]byte{0}, 4)) {
			t.Fatal("looksBinary misclassified")
		}
	})
	t.Run("cache dir", func(t *testing.T) {
		if got := CacheDir(func(string) string { return "" }); got != "/var/lib/forge-qa/repos" {
			t.Fatalf("default = %q", got)
		}
		if got := CacheDir(func(k string) string { return map[string]string{"QA_REPO_CACHE_DIR": "/data/r"}[k] }); got != "/data/r" {
			t.Fatalf("set = %q", got)
		}
	})
}
