package repo

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

// localBinding binds a copy of the go-service fixture through the local_fs-style
// double, with a recording Git and a fake write-scope policy.
func localBinding(t *testing.T) (*localFS, *recordingGit, Config) {
	t.Helper()
	scm, git := newLocalFS(fixtureCopy(t)), newRecordingGit()
	cfg := Config{
		Resolver: staticResolver{repos: []Binding{{Name: "go-service", Scm: scm, Git: git, CloneURL: "file:///go-service"}}},
		Policy:   writePolicy(),
		CacheDir: t.TempDir(),
	}
	return scm, git, cfg
}

func TestRepo_AC1_TreeAndFileOverLocalFS(t *testing.T) {
	scm, _, cfg := localBinding(t)
	h := serve(t, newHandler(t, cfg), testProject)

	tree := decode[TreeResult](t, call(h, "GET", "/v1/repo/tree?path=cmd", nil), http.StatusOK)
	var dirs []string
	for _, e := range tree.Entries {
		if e.Type == "dir" {
			dirs = append(dirs, e.Path)
		}
	}
	if !slices.Equal(dirs, []string{"cmd/qa-api", "cmd/qa-worker"}) {
		t.Fatalf("cmd dirs = %v, entries %+v", dirs, tree.Entries)
	}
	if tree.Ref != "main" || tree.Path != "cmd" || tree.Repo != "go-service" {
		t.Errorf("tree header = %+v", tree)
	}
	if got := scm.refs; len(got) != 1 || got[0] != "main" {
		t.Errorf("omitted ref reached the adapter as %v, want the default branch main", got)
	}

	root := decode[TreeResult](t, call(h, "GET", "/v1/repo/tree", nil), http.StatusOK)
	names := map[string]string{}
	for _, e := range root.Entries {
		names[e.Name] = e.Type
	}
	if names["go.mod"] != "file" || names["cmd"] != "dir" || names[".forge"] != "dir" {
		t.Errorf("root entries = %v", names)
	}
	if root.Entries[0].Type != "dir" {
		t.Errorf("directories must sort first, got %+v", root.Entries[0])
	}

	file := decode[FileResult](t, call(h, "GET", "/v1/repo/file?path=go.mod", nil), http.StatusOK)
	want, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "fixtures", "qa", "go-service", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if file.Content != string(want) || file.Language != "go" || file.Binary || file.Truncated || file.Masked {
		t.Errorf("go.mod = %+v", file)
	}
	if file.Size != int64(len(want)) {
		t.Errorf("size = %d, want %d", file.Size, len(want))
	}

	for target, code := range map[string]int{
		"/v1/repo/tree?path=nope":            http.StatusNotFound,
		"/v1/repo/tree?path=../etc":          http.StatusBadRequest,
		"/v1/repo/tree?path=/etc":            http.StatusBadRequest,
		"/v1/repo/file?path=missing":         http.StatusNotFound,
		"/v1/repo/file":                      http.StatusBadRequest,
		"/v1/repo/file?path=go.mod&ref=a..b": http.StatusBadRequest,
	} {
		if rec := call(h, "GET", target, nil); rec.Code != code {
			t.Errorf("GET %s = %d, want %d (%s)", target, rec.Code, code, rec.Body.String())
		}
	}
}

