package github_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/github"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const (
	testOwner   = "ttec"
	testRepo    = "shop"
	testAppID   = "424242"
	testInstall = "9001"
	testPAT     = "ghp_fixture_personal_access_token"
	testHookKey = "fixture-webhook-secret"
	headSHA     = "0123456789abcdef0123456789abcdef01234567"
)

var (
	keyOnce sync.Once
	keyPEM  string
	keyPub  *rsa.PublicKey
)

// fixtureKey is an RSA key generated for the test binary; nothing key shaped is
// committed to the repository.
func fixtureKey(t testing.TB) (string, *rsa.PublicKey) {
	t.Helper()
	keyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
		keyPub = &k.PublicKey
	})
	return keyPEM, keyPub
}

type stubPR struct {
	Number int
	Title  string
	Head   string
	Base   string
	SHA    string
	State  string
	Merged bool
}

type stubComment struct {
	ID    int64
	Body  string
	Login string
	Issue int
	At    time.Time
}

type stubCheck struct {
	ID   int64
	Body map[string]any
}

// stub is an in-process GitHub: a repository with files, branches, pull
// requests, comments, check runs, commit statuses, installation tokens and
// code search.
type stub struct {
	t   *testing.T
	clk *clock.Fake
	srv *httptest.Server

	mu         sync.Mutex
	pub        *rsa.PublicKey
	tokenTTL   time.Duration
	mints      int
	jwtClaims  []map[string]any
	valid      map[string]bool
	files      map[string]string
	branches   map[string]string
	prs        []*stubPR
	comments   []*stubComment
	checks     []*stubCheck
	statuses   []map[string]any
	reviews    map[int][]map[string]any
	nextID     int64
	checks403  bool
	searchHits []string
	searchRL   int
	reqs       []string
	patch      string
	blame      string
	compare    []map[string]any
}

func newStub(t *testing.T) *stub {
	t.Helper()
	_, pub := fixtureKey(t)
	s := &stub{
		t:        t,
		clk:      clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
		pub:      pub,
		tokenTTL: time.Hour,
		valid:    map[string]bool{testPAT: true},
		files:    map[string]string{},
		branches: map[string]string{"main": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		reviews:  map[int][]map[string]any{},
		nextID:   1000,
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /app/installations/{id}/access_tokens", s.mintToken)
	mux.HandleFunc("GET /repos/ttec/shop", s.authed(s.getRepo))
	mux.HandleFunc("GET /repos/ttec/shop/contents", s.authed(s.contents))
	mux.HandleFunc("GET /repos/ttec/shop/contents/{path...}", s.authed(s.contents))
	mux.HandleFunc("POST /graphql", s.authed(s.graphql))
	mux.HandleFunc("GET /repos/ttec/shop/compare/{spec...}", s.authed(s.compareHandler))
	mux.HandleFunc("GET /repos/ttec/shop/pulls", s.authed(s.listPulls))
	mux.HandleFunc("POST /repos/ttec/shop/pulls", s.authed(s.createPull))
	mux.HandleFunc("GET /repos/ttec/shop/pulls/{n}", s.authed(s.getPull))
	mux.HandleFunc("GET /repos/ttec/shop/pulls/{n}/files", s.authed(s.pullFiles))
	mux.HandleFunc("GET /repos/ttec/shop/pulls/{n}/reviews", s.authed(s.pullReviews))
	mux.HandleFunc("GET /repos/ttec/shop/issues/comments", s.authed(s.repoComments))
	mux.HandleFunc("PATCH /repos/ttec/shop/issues/comments/{id}", s.authed(s.patchComment))
	mux.HandleFunc("GET /repos/ttec/shop/issues/{n}/comments", s.authed(s.listComments))
	mux.HandleFunc("POST /repos/ttec/shop/issues/{n}/comments", s.authed(s.createComment))
	mux.HandleFunc("GET /repos/ttec/shop/commits/{sha}/check-runs", s.authed(s.listChecks))
	mux.HandleFunc("GET /repos/ttec/shop/commits/{ref...}", s.authed(s.commitSHA))
	mux.HandleFunc("POST /repos/ttec/shop/check-runs", s.authed(s.createCheck))
	mux.HandleFunc("PATCH /repos/ttec/shop/check-runs/{id}", s.authed(s.patchCheck))
	mux.HandleFunc("POST /repos/ttec/shop/statuses/{sha}", s.authed(s.createStatus))
	mux.HandleFunc("POST /repos/ttec/shop/git/refs", s.authed(s.createRef))
	mux.HandleFunc("GET /search/code", s.authed(s.searchCode))
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.reqs = append(s.reqs, r.Method+" "+r.URL.Path)
		s.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *stub) reqCount(prefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.reqs {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
}

func (s *stub) newID() int64 {
	s.nextID++
	return s.nextID
}

func (s *stub) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		ok := s.valid[tok]
		s.mu.Unlock()
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
			return
		}
		if r.Header.Get("User-Agent") == "" || r.Header.Get("X-GitHub-Api-Version") == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"message": "missing user agent or api version"})
			return
		}
		h(w, r)
	}
}

