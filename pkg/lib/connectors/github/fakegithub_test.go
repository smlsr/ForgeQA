package github_test

import (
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
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	testOwner = "acme"
	testRepo  = "shop"
	testPAT   = "fixture-personal-token-value"
	testApp   = "424242"
	testInst  = "7001"
)

var (
	keyOnce sync.Once
	keyRSA  *rsa.PrivateKey
)

// testKey is generated at test time so no private key is ever committed.
func testKey(t testing.TB) *rsa.PrivateKey {
	t.Helper()
	keyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		keyRSA = k
	})
	return keyRSA
}

func pkcs1PEM(k *rsa.PrivateKey) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

func pkcs8PEM(t testing.TB, k *rsa.PrivateKey) string {
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: b}))
}

type fakeFile struct {
	content string
	big     bool
}

type fakePR struct {
	Number    int
	Title     string
	Body      string
	Head      string
	Base      string
	SHA       string
	State     string
	Merged    bool
	CreatedAt time.Time
	UpdatedAt time.Time
	Files     []map[string]string
	Reviews   []map[string]any
}

type fakeComment struct {
	ID        int64
	Number    int
	Body      string
	User      string
	CreatedAt time.Time
}

type fakeCheck struct {
	ID         int64
	SHA        string
	Name       string
	AppID      int64
	Status     string
	Conclusion string
	Title      string
	Summary    string
	DetailsURL string
}

type fakeStatus struct {
	SHA, Context, State, Description, TargetURL string
}

// fakeGitHub is an in-memory GitHub REST/GraphQL server. It stands in for the
// recorded cassettes: no network, no real repository.
type fakeGitHub struct {
	t      testing.TB
	srv    *httptest.Server
	clock  *clock.Fake
	appKey *rsa.PublicKey

	mu         sync.Mutex
	files      map[string]fakeFile
	branches   map[string]string
	prs        []*fakePR
	comments   []*fakeComment
	checks     []*fakeCheck
	statuses   []fakeStatus
	nextID     int64
	nextNumber int
	mints      int
	tokens     map[string]time.Time
	requests   []string
	authSeen   []string

	checksForbidden bool
	searchBlocked   time.Time
	searchHits      int
	revokeNext      bool
	blameRanges     string
}

func newFakeGitHub(t testing.TB, clk *clock.Fake) *fakeGitHub {
	t.Helper()
	f := &fakeGitHub{
		t: t, clock: clk,
		files: map[string]fakeFile{
			"README.md":        {content: "# shop\n"},
			"src/main.go":      {content: "package main\n\nfunc main() {}\n"},
			"src/util/util.go": {content: "package util\n"},
			"assets/big.bin":   {content: strings.Repeat("x", 64), big: true},
		},
		branches:   map[string]string{"main": "aaaa000000000000000000000000000000000001"},
		nextID:     1000,
		nextNumber: 10,
		tokens:     map[string]time.Time{},
	}
	f.appKey = &testKey(t).PublicKey
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeGitHub) url() string { return f.srv.URL }

func (f *fakeGitHub) addPR(number int, head, base, title, body string) *fakePR {
	f.mu.Lock()
	defer f.mu.Unlock()
	pr := &fakePR{Number: number, Title: title, Body: body, Head: head, Base: base, SHA: fmt.Sprintf("%040d", number), State: "open",
		CreatedAt: f.clock.Now(), UpdatedAt: f.clock.Now()}
	f.prs = append(f.prs, pr)
	if number >= f.nextNumber {
		f.nextNumber = number + 1
	}
	return pr
}

func (f *fakeGitHub) addComment(number int, user, body string) *fakeComment {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	c := &fakeComment{ID: f.nextID, Number: number, Body: body, User: user, CreatedAt: f.clock.Now()}
	f.comments = append(f.comments, c)
	if pr := f.pr(number); pr != nil {
		pr.UpdatedAt = f.clock.Now()
	}
	return c
}

func (f *fakeGitHub) pr(n int) *fakePR {
	for _, p := range f.prs {
		if p.Number == n {
			return p
		}
	}
	return nil
}