func TestRepo_AC2_ProposeOutsideWriteScopeIsRefused(t *testing.T) {
	scm, git, cfg := localBinding(t)
	h := serve(t, newHandler(t, cfg), testProject)

	body := map[string]any{"paths": []map[string]string{{"path": "cmd/qa-api/main.go", "content": "package main\n"}}, "message": "touch main"}
	rec := call(h, "POST", "/v1/repo/propose", body)
	got := decode[errBody](t, rec, http.StatusUnprocessableEntity)
	if got.Code != "outside_write_scope" || got.Path != "cmd/qa-api/main.go" {
		t.Fatalf("error = %+v", got)
	}
	if n := len(scm.Scm.CallsTo("CreateBranch")); n != 0 {
		t.Errorf("CreateBranch called %d times, want none", n)
	}
	if n := len(scm.Scm.CallsTo("OpenPR")); n != 0 {
		t.Errorf("OpenPR called %d times, want none", n)
	}
	if n := len(git.CallsTo("Clone")) + len(git.CallsTo("Push")); n != 0 || len(git.commits) != 0 {
		t.Errorf("git touched: %d clone/push calls, %d commits", n, len(git.commits))
	}

	mixed := map[string]any{"paths": []map[string]string{
		{"path": "tests/api/ok_test.go", "content": "package api\n"},
		{"path": "src/x.go", "content": "package src\n"},
	}, "message": "mixed"}
	got = decode[errBody](t, call(h, "POST", "/v1/repo/propose", mixed), http.StatusUnprocessableEntity)
	if got.Code != "outside_write_scope" || got.Path != "src/x.go" || !strings.Contains(got.Message, "src/x.go") {
		t.Fatalf("mixed error = %+v", got)
	}
	if len(scm.Scm.CallsTo("CreateBranch")) != 0 {
		t.Error("one denied path must stop the whole proposal before any branch exists")
	}
}

func TestRepo_AC3_ProposeOpensPRWithTrailer(t *testing.T) {
	scm, git, cfg := localBinding(t)
	h := serve(t, newHandler(t, cfg), testProject)

	prs := decode[PRList](t, call(h, "GET", "/v1/repo/prs", nil), http.StatusOK)
	if len(prs.Items) != 0 {
		t.Fatalf("prs before = %+v", prs.Items)
	}

	content := "package api\n\nfunc TestOrdersNegative() {}\n"
	body := map[string]any{
		"paths":     []map[string]string{{"path": "tests/api/orders_test.go", "content": content}},
		"message":   "add negative case\n\nCovers the empty basket.",
		"ticketRef": "FQA-123",
	}
	res := decode[ProposeResult](t, call(h, "POST", "/v1/repo/propose", body), http.StatusCreated)
	if res.PRURL == "" || res.PRID == "" || res.Commit == "" {
		t.Fatalf("result = %+v", res)
	}
	if !strings.HasPrefix(res.Branch, "qa/propose/") || len(res.Branch) <= len("qa/propose/") {
		t.Fatalf("branch = %q", res.Branch)
	}

	created := scm.Scm.CallsTo("CreateBranch")
	if len(created) != 1 || created[0].Args[0] != res.Branch || created[0].Args[1] != "main" {
		t.Fatalf("CreateBranch calls = %+v", created)
	}
	if len(git.commits) != 1 {
		t.Fatalf("commits = %d, want 1", len(git.commits))
	}
	c := git.commits[0]
	if c.Trailers["Forge-Ticket"] != "FQA-123" || len(c.Trailers) != 1 {
		t.Errorf("trailers = %v", c.Trailers)
	}
	if !strings.HasPrefix(c.Message, "add negative case") {
		t.Errorf("commit message = %q", c.Message)
	}
	if c.Files["tests/api/orders_test.go"] != content || len(c.Files) != 1 {
		t.Errorf("committed files = %v", c.Files)
	}
	if !slices.Equal(git.pushed, []string{res.Branch}) {
		t.Errorf("pushed = %v", git.pushed)
	}
	if _, err := os.Stat(c.Dir); !os.IsNotExist(err) {
		t.Errorf("work folder %s must be removed, stat err = %v", c.Dir, err)
	}

	list := decode[PRList](t, call(h, "GET", "/v1/repo/prs", nil), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].Head != res.Branch || list.Items[0].Base != "main" || list.Items[0].Title != "add negative case" || list.Items[0].URL != res.PRURL {
		t.Fatalf("prs after propose (cache must be invalidated) = %+v", list.Items)
	}

	// Without ticketRef no trailer is written.
	body2 := map[string]any{"paths": []map[string]string{{"path": "tests/api/more_test.go", "content": "package api\n"}}, "message": "more"}
	decode[ProposeResult](t, call(h, "POST", "/v1/repo/propose", body2), http.StatusCreated)
	if len(git.commits) != 2 || len(git.commits[1].Trailers) != 0 {
		t.Errorf("second commit trailers = %v", git.commits[1].Trailers)
	}
}