func (s *stub) revokeTokens() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k := range s.valid {
		if k != testPAT {
			delete(s.valid, k)
		}
	}
}

func (s *stub) mintToken(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	if len(parts) != 3 || r.PathValue("id") != testInstall {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "A JSON web token could not be decoded"})
		return
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err != nil || rsa.VerifyPKCS1v15(s.pub, crypto.SHA256, sum[:], sig) != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "Bad JWT signature"})
		return
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	_ = json.Unmarshal(raw, &claims)
	s.mu.Lock()
	s.jwtClaims = append(s.jwtClaims, claims)
	s.mints++
	tok := fmt.Sprintf("ghs_installation_token_%d", s.mints)
	s.valid[tok] = true
	exp := s.clk.Now().Add(s.tokenTTL)
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "expires_at": exp.Format(time.RFC3339)})
}

func (s *stub) getRepo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"full_name": testOwner + "/" + testRepo})
}

func (s *stub) refKnown(ref string) bool {
	if ref == "" {
		return true
	}
	if _, ok := s.branches[ref]; ok {
		return true
	}
	for _, sha := range s.branches {
		if sha == ref {
			return true
		}
	}
	return ref == headSHA
}

func (s *stub) contents(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.refKnown(r.URL.Query().Get("ref")) {
		notFound(w)
		return
	}
	path := r.PathValue("path")
	if body, ok := s.files[path]; ok {
		if strings.Contains(r.Header.Get("Accept"), "raw") {
			_, _ = io.WriteString(w, body)
			return
		}
		e := map[string]any{"type": "file", "path": path, "size": len(body), "encoding": "base64", "content": base64.StdEncoding.EncodeToString([]byte(body))}
		if len(body) > 1<<20 {
			e["encoding"], e["content"] = "none", ""
		}
		writeJSON(w, http.StatusOK, e)
		return
	}
	prefix := path
	if prefix != "" {
		prefix += "/"
	}
	seen := map[string]map[string]any{}
	for p, body := range s.files {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		name, _, nested := strings.Cut(rest, "/")
		if nested {
			seen[name] = map[string]any{"type": "dir", "path": prefix + name, "size": 0}
		} else {
			seen[name] = map[string]any{"type": "file", "path": prefix + name, "size": len(body)}
		}
	}
	if len(seen) == 0 {
		notFound(w)
		return
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]map[string]any, 0, len(names))
	for _, n := range names {
		out = append(out, seen[n])
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *stub) graphql(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string            `json:"query"`
		Variables map[string]string `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.blame == "" || req.Variables["path"] != "src/a.go" || !strings.Contains(req.Query, "blame(path:$path)") {
		writeJSON(w, http.StatusOK, map[string]any{
			"data":   map[string]any{"repository": map[string]any{"object": nil}},
			"errors": []map[string]string{{"type": "NOT_FOUND", "message": "path not found"}},
		})
		return
	}
	_, _ = io.WriteString(w, s.blame)
}

func (s *stub) compareHandler(w http.ResponseWriter, r *http.Request) {
	spec := r.PathValue("spec")
	s.mu.Lock()
	defer s.mu.Unlock()
	base, head, ok := strings.Cut(spec, "...")
	if !ok || !s.refKnown(base) || !s.refKnown(head) {
		notFound(w)
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "patch") {
		_, _ = io.WriteString(w, s.patch)
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if page < 1 {
		page = 1
	}
	lo, hi := (page-1)*per, page*per
	if lo > len(s.compare) {
		lo = len(s.compare)
	}
	if hi > len(s.compare) {
		hi = len(s.compare)
	}
	writeJSON(w, http.StatusOK, map[string]any{"files": s.compare[lo:hi]})
}

func (s *stub) prJSON(p *stubPR) map[string]any {
	m := map[string]any{
		"number": p.Number, "title": p.Title, "state": p.State,
		"html_url": fmt.Sprintf("https://github.example/ttec/shop/pull/%d", p.Number),
		"head":     map[string]string{"ref": p.Head, "sha": p.SHA},
		"base":     map[string]string{"ref": p.Base},
	}
	if p.Merged {
		m["merged_at"] = "2026-10-07T09:00:00Z"
	}
	return m
}

func (s *stub) addPR(head, base, title string) *stubPR {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &stubPR{Number: len(s.prs) + 1, Title: title, Head: head, Base: base, SHA: headSHA, State: "open"}
	s.prs = append(s.prs, p)
	return p
}

func (s *stub) pr(n string) *stubPR {
	i, _ := strconv.Atoi(n)
	for _, p := range s.prs {
		if p.Number == i {
			return p
		}
	}
	return nil
}

func (s *stub) listPulls(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := r.URL.Query()
	var all []map[string]any
	for _, p := range s.prs {
		if q.Get("state") == "open" && p.State != "open" {
			continue
		}
		if h := q.Get("head"); h != "" && h != testOwner+":"+p.Head {
			continue
		}
		if b := q.Get("base"); b != "" && b != p.Base {
			continue
		}
		all = append(all, s.prJSON(p))
	}
	s.paged(w, r, all)
}

// paged serves one page of items and a Link header to the next, 2 per page when
// ?per_page is 100 and the stub is asked for small pages through pageSize.
func (s *stub) paged(w http.ResponseWriter, r *http.Request, items []map[string]any) {
	const size = 2
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	lo, hi := (page-1)*size, page*size
	if lo > len(items) {
		lo = len(items)
	}
	if hi > len(items) {
		hi = len(items)
	}
	if hi < len(items) {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(page+1))
		next := "http://" + r.Host + r.URL.Path + "?" + q.Encode()
		w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next", <%s>; rel="last"`, next, next))
	}
	if items == nil {
		items = []map[string]any{}
	}
	writeJSON(w, http.StatusOK, items[lo:hi])
}