func (f *fakeGitHub) count(prefix string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.requests {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

func (f *fakeGitHub) mintCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mints
}

func (f *fakeGitHub) checkRuns() []fakeCheck {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]fakeCheck, len(f.checks))
	for i, c := range f.checks {
		out[i] = *c
	}
	return out
}

func (f *fakeGitHub) commitStatuses() []fakeStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeStatus(nil), f.statuses...)
}

type route struct {
	method string
	re     *regexp.Regexp
	h      func(w http.ResponseWriter, r *http.Request, m []string)
}

func (f *fakeGitHub) routes() []route {
	rp := `^/repos/` + testOwner + `/` + testRepo
	return []route{
		{"POST", regexp.MustCompile(`^/app/installations/([0-9]+)/access_tokens$`), f.mintToken},
		{"POST", regexp.MustCompile(`^/graphql$`), f.graphql},
		{"GET", regexp.MustCompile(rp + `$`), f.repo},
		{"GET", regexp.MustCompile(rp + `/contents(?:/(.*))?$`), f.contents},
		{"GET", regexp.MustCompile(rp + `/compare/(.+)\.\.\.(.+)$`), f.compare},
		{"GET", regexp.MustCompile(rp + `/pulls$`), f.listPulls},
		{"POST", regexp.MustCompile(rp + `/pulls$`), f.createPull},
		{"GET", regexp.MustCompile(rp + `/pulls/([0-9]+)$`), f.getPull},
		{"GET", regexp.MustCompile(rp + `/pulls/([0-9]+)/files$`), f.pullFiles},
		{"GET", regexp.MustCompile(rp + `/pulls/([0-9]+)/reviews$`), f.pullReviews},
		{"GET", regexp.MustCompile(rp + `/issues/comments$`), f.repoComments},
		{"PATCH", regexp.MustCompile(rp + `/issues/comments/([0-9]+)$`), f.patchComment},
		{"GET", regexp.MustCompile(rp + `/issues/([0-9]+)/comments$`), f.listComments},
		{"POST", regexp.MustCompile(rp + `/issues/([0-9]+)/comments$`), f.createComment},
		{"GET", regexp.MustCompile(rp + `/git/ref/heads/(.+)$`), f.getBranch},
		{"POST", regexp.MustCompile(rp + `/git/refs$`), f.createRef},
		{"GET", regexp.MustCompile(rp + `/commits/(.+)/check-runs$`), f.listChecks},
		{"GET", regexp.MustCompile(rp + `/commits/(.+)$`), f.getCommit},
		{"POST", regexp.MustCompile(rp + `/check-runs$`), f.createCheck},
		{"PATCH", regexp.MustCompile(rp + `/check-runs/([0-9]+)$`), f.patchCheck},
		{"POST", regexp.MustCompile(rp + `/statuses/(.+)$`), f.createStatus},
		{"GET", regexp.MustCompile(`^/search/code$`), f.searchCode},
	}
}

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	f.authSeen = append(f.authSeen, r.Header.Get("Authorization"))
	f.mu.Unlock()
	if r.Header.Get("X-GitHub-Api-Version") == "" {
		http.Error(w, `{"message":"missing api version"}`, http.StatusBadRequest)
		return
	}
	isMint := strings.HasPrefix(r.URL.Path, "/app/")
	if !isMint && !f.authorized(r.Header.Get("Authorization")) {
		jsonOut(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}
	f.mu.Lock()
	revoke := f.revokeNext && !isMint
	if revoke {
		f.revokeNext = false
	}
	f.mu.Unlock()
	if revoke {
		jsonOut(w, http.StatusUnauthorized, map[string]string{"message": "Bad credentials"})
		return
	}
	for _, rt := range f.routes() {
		if rt.method != r.Method {
			continue
		}
		if m := rt.re.FindStringSubmatch(r.URL.Path); m != nil {
			rt.h(w, r, m)
			return
		}
	}
	jsonOut(w, http.StatusNotFound, map[string]string{"message": "Not Found"})
}