func TestRepo_AC4_LargeAndBinaryFiles(t *testing.T) {
	scm := fakes.NewScm()
	big := bytes.Repeat([]byte("abcdefghi\n"), 3<<20/10+1)[:3<<20]
	exact := bytes.Repeat([]byte("x"), MaxFileBytes)
	png := append([]byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR"), bytes.Repeat([]byte{0, 1, 2, 3}, 64)...)
	scm.SetFile("main", "docs/big.txt", big).SetFile("main", "docs/exact.txt", exact).SetFile("main", "docs/logo.png", png)
	scm.SetFile("main", "docs/latin1.txt", []byte("caf\xe9 au lait\n"))
	h := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: scm}}}}), testProject)

	got := decode[FileResult](t, call(h, "GET", "/v1/repo/file?path=docs/big.txt", nil), http.StatusOK)
	if !got.Truncated || len(got.Content) != MaxFileBytes || got.Content != string(big[:MaxFileBytes]) || got.Size != int64(len(big)) || got.Binary {
		t.Errorf("3 MiB file: truncated=%v content=%d size=%d binary=%v", got.Truncated, len(got.Content), got.Size, got.Binary)
	}

	got = decode[FileResult](t, call(h, "GET", "/v1/repo/file?path=docs/exact.txt", nil), http.StatusOK)
	if got.Truncated || len(got.Content) != MaxFileBytes {
		t.Errorf("exactly 1 MiB must not be truncated: truncated=%v len=%d", got.Truncated, len(got.Content))
	}

	rec := call(h, "GET", "/v1/repo/file?path=docs/logo.png", nil)
	if strings.Contains(rec.Body.String(), `"content"`) {
		t.Errorf("binary body carries content: %s", rec.Body.String())
	}
	got = decode[FileResult](t, rec, http.StatusOK)
	if !got.Binary || got.Content != "" || got.Size != int64(len(png)) {
		t.Errorf("png = %+v", got)
	}

	got = decode[FileResult](t, call(h, "GET", "/v1/repo/file?path=docs/latin1.txt", nil), http.StatusOK)
	if !got.Binary {
		t.Error("invalid UTF-8 must be flagged binary")
	}
}