func (s *stub) createPull(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	for _, p := range s.prs {
		if p.Head == in["head"] && p.Base == in["base"] && p.State == "open" {
			s.mu.Unlock()
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed", "errors": []map[string]string{{"message": "A pull request already exists for " + in["head"]}}})
			return
		}
	}
	s.mu.Unlock()
	p := s.addPR(in["head"], in["base"], in["title"])
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusCreated, s.prJSON(p))
}

func (s *stub) getPull(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.pr(r.PathValue("n"))
	if p == nil {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, s.prJSON(p))
}

func (s *stub) pullFiles(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pr(r.PathValue("n")) == nil {
		notFound(w)
		return
	}
	s.paged(w, r, s.compare)
}

func (s *stub) pullReviews(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, _ := strconv.Atoi(r.PathValue("n"))
	s.paged(w, r, s.reviews[i])
}

func (s *stub) commentJSON(c *stubComment) map[string]any {
	return map[string]any{
		"id": c.ID, "body": c.Body, "user": map[string]string{"login": c.Login},
		"created_at": c.At.Format(time.RFC3339),
		"issue_url":  fmt.Sprintf("https://api.github.example/repos/ttec/shop/issues/%d", c.Issue),
	}
}

func (s *stub) listComments(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := r.PathValue("n")
	if s.pr(n) == nil {
		notFound(w)
		return
	}
	i, _ := strconv.Atoi(n)
	var out []map[string]any
	for _, c := range s.comments {
		if c.Issue == i {
			out = append(out, s.commentJSON(c))
		}
	}
	s.paged(w, r, out)
}

func (s *stub) repoComments(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	since, _ := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
	var out []map[string]any
	for _, c := range s.comments {
		if !c.At.Before(since) {
			out = append(out, s.commentJSON(c))
		}
	}
	s.paged(w, r, out)
}

func (s *stub) createComment(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	n := r.PathValue("n")
	if s.pr(n) == nil {
		notFound(w)
		return
	}
	i, _ := strconv.Atoi(n)
	c := &stubComment{ID: s.newID(), Body: in["body"], Login: "forge-qa[bot]", Issue: i, At: s.clk.Now()}
	s.comments = append(s.comments, c)
	writeJSON(w, http.StatusCreated, s.commentJSON(c))
}

func (s *stub) patchComment(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	for _, c := range s.comments {
		if c.ID == id {
			c.Body = in["body"]
			writeJSON(w, http.StatusOK, s.commentJSON(c))
			return
		}
	}
	notFound(w)
}

func (s *stub) listChecks(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checks403 {
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "Resource not accessible by personal access token"})
		return
	}
	name := r.URL.Query().Get("check_name")
	runs := []map[string]any{}
	for _, c := range s.checks {
		if c.Body["head_sha"] == r.PathValue("sha") && (name == "" || c.Body["name"] == name) {
			runs = append(runs, map[string]any{"id": c.ID, "name": c.Body["name"]})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"total_count": len(runs), "check_runs": runs})
}

