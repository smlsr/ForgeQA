package bitbucket_test

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Commits of the fixture repository. Hex with isolated digits keeps the
// redactor from reading them as card numbers when a cassette is written.
const (
	sha1 = "a1b2c3d4e5f6a7b8c9d0a1b2c3d4e5f6a7b8c9d0"
	sha2 = "b1c2d3e4f5a6b7c8d9e0b1c2d3e4f5a6b7c8d9e0"
	sha3 = "c1d2e3f4a5b6c7d8e9f0c1d2e3f4a5b6c7d8e9f0"

	appPath  = "src/app.go"
	appHead  = "package main\n\nfunc a() {}\nfunc c() {}\nfunc b() {}\n"
	appMid   = "package main\n\nfunc a() {}\nfunc b() {}\n"
	appFirst = "package main\n\nfunc a() {}\n"

	featureBranch = "feature/HOS-7-login"
	verdictMarker = "qa:verdict"
	testToken     = "fixture-token-for-bitbucket-tests"
	webhookSecret = "fixture-webhook-secret-for-tests"
)

var authors = map[string]string{sha1: "Ada Lovelace", sha2: "Grace Hopper", sha3: "Alan Turing"}

// wantBlame is the attribution of appPath at sha3, written by hand.
var wantBlame = []struct{ author, commit string }{
	{"Ada Lovelace", sha1}, {"Ada Lovelace", sha1}, {"Ada Lovelace", sha1},
	{"Alan Turing", sha3}, {"Grace Hopper", sha2},
}

type fakePR struct {
	ID               int
	Title, Desc      string
	Head, Base, SHA  string
	State            string
	Created, Updated time.Time
}

type fakeComment struct {
	ID      int
	Text    string
	Version int
}

// model is the repository both fake servers serve. It is the only thing a
// cassette is recorded from.
type model struct {
	mu       sync.Mutex
	branches map[string]string
	files    map[string]map[string]string
	prs      []*fakePR
	comments map[int][]*fakeComment
	nextPR   int
	nextCmt  int
}

func newModel() *model {
	readme := "# demo\n"
	m := &model{
		branches: map[string]string{"main": sha1, featureBranch: sha3},
		files: map[string]map[string]string{
			sha1: {"README.md": readme, appPath: appFirst},
			sha2: {"README.md": readme, appPath: appMid},
			sha3: {"README.md": readme, appPath: appHead, "docs/guide.md": "guide\n"},
		},
		comments: map[int][]*fakeComment{},
		nextPR:   13,
		nextCmt:  600,
	}
	m.files["main"] = m.files[sha1]
	m.prs = []*fakePR{
		{ID: 12, Title: "HOS-7 add login", Desc: "Adds the login flow.", Head: featureBranch, Base: "main", SHA: sha3, State: "OPEN",
			Created: time.Date(2026, 10, 5, 8, 0, 0, 0, time.UTC), Updated: time.Date(2026, 10, 6, 9, 30, 0, 0, time.UTC)},
		{ID: 14, Title: "docs only", Head: "docs/readme", Base: "main", SHA: sha2, State: "OPEN",
			Created: time.Date(2026, 10, 4, 8, 0, 0, 0, time.UTC), Updated: time.Date(2026, 10, 4, 10, 0, 0, 0, time.UTC)},
		{ID: 15, Title: "HOS-9 tidy", Head: "HOS-9-tidy", Base: "main", SHA: sha1, State: "OPEN",
			Created: time.Date(2026, 10, 7, 7, 0, 0, 0, time.UTC), Updated: time.Date(2026, 10, 7, 8, 0, 0, 0, time.UTC)},
	}
	m.comments[12] = []*fakeComment{
		{ID: 500, Text: "Looks fine to me.", Version: 0},
		{ID: 501, Text: "<!-- " + verdictMarker + " -->\nearlier verdict: pending", Version: 3},
	}
	return m
}

// resolve returns the commit a ref names.
func (m *model) resolve(ref string) (string, bool) {
	if sha, ok := m.branches[ref]; ok {
		return sha, true
	}
	if _, ok := m.files[ref]; ok {
		return ref, true
	}
	return "", false
}

func (m *model) file(ref, path string) (string, bool) {
	sha, ok := m.resolve(ref)
	if !ok {
		return "", false
	}
	c, ok := m.files[sha][path]
	return c, ok
}

type entry struct {
	path string
	dir  bool
	size int
}

// list returns the entries directly under dir at ref, paths from the root.
func (m *model) list(ref, dir string) ([]entry, bool) {
	sha, ok := m.resolve(ref)
	if !ok {
		return nil, false
	}
	dir = strings.Trim(dir, "/")
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	seen := map[string]entry{}
	for p, c := range m.files[sha] {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		if i := strings.Index(rest, "/"); i >= 0 {
			seen[prefix+rest[:i]] = entry{path: prefix + rest[:i], dir: true}
			continue
		}
		seen[p] = entry{path: p, size: len(c)}
	}
	if len(seen) == 0 && dir != "" {
		return nil, false
	}
	out := make([]entry, 0, len(seen))
	for _, e := range seen {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, true
}

// history is the commits that changed appPath at ref, newest first.
func (m *model) history(ref string) []string {
	sha, ok := m.resolve(ref)
	if !ok {
		return nil
	}
	all := []string{sha3, sha2, sha1}
	for i, c := range all {
		if c == sha {
			return all[i:]
		}
	}
	return nil
}

func (m *model) pr(id int) *fakePR {
	for _, p := range m.prs {
		if p.ID == id {
			return p
		}
	}
	return nil
}

// changed is what a pull request touches: the same set whatever the host.
func changedFiles(id int) []map[string]string {
	if id == 12 {
		return []map[string]string{{"path": "docs/guide.md", "status": "added"}, {"path": appPath, "status": "modified"}}
	}
	return []map[string]string{{"path": "README.md", "status": "modified"}}
}

const fixturePatch = "diff --git a/src/app.go b/src/app.go\n--- a/src/app.go\n+++ b/src/app.go\n@@ -1,3 +1,5 @@\n package main\n \n func a() {}\n+func c() {}\n+func b() {}\n"

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
}

func readBody(r *http.Request) map[string]any {
	var v map[string]any
	_ = json.NewDecoder(r.Body).Decode(&v)
	return v
}