func TestRepo_AC5_BlameAndMask(t *testing.T) {
	scm, _, cfg := localBinding(t)
	if err := os.WriteFile(filepath.Join(scm.root, ".env.example"), []byte("TOKEN=abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := serve(t, newHandler(t, cfg), testProject)

	blame := decode[BlameResult](t, call(h, "GET", "/v1/repo/blame?path=go.mod", nil), http.StatusOK)
	if len(blame.Lines) == 0 || blame.Lines[0].Line != 1 || blame.Lines[0].Author != "local" {
		t.Fatalf("blame = %+v", blame)
	}

	file := decode[FileResult](t, call(h, "GET", "/v1/repo/file?path=.env.example", nil), http.StatusOK)
	if !file.Masked || file.Content != "[redacted by policy]" {
		t.Errorf("masked file = %+v", file)
	}
	if n := scm.count("GetFile"); n != 1 {
		t.Errorf("GetFile calls = %d: a masked file must not be fetched", n)
	}
	got := decode[errBody](t, call(h, "GET", "/v1/repo/blame?path=.env.example", nil), http.StatusForbidden)
	if got.Code != "masked" {
		t.Errorf("blame of masked file = %+v", got)
	}

	for _, p := range []string{"certs/server.pem", "deploy/tls.key", "a/secrets/db.txt", "secrets/x", ".env", "svc/.env.local"} {
		f := decode[FileResult](t, call(h, "GET", "/v1/repo/file?path="+url.QueryEscape(p), nil), http.StatusOK)
		if !f.Masked {
			t.Errorf("%s must be masked", p)
		}
	}
	for _, p := range []string{"env.go", "main.go", "docs/keyboard.md", "go.mod"} {
		if matchAny(DefaultMaskGlobs, p) {
			t.Errorf("%s must not be masked", p)
		}
	}

	custom := cfg
	custom.MaskGlobs = []string{"go.mod"}
	h2 := serve(t, newHandler(t, custom), testProject)
	if f := decode[FileResult](t, call(h2, "GET", "/v1/repo/file?path=go.mod", nil), http.StatusOK); !f.Masked {
		t.Error("configured maskGlobs must replace the defaults")
	}
}

func TestRepo_AC5_PullRequests(t *testing.T) {
	fake := fakes.NewScm()
	fake.SetFile("main", "src/a.go", []byte("package a\n"))
	fake.SetFile("feature", "src/a.go", []byte("package a\n")).SetFile("feature", "tests/a_test.go", []byte("package a\n"))
	ctx := context.Background()
	pr, err := fake.OpenPR(ctx, "feature", "main", "add a test", "body")
	if err != nil {
		t.Fatal(err)
	}
	rich := &richScm{Scm: fake, status: map[string]string{pr.HeadSHA: "success"}, comments: map[string][]Comment{pr.ID: {{ID: "c1", Body: "forge-qa: PASS"}}}}

	h := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: rich}}}}), testProject)
	list := decode[PRList](t, call(h, "GET", "/v1/repo/prs", nil), http.StatusOK)
	if len(list.Items) != 1 || list.Items[0].ID != pr.ID || list.Items[0].CheckStatus != "success" {
		t.Fatalf("prs = %+v", list)
	}
	detail := decode[PRDetail](t, call(h, "GET", "/v1/repo/pr/"+pr.ID, nil), http.StatusOK)
	if detail.PR.Title != "add a test" || detail.CheckStatus != "success" || len(detail.Files) != 1 || detail.Files[0].Path != "tests/a_test.go" || detail.Files[0].Status != "added" {
		t.Fatalf("pr detail = %+v", detail)
	}
	if len(detail.Comments) != 1 || detail.Comments[0].Body != "forge-qa: PASS" {
		t.Errorf("comments = %+v", detail.Comments)
	}
	if got := decode[errBody](t, call(h, "GET", "/v1/repo/pr/99", nil), http.StatusNotFound); got.Code != "not_found" {
		t.Errorf("unknown pr = %+v", got)
	}

	plain := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: fake}}}}), testProject)
	list = decode[PRList](t, call(plain, "GET", "/v1/repo/prs", nil), http.StatusOK)
	if list.Items[0].CheckStatus != "unknown" {
		t.Errorf("adapter without status support: %+v", list.Items[0])
	}
	detail = decode[PRDetail](t, call(plain, "GET", "/v1/repo/pr/"+pr.ID, nil), http.StatusOK)
	if detail.Comments == nil || len(detail.Comments) != 0 || detail.CheckStatus != "unknown" {
		t.Errorf("adapter without comment support: %+v", detail)
	}
}