func (s *stub) createCheck(w http.ResponseWriter, r *http.Request) {
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.checks403 {
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "Resource not accessible by integration"})
		return
	}
	c := &stubCheck{ID: s.newID(), Body: in}
	s.checks = append(s.checks, c)
	writeJSON(w, http.StatusCreated, map[string]any{"id": c.ID})
}

func (s *stub) patchCheck(w http.ResponseWriter, r *http.Request) {
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	for _, c := range s.checks {
		if c.ID == id {
			for k, v := range in {
				c.Body[k] = v
			}
			writeJSON(w, http.StatusOK, map[string]any{"id": c.ID})
			return
		}
	}
	notFound(w)
}

func (s *stub) createStatus(w http.ResponseWriter, r *http.Request) {
	var in map[string]any
	_ = json.NewDecoder(r.Body).Decode(&in)
	in["sha"] = r.PathValue("sha")
	s.mu.Lock()
	s.statuses = append(s.statuses, in)
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, map[string]any{"id": 1})
}

func (s *stub) commitSHA(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ref := r.PathValue("ref")
	if sha, ok := s.branches[ref]; ok {
		_, _ = io.WriteString(w, sha)
		return
	}
	if !s.refKnown(ref) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"message": "No commit found for SHA: " + ref})
		return
	}
	_, _ = io.WriteString(w, ref)
}

func (s *stub) createRef(w http.ResponseWriter, r *http.Request) {
	var in map[string]string
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	defer s.mu.Unlock()
	name := strings.TrimPrefix(in["ref"], "refs/heads/")
	if _, ok := s.branches[name]; ok {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"message": "Reference already exists"})
		return
	}
	s.branches[name] = in["sha"]
	writeJSON(w, http.StatusCreated, map[string]string{"ref": in["ref"]})
}

func (s *stub) searchCode(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.Header().Set("X-RateLimit-Resource", "code_search")
	if s.searchRL > 0 {
		s.searchRL--
		reset := s.clk.Now().Add(20 * time.Second)
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "API rate limit exceeded"})
		return
	}
	q := r.URL.Query().Get("q")
	if !strings.Contains(q, "repo:ttec/shop") {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"message": "Validation Failed"})
		return
	}
	var items []map[string]any
	for _, p := range s.searchHits {
		items = append(items, map[string]any{"path": p})
	}
	w.Header().Set("X-RateLimit-Remaining", "28")
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(s.clk.Now().Add(time.Minute).Unix(), 10))
	writeJSON(w, http.StatusOK, map[string]any{"total_count": len(items), "items": items})
}

type harness struct {
	*stub
	adapter *github.Adapter
	logs    *bytes.Buffer
	ctx     context.Context
}

func (h *harness) logText() string { return h.logs.String() }

func newCtx(logs *bytes.Buffer) context.Context {
	lg := log.New("qa-worker", "connectors", log.WithOutput(logs), log.WithLevel(zerolog.DebugLevel))
	return log.WithCtx(context.Background(), lg)
}

func (s *stub) config() github.Config {
	return github.Config{BaseURL: s.srv.URL, Owner: testOwner, Repo: testRepo}
}

func (s *stub) httpClient() *connectors.HTTPClient {
	return connectors.NewHTTPClient(connectors.HTTPOptions{Clock: s.clk, RatePerSecond: -1, MaxAttempts: 1})
}

func hookSecret(context.Context) (string, error) { return testHookKey, nil }

// newPAT returns an adapter that authenticates with a personal access token.
func newPAT(t *testing.T) *harness {
	t.Helper()
	s := newStub(t)
	a, err := github.New(s.config(), testPAT, github.Options{HTTP: s.httpClient(), Clock: s.clk, WebhookSecret: hookSecret})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	return &harness{stub: s, adapter: a, logs: logs, ctx: newCtx(logs)}
}

// newApp returns an adapter that authenticates as a GitHub App installation.
func newApp(t *testing.T) *harness {
	t.Helper()
	s := newStub(t)
	cfg := s.config()
	cfg.AppID, cfg.InstallationID = testAppID, testInstall
	pemKey, _ := fixtureKey(t)
	a, err := github.New(cfg, pemKey, github.Options{HTTP: s.httpClient(), Clock: s.clk, WebhookSecret: hookSecret})
	if err != nil {
		t.Fatal(err)
	}
	logs := &bytes.Buffer{}
	return &harness{stub: s, adapter: a, logs: logs, ctx: newCtx(logs)}
}