func (f *fakeGitHub) authorized(h string) bool {
	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok {
		return false
	}
	if tok == testPAT {
		return true
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	exp, ok := f.tokens[tok]
	return ok && f.clock.Now().Before(exp)
}

func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (f *fakeGitHub) mintToken(w http.ResponseWriter, r *http.Request, m []string) {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if err := f.verifyJWT(tok); err != nil || m[1] != testInst {
		f.t.Logf("fake github: rejected app jwt: %v", err)
		jsonOut(w, http.StatusUnauthorized, map[string]string{"message": "A JSON web token could not be decoded"})
		return
	}
	f.mu.Lock()
	f.mints++
	token := fmt.Sprintf("inst-token-%d", f.mints)
	exp := f.clock.Now().Add(time.Hour)
	f.tokens[token] = exp
	f.mu.Unlock()
	jsonOut(w, http.StatusCreated, map[string]any{"token": token, "expires_at": exp.UTC().Format(time.RFC3339)})
}

func (f *fakeGitHub) verifyJWT(tok string) error {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return fmt.Errorf("not a jwt")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(f.appKey, crypto.SHA256, sum[:], sig); err != nil {
		return err
	}
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct {
		Iss string `json:"iss"`
		Iat int64  `json:"iat"`
		Exp int64  `json:"exp"`
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	now := f.clock.Now().Unix()
	switch {
	case c.Iss != testApp:
		return fmt.Errorf("iss %q", c.Iss)
	case c.Iat > now:
		return fmt.Errorf("iat in the future")
	case c.Exp <= now || c.Exp-c.Iat > 600:
		return fmt.Errorf("bad exp window")
	}
	return nil
}

func (f *fakeGitHub) repo(w http.ResponseWriter, _ *http.Request, _ []string) {
	jsonOut(w, 200, map[string]string{"full_name": testOwner + "/" + testRepo, "default_branch": "main"})
}

func (f *fakeGitHub) contents(w http.ResponseWriter, r *http.Request, m []string) {
	path := strings.Trim(m[1], "/")
	if fl, ok := f.files[path]; ok && path != "" {
		if strings.Contains(r.Header.Get("Accept"), "raw") {
			_, _ = io.WriteString(w, fl.content)
			return
		}
		entry := map[string]any{"type": "file", "path": path, "size": len(fl.content)}
		if fl.big {
			entry["size"] = 2 << 20
			entry["encoding"] = "none"
			entry["content"] = ""
		} else {
			entry["encoding"] = "base64"
			enc := base64.StdEncoding.EncodeToString([]byte(fl.content))
			var sb strings.Builder
			for i := 0; i < len(enc); i += 60 {
				sb.WriteString(enc[i:min(i+60, len(enc))] + "\n")
			}
			entry["content"] = sb.String()
		}
		jsonOut(w, 200, entry)
		return
	}
	prefix := path
	if prefix != "" {
		prefix += "/"
	}
	seen := map[string]map[string]any{}
	for p, fl := range f.files {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		if i := strings.Index(rest, "/"); i >= 0 {
			seen[prefix+rest[:i]] = map[string]any{"type": "dir", "path": prefix + rest[:i], "size": 0}
		} else {
			seen[p] = map[string]any{"type": "file", "path": p, "size": len(fl.content)}
		}
	}
	if len(seen) == 0 {
		jsonOut(w, 404, map[string]string{"message": "Not Found"})
		return
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]map[string]any, 0, len(keys))
	for _, k := range keys {
		out = append(out, seen[k])
	}
	jsonOut(w, 200, out)
}

func (f *fakeGitHub) compare(w http.ResponseWriter, r *http.Request, m []string) {
	if _, ok := f.branches[m[1]]; !ok {
		jsonOut(w, 404, map[string]string{"message": "Not Found"})
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "patch") {
		_, _ = io.WriteString(w, "diff --git a/src/main.go b/src/main.go\n--- a/src/main.go\n+++ b/src/main.go\n@@ -1 +1,2 @@\n package main\n+// changed\n")
		return
	}
	jsonOut(w, 200, map[string]any{"files": []map[string]string{
		{"filename": "src/main.go", "status": "modified"},
		{"filename": "docs/new.md", "status": "added"},
		{"filename": "old.txt", "status": "removed"},
		{"filename": "src/renamed.go", "previous_filename": "src/old.go", "status": "renamed"},
	}})
}

func (f *fakeGitHub) graphql(w http.ResponseWriter, r *http.Request, _ []string) {
	var req struct {
		Variables map[string]string `json:"variables"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	path := req.Variables["path"]
	if _, ok := f.files[path]; !ok {
		jsonOut(w, 200, map[string]any{"data": map[string]any{"repository": map[string]any{"object": nil}},
			"errors": []map[string]string{{"type": "NOT_FOUND", "message": "Could not resolve file for path '" + path + "'."}}})
		return
	}
	ranges := []map[string]any{
		{"startingLine": 1, "endingLine": 2, "commit": map[string]any{"oid": "c1", "author": map[string]any{"name": "Ana Dev", "user": map[string]string{"login": "ana"}}}},
		{"startingLine": 3, "endingLine": 3, "commit": map[string]any{"oid": "c2", "author": map[string]any{"name": "Bo Dev", "user": nil}}},
	}
	jsonOut(w, 200, map[string]any{"data": map[string]any{"repository": map[string]any{"object": map[string]any{"blame": map[string]any{"ranges": ranges}}}}})
}

func page[T any](r *http.Request, items []T) []T {
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	pg, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if per <= 0 {
		per = 30
	}
	if pg <= 0 {
		pg = 1
	}
	lo := (pg - 1) * per
	if lo >= len(items) {
		return []T{}
	}
	return items[lo:min(lo+per, len(items))]
}

func (p *fakePR) json(owner, repo string) map[string]any {
	state := p.State
	return map[string]any{
		"number": p.Number, "title": p.Title, "body": p.Body, "state": state, "merged": p.Merged,
		"html_url":   fmt.Sprintf("https://github.example/%s/%s/pull/%d", owner, repo, p.Number),
		"created_at": p.CreatedAt.UTC().Format(time.RFC3339), "updated_at": p.UpdatedAt.UTC().Format(time.RFC3339),
		"head": map[string]string{"ref": p.Head, "sha": p.SHA}, "base": map[string]string{"ref": p.Base},
	}
}

func (f *fakeGitHub) listPulls(w http.ResponseWriter, r *http.Request, _ []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	var matched []*fakePR
	for _, p := range f.prs {
		if st := q.Get("state"); st != "" && st != "all" && p.State != st {
			continue
		}
		if h := q.Get("head"); h != "" && h != testOwner+":"+p.Head {
			continue
		}
		if b := q.Get("base"); b != "" && b != p.Base {
			continue
		}
		matched = append(matched, p)
	}
	if q.Get("sort") == "updated" {
		sort.SliceStable(matched, func(i, j int) bool { return matched[i].UpdatedAt.After(matched[j].UpdatedAt) })
	}
	out := []map[string]any{}
	for _, p := range page(r, matched) {
		out = append(out, p.json(testOwner, testRepo))
	}
	jsonOut(w, 200, out)
}

func (f *fakeGitHub) createPull(w http.ResponseWriter, r *http.Request, _ []string) {
	var in struct{ Title, Head, Base, Body string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.branches[in.Head]; !ok {
		jsonOut(w, 422, map[string]any{"message": "Validation Failed", "errors": []map[string]string{{"message": "head invalid"}}})
		return
	}
	for _, p := range f.prs {
		if p.Head == in.Head && p.Base == in.Base && p.State == "open" {
			jsonOut(w, 422, map[string]any{"message": "Validation Failed", "errors": []map[string]string{{"message": "A pull request already exists for acme:" + in.Head + "."}}})
			return
		}
	}
	pr := &fakePR{Number: f.nextNumber, Title: in.Title, Body: in.Body, Head: in.Head, Base: in.Base, SHA: f.branches[in.Head], State: "open", CreatedAt: f.clock.Now(), UpdatedAt: f.clock.Now()}
	f.nextNumber++
	f.prs = append(f.prs, pr)
	jsonOut(w, 201, pr.json(testOwner, testRepo))
}

func (f *fakeGitHub) getPull(w http.ResponseWriter, _ *http.Request, m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, _ := strconv.Atoi(m[1])
	pr := f.pr(n)
	if pr == nil {
		jsonOut(w, 404, map[string]string{"message": "Not Found"})
		return
	}
	jsonOut(w, 200, pr.json(testOwner, testRepo))
}

func (f *fakeGitHub) pullFiles(w http.ResponseWriter, r *http.Request, m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, _ := strconv.Atoi(m[1])
	if pr := f.pr(n); pr != nil {
		jsonOut(w, 200, page(r, append([]map[string]string{}, pr.Files...)))
		return
	}
	jsonOut(w, 404, map[string]string{"message": "Not Found"})
}

func (f *fakeGitHub) pullReviews(w http.ResponseWriter, r *http.Request, m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, _ := strconv.Atoi(m[1])
	if pr := f.pr(n); pr != nil {
		jsonOut(w, 200, page(r, append([]map[string]any{}, pr.Reviews...)))
		return
	}
	jsonOut(w, 404, map[string]string{"message": "Not Found"})
}

func (c *fakeComment) json() map[string]any {
	return map[string]any{
		"id": c.ID, "body": c.Body, "user": map[string]string{"login": c.User},
		"created_at": c.CreatedAt.UTC().Format(time.RFC3339), "updated_at": c.CreatedAt.UTC().Format(time.RFC3339),
		"issue_url": fmt.Sprintf("https://api.github.example/repos/%s/%s/issues/%d", testOwner, testRepo, c.Number),
	}
}

func (f *fakeGitHub) listComments(w http.ResponseWriter, r *http.Request, m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n, _ := strconv.Atoi(m[1])
	if f.pr(n) == nil {
		jsonOut(w, 404, map[string]string{"message": "Not Found"})
		return
	}
	var out []map[string]any
	for _, c := range f.comments {
		if c.Number == n {
			out = append(out, c.json())
		}
	}
	jsonOut(w, 200, page(r, append([]map[string]any{}, out...)))
}

func (f *fakeGitHub) repoComments(w http.ResponseWriter, r *http.Request, _ []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	since, _ := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
	out := []map[string]any{}
	for _, c := range f.comments {
		if !c.CreatedAt.Before(since) {
			out = append(out, c.json())
		}
	}
	jsonOut(w, 200, page(r, out))
}

func (f *fakeGitHub) createComment(w http.ResponseWriter, r *http.Request, m []string) {
	var in struct{ Body string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	n, _ := strconv.Atoi(m[1])
	f.mu.Lock()
	if f.pr(n) == nil {
		f.mu.Unlock()
		jsonOut(w, 404, map[string]string{"message": "Not Found"})
		return
	}
	f.nextID++
	c := &fakeComment{ID: f.nextID, Number: n, Body: in.Body, User: "forge-qa[bot]", CreatedAt: f.clock.Now()}
	f.comments = append(f.comments, c)
	f.mu.Unlock()
	jsonOut(w, 201, c.json())
}

func (f *fakeGitHub) patchComment(w http.ResponseWriter, r *http.Request, m []string) {
	var in struct{ Body string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	id, _ := strconv.ParseInt(m[1], 10, 64)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.comments {
		if c.ID == id {
			c.Body = in.Body
			jsonOut(w, 200, c.json())
			return
		}
	}
	jsonOut(w, 404, map[string]string{"message": "Not Found"})
}

func (f *fakeGitHub) getBranch(w http.ResponseWriter, _ *http.Request, m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if sha, ok := f.branches[m[1]]; ok {
		jsonOut(w, 200, map[string]any{"ref": "refs/heads/" + m[1], "object": map[string]string{"sha": sha}})
		return
	}
	jsonOut(w, 404, map[string]string{"message": "Not Found"})
}

func (f *fakeGitHub) createRef(w http.ResponseWriter, r *http.Request, _ []string) {
	var in struct{ Ref, SHA string }
	_ = json.NewDecoder(r.Body).Decode(&in)
	name, _ := strings.CutPrefix(in.Ref, "refs/heads/")
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.branches[name]; ok {
		jsonOut(w, 422, map[string]string{"message": "Reference already exists"})
		return
	}
	f.branches[name] = in.SHA
	jsonOut(w, 201, map[string]string{"ref": in.Ref})
}

func (f *fakeGitHub) getCommit(w http.ResponseWriter, _ *http.Request, m []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if sha, ok := f.branches[m[1]]; ok {
		jsonOut(w, 200, map[string]string{"sha": sha})
		return
	}
	jsonOut(w, 404, map[string]string{"message": "No commit found for SHA: " + m[1]})
}

func (c *fakeCheck) json() map[string]any {
	return map[string]any{"id": c.ID, "name": c.Name, "status": c.Status, "conclusion": c.Conclusion, "app": map[string]int64{"id": c.AppID}}
}

func (f *fakeGitHub) forbidChecks(w http.ResponseWriter) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.checksForbidden {
		jsonOut(w, 403, map[string]string{"message": "Resource not accessible by integration"})
		return true
	}
	return false
}

func (f *fakeGitHub) listChecks(w http.ResponseWriter, r *http.Request, m []string) {
	if f.forbidChecks(w) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []map[string]any{}
	for i := len(f.checks) - 1; i >= 0; i-- {
		c := f.checks[i]
		if c.SHA == m[1] && (r.URL.Query().Get("check_name") == "" || r.URL.Query().Get("check_name") == c.Name) {
			out = append(out, c.json())
		}
	}
	jsonOut(w, 200, map[string]any{"total_count": len(out), "check_runs": out})
}

func (f *fakeGitHub) writeCheck(r *http.Request, c *fakeCheck) {
	var in struct {
		Name       string `json:"name"`
		HeadSHA    string `json:"head_sha"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
		DetailsURL string `json:"details_url"`
		Output     struct{ Title, Summary string }
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	if in.HeadSHA != "" {
		c.SHA = in.HeadSHA
	}
	c.Name, c.Status, c.Conclusion, c.DetailsURL = in.Name, in.Status, in.Conclusion, in.DetailsURL
	c.Title, c.Summary = in.Output.Title, in.Output.Summary
}

func (f *fakeGitHub) createCheck(w http.ResponseWriter, r *http.Request, _ []string) {
	if f.forbidChecks(w) {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.nextID++
	c := &fakeCheck{ID: f.nextID}
	app, _ := strconv.ParseInt(testApp, 10, 64)
	c.AppID = app
	f.writeCheck(r, c)
	f.checks = append(f.checks, c)
	jsonOut(w, 201, c.json())
}

func (f *fakeGitHub) patchCheck(w http.ResponseWriter, r *http.Request, m []string) {
	if f.forbidChecks(w) {
		return
	}
	id, _ := strconv.ParseInt(m[1], 10, 64)
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.checks {
		if c.ID == id {
			f.writeCheck(r, c)
			jsonOut(w, 200, c.json())
			return
		}
	}
	jsonOut(w, 404, map[string]string{"message": "Not Found"})
}

func (f *fakeGitHub) createStatus(w http.ResponseWriter, r *http.Request, m []string) {
	var in struct {
		State       string `json:"state"`
		Context     string `json:"context"`
		Description string `json:"description"`
		TargetURL   string `json:"target_url"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	f.mu.Lock()
	f.statuses = append(f.statuses, fakeStatus{SHA: m[1], Context: in.Context, State: in.State, Description: in.Description, TargetURL: in.TargetURL})
	f.mu.Unlock()
	jsonOut(w, 201, map[string]string{"state": in.State})
}

func (f *fakeGitHub) searchCode(w http.ResponseWriter, r *http.Request, _ []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.searchHits++
	now := f.clock.Now()
	if now.Before(f.searchBlocked) {
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(f.searchBlocked.Unix(), 10))
		jsonOut(w, 403, map[string]string{"message": "API rate limit exceeded"})
		return
	}
	term := strings.Fields(r.URL.Query().Get("q"))[0]
	var items []map[string]string
	var paths []string
	for p, fl := range f.files {
		if strings.Contains(fl.content, term) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		items = append(items, map[string]string{"path": p})
	}
	w.Header().Set("X-RateLimit-Remaining", "9")
	w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(now.Add(time.Minute).Unix(), 10))
	jsonOut(w, 200, map[string]any{"total_count": len(items), "items": items})
}