func TestRepo_AC5_Search(t *testing.T) {
	scm, _, cfg := localBinding(t)
	h := serve(t, newHandler(t, cfg), testProject)

	if err := os.WriteFile(filepath.Join(scm.root, "cmd", "qa-api", "cache.go"), []byte("package main\n\n// XTRIM trims the stream\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := decode[SearchResult](t, call(h, "GET", "/v1/repo/search?q=XTRIM", nil), http.StatusOK)
	if len(res.Hits) != 1 || res.Hits[0].Path != "cmd/qa-api/cache.go" || res.Truncated {
		t.Fatalf("connector search = %+v", res)
	}
	if got := decode[errBody](t, call(h, "GET", "/v1/repo/search", nil), http.StatusBadRequest); got.Code != "bad_request" {
		t.Errorf("missing q = %+v", got)
	}

	// The connector finds nothing, so the cached shallow clone is scanned.
	cacheRoot := filepath.Join(cfg.CacheDir, testProject, "go-service")
	write := func(rel, content string) {
		t.Helper()
		full := filepath.Join(cacheRoot, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("src/a.go", "package a\n\nfunc a() { redis.XADD(); }\n// NEEDLE here\n")
	write("src/b.go", "NEEDLE one\nNEEDLE two\n")
	write(".git/HEAD", "NEEDLE in git\n")
	write("certs/server.pem", "NEEDLE in a key\n")
	write(".env", "NEEDLE=1\n")
	write("assets/blob.bin", "NEEDLE\x00binary")
	local := decode[SearchResult](t, call(h, "GET", "/v1/repo/search?q=NEEDLE", nil), http.StatusOK)
	var got []string
	for _, hit := range local.Hits {
		got = append(got, hit.Path+":"+strconv.Itoa(hit.Line)+":"+hit.Text)
	}
	want := []string{"src/a.go:4:// NEEDLE here", "src/b.go:1:NEEDLE one", "src/b.go:2:NEEDLE two"}
	if !slices.Equal(got, want) || local.Truncated {
		t.Fatalf("local scan hits = %v truncated=%v, want %v", got, local.Truncated, want)
	}

	var many strings.Builder
	for i := 0; i < 150; i++ {
		many.WriteString("HAYSTACK line\n")
	}
	write("m/one.txt", many.String())
	write("m/two.txt", many.String())
	capped := decode[SearchResult](t, call(h, "GET", "/v1/repo/search?q=HAYSTACK", nil), http.StatusOK)
	if len(capped.Hits) != MaxSearchHits || !capped.Truncated {
		t.Errorf("300 matches: %d hits truncated=%v, want %d and true", len(capped.Hits), capped.Truncated, MaxSearchHits)
	}
	write("m/exact.txt", strings.Repeat("EXACTLY\n", MaxSearchHits))
	exact := decode[SearchResult](t, call(h, "GET", "/v1/repo/search?q=EXACTLY", nil), http.StatusOK)
	if len(exact.Hits) != MaxSearchHits || exact.Truncated {
		t.Errorf("200 matches: %d hits truncated=%v, want 200 and false", len(exact.Hits), exact.Truncated)
	}
}

func TestRepo_AC5_SearchConnectorCapAndMask(t *testing.T) {
	fake := fakes.NewScm()
	for i := 0; i < MaxSearchHits+5; i++ {
		fake.SetFile("main", "src/f"+strconv.Itoa(1000+i)+".go", []byte("needle"))
	}
	fake.SetFile("main", "keys/a.pem", []byte("needle"))
	h := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: fake}}}}), testProject)
	res := decode[SearchResult](t, call(h, "GET", "/v1/repo/search?q=needle", nil), http.StatusOK)
	if len(res.Hits) != MaxSearchHits || !res.Truncated {
		t.Fatalf("hits = %d truncated=%v", len(res.Hits), res.Truncated)
	}
	for _, hit := range res.Hits {
		if strings.HasSuffix(hit.Path, ".pem") {
			t.Errorf("masked path leaked into search: %s", hit.Path)
		}
	}
}

