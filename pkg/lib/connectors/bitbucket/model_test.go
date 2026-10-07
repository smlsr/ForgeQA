package bitbucket_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// The fixture repository both fake hosts serve: three commits on main, one open
// pull request (#12) from feature/HOS-7-fmt that already carries a forge-qa
// comment. All of it is synthetic.
const (
	sha1 = "1a2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b"
	sha2 = "2b3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c"
	sha3 = "3c4d5e6f7a8b9c0d1e2f3a4b5c6d7e8f9a0b1c2d"

	fixtureToken = "fixture-credential-value-one"
	fixtureHook  = "fixture-webhook-secret-one"
)

const (
	mainV1 = "package main\n\nfunc main() {}\n"
	mainV2 = "package main\n\nimport \"fmt\"\n\nfunc main() {}\n"
	mainV3 = "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Println(1) }\n"
)

var t0 = time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)

type mcommit struct {
	sha    string
	author string
	date   time.Time
	files  map[string]string
}

type mpr struct {
	id      int
	title   string
	desc    string
	state   string
	head    string
	base    string
	sha     string
	author  string
	created time.Time
	updated time.Time
}

type mcomment struct {
	id      int
	raw     string
	user    string
	version int
}

// model is the repository state behind a fake host.
type model struct {
	mu       sync.Mutex
	commits  []mcommit
	branches map[string]string
	prs      []*mpr
	comments map[int][]*mcomment
	nextPR   int
	nextCmt  int
	reqs     []string
	statuses []map[string]any
}

func newModel() *model {
	m := &model{
		commits: []mcommit{
			{sha1, "Ann Author", t0, map[string]string{"README.md": "# Fixture\n", "src/main.go": mainV1}},
			{sha2, "Bob Builder", t0.Add(time.Hour), map[string]string{"README.md": "# Fixture\n", "src/main.go": mainV2}},
			{sha3, "Carol Coder", t0.Add(2 * time.Hour), map[string]string{"README.md": "# Fixture\n", "src/main.go": mainV3, "docs/guide.md": "guide\n"}},
		},
		branches: map[string]string{"main": sha3, "feature/HOS-7-fmt": sha3},
		comments: map[int][]*mcomment{},
		nextPR:   13,
		nextCmt:  400,
	}
	m.prs = []*mpr{{
		id: 12, title: "HOS-7 Add fmt import", desc: "Adds the import.", state: "OPEN",
		head: "feature/HOS-7-fmt", base: "main", sha: sha3, author: "Ann Author",
		created: t0.Add(3 * time.Hour), updated: t0.Add(4 * time.Hour),
	}}
	m.comments[12] = []*mcomment{
		{id: 301, raw: "Old verdict\n\n<!-- forge-qa-marker: qa:verdict -->", user: "FORGE-QA Bot", version: 0},
		{id: 302, raw: "LGTM", user: "Bob Builder"},
	}
	return m
}

func (m *model) resolve(ref string) (mcommit, bool) {
	if sha, ok := m.branches[ref]; ok {
		ref = sha
	}
	for _, c := range m.commits {
		if c.sha == ref || (len(ref) >= 7 && strings.HasPrefix(c.sha, ref)) {
			return c, true
		}
	}
	return mcommit{}, false
}

func (m *model) prByID(id int) *mpr {
	for _, p := range m.prs {
		if p.id == id {
			return p
		}
	}
	return nil
}

// dir lists the entries directly under dir ("" is the root) of a snapshot.
func dirEntries(files map[string]string, dir string) (names []string, isDir map[string]bool) {
	isDir = map[string]bool{}
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	seen := map[string]bool{}
	for p := range files {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		name := p
		if i := strings.Index(rest, "/"); i >= 0 {
			name = prefix + rest[:i]
			isDir[name] = true
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, isDir
}

// historyOf returns the commits that changed path, newest first, as of ref.
func (m *model) historyOf(ref, path string) []mcommit {
	head, ok := m.resolve(ref)
	if !ok {
		return nil
	}
	var out []mcommit
	prev, had := "", false
	for _, c := range m.commits {
		cur, in := c.files[path]
		if in && (!had || cur != prev) {
			out = append([]mcommit{c}, out...)
		}
		prev, had = cur, in
		if c.sha == head.sha {
			break
		}
	}
	return out
}

func (m *model) record(r *http.Request) {
	m.reqs = append(m.reqs, r.Method+" "+r.URL.EscapedPath())
}

// requests returns the "METHOD path" log.
func (m *model) requests() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.reqs...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func readBody(r *http.Request) []byte {
	b, _ := io.ReadAll(r.Body)
	return b
}

// handlerTransport runs requests straight through a handler, no socket.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	in := req.Clone(req.Context())
	in.RequestURI = req.URL.RequestURI()
	t.h.ServeHTTP(rec, in)
	return rec.Result(), nil
}

// captured is one request an adapter sent.
type captured struct {
	Method string
	Path   string
	Query  string
	Body   string
	Auth   string
}

// capture records every request before passing it on.
type capture struct {
	next http.RoundTripper
	mu   sync.Mutex
	reqs []captured
}

func (c *capture) RoundTrip(req *http.Request) (*http.Response, error) {
	var body []byte
	if req.Body != nil {
		body, _ = io.ReadAll(req.Body)
		req.Body = io.NopCloser(bytes.NewReader(body))
	}
	c.mu.Lock()
	c.reqs = append(c.reqs, captured{req.Method, req.URL.EscapedPath(), req.URL.RawQuery, string(body), req.Header.Get("Authorization")})
	c.mu.Unlock()
	return c.next.RoundTrip(req)
}

func (c *capture) all() []captured {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]captured(nil), c.reqs...)
}

func (c *capture) matching(method, pathSuffix string) []captured {
	var out []captured
	for _, r := range c.all() {
		if r.Method == method && strings.HasSuffix(r.Path, pathSuffix) {
			out = append(out, r)
		}
	}
	return out
}

func (c *capture) reset() {
	c.mu.Lock()
	c.reqs = nil
	c.mu.Unlock()
}

func mustJSON(t testing.TB, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("not json: %v: %s", err, s)
	}
	return v
}