func TestRepo_AC5_CacheIsPerRefPathAndExpiresAfter60s(t *testing.T) {
	scm, _, cfg := localBinding(t)
	clk := clock.NewFake(fakes.Epoch)
	cfg.Clock = clk
	hd := newHandler(t, cfg)
	h := serve(t, hd, testProject)

	get := func(target string) { decode[TreeResult](t, call(h, "GET", target, nil), http.StatusOK) }
	get("/v1/repo/tree?path=cmd")
	get("/v1/repo/tree?path=cmd")
	if n := scm.count("ListFiles"); n != 1 {
		t.Fatalf("second call inside 60 s: adapter calls = %d, want 1", n)
	}
	get("/v1/repo/tree?path=cmd/qa-api")
	get("/v1/repo/tree?path=cmd&ref=dev")
	if n := scm.count("ListFiles"); n != 3 {
		t.Fatalf("a different path and a different ref are separate keys: calls = %d, want 3", n)
	}
	clk.Advance(59 * time.Second)
	get("/v1/repo/tree?path=cmd")
	if n := scm.count("ListFiles"); n != 3 {
		t.Fatalf("at 59 s the entry is still fresh: calls = %d", n)
	}
	clk.Advance(2 * time.Second)
	get("/v1/repo/tree?path=cmd")
	if n := scm.count("ListFiles"); n != 4 {
		t.Fatalf("after 60 s the adapter is asked again: calls = %d, want 4", n)
	}

	hd.Invalidate(testProject, "go-service")
	get("/v1/repo/tree?path=cmd")
	if n := scm.count("ListFiles"); n != 5 {
		t.Fatalf("Invalidate must drop the repository's entries: calls = %d, want 5", n)
	}

	other := serve(t, hd, "p-other")
	decode[TreeResult](t, call(other, "GET", "/v1/repo/tree?path=cmd", nil), http.StatusOK)
	if n := scm.count("ListFiles"); n != 6 {
		t.Fatalf("projects never share cache entries: calls = %d, want 6", n)
	}

	for i := 0; i < 2; i++ {
		decode[FileResult](t, call(h, "GET", "/v1/repo/file?path=go.mod", nil), http.StatusOK)
	}
	if n := scm.count("GetFile"); n != 1 {
		t.Errorf("file reads are cached too: GetFile calls = %d", n)
	}
	if rec := call(h, "GET", "/v1/repo/file?path=missing.txt", nil); rec.Code != http.StatusNotFound {
		t.Fatal("expected 404")
	}
	call(h, "GET", "/v1/repo/file?path=missing.txt", nil)
	if n := scm.count("GetFile"); n != 3 {
		t.Errorf("errors are never cached: GetFile calls = %d, want 3", n)
	}
}

func TestRepo_AC5_MultiRepoSelection(t *testing.T) {
	a, b := fakes.NewScm().SetFile("main", "a.txt", []byte("A")), fakes.NewScm().SetFile("main", "b.txt", []byte("B"))
	cfg := Config{Resolver: staticResolver{repos: []Binding{{Name: "alpha", Scm: a}, {Name: "beta", Scm: b, DefaultBranch: "main"}}}}
	h := serve(t, newHandler(t, cfg), testProject)

	first := decode[TreeResult](t, call(h, "GET", "/v1/repo/tree", nil), http.StatusOK)
	if first.Repo != "alpha" || first.Entries[0].Name != "a.txt" {
		t.Errorf("default repo = %+v", first)
	}
	second := decode[TreeResult](t, call(h, "GET", "/v1/repo/tree?repo=beta", nil), http.StatusOK)
	if second.Repo != "beta" || second.Entries[0].Name != "b.txt" {
		t.Errorf("?repo=beta = %+v", second)
	}
	if got := decode[errBody](t, call(h, "GET", "/v1/repo/tree?repo=gamma", nil), http.StatusNotFound); got.Code != "not_found" {
		t.Errorf("unknown repo = %+v", got)
	}
}

func TestRepo_AC5_ProposeValidation(t *testing.T) {
	_, git, cfg := localBinding(t)
	h := serve(t, newHandler(t, cfg), testProject)
	ok := []map[string]string{{"path": "tests/api/a_test.go", "content": "package api\n"}}

	cases := map[string]struct {
		body any
		code int
		want string
	}{
		"no paths":        {map[string]any{"paths": []any{}, "message": "m"}, 422, "unprocessable"},
		"no message":      {map[string]any{"paths": ok, "message": "  "}, 422, "unprocessable"},
		"traversal":       {map[string]any{"paths": []map[string]string{{"path": "tests/../../etc/x", "content": ""}}, "message": "m"}, 422, "invalid_path"},
		"absolute":        {map[string]any{"paths": []map[string]string{{"path": "/tests/x_test.go", "content": ""}}, "message": "m"}, 422, "invalid_path"},
		"duplicate":       {map[string]any{"paths": []map[string]string{ok[0], ok[0]}, "message": "m"}, 422, "unprocessable"},
		"bad ticket ref":  {map[string]any{"paths": ok, "message": "m", "ticketRef": "A-1\nSigned-off-by: x"}, 422, "unprocessable"},
		"bad base":        {map[string]any{"paths": ok, "message": "m", "base": "../main"}, 422, "unprocessable"},
		"unknown field":   {map[string]any{"paths": ok, "message": "m", "extra": 1}, 400, "bad_request"},
		"malformed json":  {"{", 400, "bad_request"},
		".git is denied":  {map[string]any{"paths": []map[string]string{{"path": "tests/.git/hooks/x", "content": "x"}}, "message": "m"}, 422, "outside_write_scope"},
		"ignores project": {map[string]any{"paths": ok, "message": "m", "project_id": "p-other", "base": ""}, 201, ""},
	}
	for name, tc := range cases {
		rec := call(h, "POST", "/v1/repo/propose", tc.body)
		if rec.Code != tc.code {
			t.Errorf("%s: status %d, want %d (%s)", name, rec.Code, tc.code, rec.Body.String())
			continue
		}
		if tc.want != "" {
			if got := decode[errBody](t, rec, tc.code); got.Code != tc.want {
				t.Errorf("%s: code %q, want %q", name, got.Code, tc.want)
			}
		}
	}
	if len(git.commits) != 1 {
		t.Errorf("only the accepted proposal commits: %d commits", len(git.commits))
	}

	huge := strings.Repeat("a", MaxProposeBytes/2+1)
	two := []map[string]string{{"path": "tests/a_test.go", "content": huge}, {"path": "tests/b_test.go", "content": huge}}
	if got := decode[errBody](t, call(h, "POST", "/v1/repo/propose", map[string]any{"paths": two, "message": "m"}), http.StatusUnprocessableEntity); got.Code != "too_large" {
		t.Errorf("over 2 MiB = %+v", got)
	}
	atLimit := []map[string]string{{"path": "tests/limit_test.go", "content": strings.Repeat("a", MaxProposeBytes)}}
	decode[ProposeResult](t, call(h, "POST", "/v1/repo/propose", map[string]any{"paths": atLimit, "message": "m"}), http.StatusCreated)
}

func TestRepo_AC5_ProposeRefusesSymlinkEscape(t *testing.T) {
	_, git, cfg := localBinding(t)
	outside := t.TempDir()
	git.afterClo = func(dir string) {
		if err := os.MkdirAll(filepath.Join(dir, "tests"), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "tests", "link")); err != nil {
			t.Fatal(err)
		}
	}
	h := serve(t, newHandler(t, cfg), testProject)
	body := map[string]any{"paths": []map[string]string{{"path": "tests/link/evil_test.go", "content": "package x\n"}}, "message": "m"}
	got := decode[errBody](t, call(h, "POST", "/v1/repo/propose", body), http.StatusUnprocessableEntity)
	if got.Code != "outside_write_scope" || got.Path != "tests/link/evil_test.go" {
		t.Fatalf("error = %+v", got)
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Errorf("a file was written outside the clone: %v", entries)
	}
	if len(git.commits) != 0 || len(git.pushed) != 0 {
		t.Error("nothing may be committed or pushed")
	}
}

func TestRepo_AC5_ServiceAvailability(t *testing.T) {
	ok := []map[string]string{{"path": "tests/a_test.go", "content": "package a\n"}}
	propose := map[string]any{"paths": ok, "message": "m"}
	scm := fakes.NewScm()

	t.Run("no project", func(t *testing.T) {
		h := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: scm}}}}), "")
		if rec := call(h, "GET", "/v1/repo/tree", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("status = %d", rec.Code)
		}
	})
	t.Run("no resolver", func(t *testing.T) {
		h := serve(t, newHandler(t, Config{}), testProject)
		for _, target := range []string{"/v1/repo/tree", "/v1/repo/prs", "/v1/repo/search?q=x"} {
			if got := decode[errBody](t, call(h, "GET", target, nil), http.StatusServiceUnavailable); got.Code != "repo_unavailable" {
				t.Errorf("%s: %+v", target, got)
			}
		}
		if rec := call(h, "POST", "/v1/repo/propose", propose); rec.Code != http.StatusServiceUnavailable {
			t.Errorf("propose status = %d", rec.Code)
		}
	})
	t.Run("no repository bound", func(t *testing.T) {
		h := serve(t, newHandler(t, Config{Resolver: staticResolver{}}), testProject)
		if rec := call(h, "GET", "/v1/repo/tree", nil); rec.Code != http.StatusNotFound {
			t.Errorf("status = %d", rec.Code)
		}
	})
	t.Run("resolver fails", func(t *testing.T) {
		h := serve(t, newHandler(t, Config{Resolver: staticResolver{err: context.DeadlineExceeded}}), testProject)
		rec := call(h, "GET", "/v1/repo/tree", nil)
		if got := decode[errBody](t, rec, http.StatusServiceUnavailable); strings.Contains(got.Message, "deadline") {
			t.Errorf("internal error text leaked: %q", got.Message)
		}
	})
	t.Run("no policy", func(t *testing.T) {
		h := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: scm, Git: newRecordingGit(), CloneURL: "u"}}}}), testProject)
		got := decode[errBody](t, call(h, "POST", "/v1/repo/propose", propose), http.StatusServiceUnavailable)
		if got.Code != "policy_unavailable" || len(scm.CallsTo("CreateBranch")) != 0 {
			t.Errorf("no policy must fail closed: %+v", got)
		}
	})
	t.Run("policy error fails closed", func(t *testing.T) {
		pol := writePolicy()
		pol.FailWith("Evaluate", context.DeadlineExceeded)
		h := serve(t, newHandler(t, Config{Policy: pol, Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: scm, Git: newRecordingGit(), CloneURL: "u"}}}}), testProject)
		got := decode[errBody](t, call(h, "POST", "/v1/repo/propose", propose), http.StatusServiceUnavailable)
		if got.Code != "policy_unavailable" || len(scm.CallsTo("CreateBranch")) != 0 {
			t.Errorf("policy error = %+v", got)
		}
	})
	t.Run("repository without git takes no proposals", func(t *testing.T) {
		h := serve(t, newHandler(t, Config{Policy: writePolicy(), Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: scm}}}}), testProject)
		got := decode[errBody](t, call(h, "POST", "/v1/repo/propose", propose), http.StatusServiceUnavailable)
		if got.Code != "repo_unavailable" || len(scm.CallsTo("CreateBranch")) != 0 {
			t.Errorf("no git = %+v", got)
		}
	})
	t.Run("host failure is a generic 502", func(t *testing.T) {
		bad := fakes.NewScm()
		bad.FailWith("ListFiles", context.DeadlineExceeded)
		h := serve(t, newHandler(t, Config{Resolver: staticResolver{repos: []Binding{{Name: "r", Scm: bad}}}}), testProject)
		got := decode[errBody](t, call(h, "GET", "/v1/repo/tree", nil), http.StatusBadGateway)
		if got.Code != "scm_unavailable" || strings.Contains(got.Message, "deadline") {
			t.Errorf("host failure = %+v", got)
		}
	})
}

func TestRepo_CacheDirFromEnv(t *testing.T) {
	env := map[string]string{}
	get := func(k string) string { return env[k] }
	if got := CacheDirFromEnv(get); got != "/var/lib/forge-qa/repos" {
		t.Errorf("default = %q", got)
	}
	env[EnvCacheDir] = "/tmp/x"
	if got := CacheDirFromEnv(get); got != "/tmp/x" {
		t.Errorf("set = %q", got)
	}
}
