package gitlab_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/gitlab"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/testutil"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const (
	testProject   = "group/app"
	testHost      = "https://gitlab.example.test"
	testToken     = "fake-gitlab-access-token-for-tests"
	webhookSecret = "fake-gitlab-webhook-secret-for-tests"

	shaMain    = "b3c1d5e7f9a2046813579bdf02468ace13579bdf"
	shaFeature = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
	branchFeat = "feature/FQA-12-login"
)

// fakeGitLab serves the GitLab v4 endpoints the adapter calls, with the answer
// shapes of the documentation. State is real: notes, branches, merge requests
// and commit statuses are created and edited, so one fixture serves the
// conformance suite, the stateful tests and the recording of cassettes.
type fakeGitLab struct {
	mu       sync.Mutex
	prefix   string
	project  string
	token    string
	pageCap  int
	files    map[string]map[string]string
	branches map[string]string
	mrs      []*fakeMR
	notes    map[int][]*fakeNote
	statuses []fakeStatus
	nextNote int
	reqs     []string
}

type fakeMR struct {
	IID                   int
	Title, Desc, Src, Dst string
	SHA, State            string
	Created, Updated      time.Time
}

type fakeNote struct {
	ID      int
	Body    string
	Author  string
	System  bool
	Created time.Time
}

type fakeStatus struct {
	SHA, Name, State, URL, Desc string
}

func newFakeGitLab(prefix string) *fakeGitLab {
	t0 := time.Date(2026, 10, 6, 9, 0, 0, 0, time.UTC)
	base := map[string]string{
		"README.md":       "# app\n",
		"cmd/app/main.go": "package main\n\nfunc main() {}\n",
		"cmd/app/util.go": "package main\n\nfunc helper() string { return \"needle-in-util\" }\n",
		"docs/guide.md":   "guide\n",
		"assets/logo.bin": "PNG\x00\x01\x02",
	}
	feature := map[string]string{}
	for k, v := range base {
		feature[k] = v
	}
	feature["cmd/app/login.go"] = "package main\n\nfunc login() {}\n"
	f := &fakeGitLab{
		prefix:   prefix,
		project:  testProject,
		token:    testToken,
		pageCap:  2,
		files:    map[string]map[string]string{"main": base, branchFeat: feature, shaMain: base},
		branches: map[string]string{"main": shaMain, branchFeat: shaFeature},
		notes:    map[int][]*fakeNote{},
		nextNote: 200,
	}
	f.mrs = []*fakeMR{
		{IID: 4, Title: "Old work", Src: "feature/old", Dst: "main", SHA: shaMain, State: "merged", Created: t0.Add(-48 * time.Hour), Updated: t0.Add(-24 * time.Hour)},
		{IID: 5, Title: "FQA-12 Add login", Desc: "Adds the login form.", Src: branchFeat, Dst: "main", SHA: shaFeature, State: "opened", Created: t0, Updated: t0.Add(time.Hour)},
		{IID: 6, Title: "Tidy docs", Src: "docs/tidy", Dst: "main", SHA: shaMain, State: "opened", Created: t0.Add(time.Hour), Updated: t0.Add(2 * time.Hour)},
		{IID: 7, Title: "Spike", Desc: "See HOS-77 for context.", Src: "spike/x", Dst: "main", SHA: shaMain, State: "opened", Created: t0.Add(2 * time.Hour), Updated: t0.Add(3 * time.Hour)},
	}
	f.notes[5] = []*fakeNote{
		{ID: 101, Body: "added 1 commit", Author: "alice", System: true, Created: t0},
		{ID: 102, Body: "Looks good to me", Author: "alice", Created: t0.Add(time.Minute)},
		{ID: 103, Body: "<!-- forge-qa:verdict -->\nolder verdict", Author: "forge-qa-bot", Created: t0.Add(2 * time.Minute)},
	}
	return f
}

func (f *fakeGitLab) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func (f *fakeGitLab) statusLog() []fakeStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeStatus(nil), f.statuses...)
}

func (f *fakeGitLab) noteList(iid int) []fakeNote {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeNote
	for _, n := range f.notes[iid] {
		out = append(out, *n)
	}
	return out
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func msg(w http.ResponseWriter, status int, m string) {
	writeJSON(w, status, map[string]string{"message": m})
}

// page slices n items by the page parameters, capped at pageCap per page, and
// sets X-Next-Page.
func (f *fakeGitLab) page(w http.ResponseWriter, r *http.Request, n int) (lo, hi int) {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if size <= 0 || size > f.pageCap {
		size = f.pageCap
	}
	pg, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if pg <= 0 {
		pg = 1
	}
	lo = min((pg-1)*size, n)
	hi = min(lo+size, n)
	if hi < n {
		w.Header().Set("X-Next-Page", strconv.Itoa(pg+1))
	}
	return lo, hi
}

func (f *fakeGitLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r.Method+" "+r.URL.EscapedPath()+rawQueryForLog(r.URL))
	if r.Header.Get("Authorization") != "Bearer "+f.token {
		msg(w, http.StatusUnauthorized, "401 Unauthorized")
		return
	}
	root := f.prefix + "/api/v4/projects/" + url.PathEscape(f.project)
	p := r.URL.EscapedPath()
	rest, ok := strings.CutPrefix(p, root)
	if !ok || (rest != "" && rest[0] != '/') {
		msg(w, http.StatusNotFound, "404 Project Not Found")
		return
	}
	q := r.URL.Query()
	var body map[string]string
	if r.Body != nil {
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			_ = json.Unmarshal(b, &body)
		}
	}
	switch {
	case rest == "" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]any{"path_with_namespace": f.project, "default_branch": "main"})
	case rest == "/repository/tree":
		f.tree(w, r, q)
	case strings.HasPrefix(rest, "/repository/files/"):
		f.fileRoutes(w, strings.TrimPrefix(rest, "/repository/files/"), q)
	case rest == "/repository/compare":
		f.compare(w, q)
	case rest == "/repository/branches" && r.Method == http.MethodPost:
		f.createBranch(w, body)
	case rest == "/search":
		f.search(w, r, q)
	case strings.HasPrefix(rest, "/statuses/") && r.Method == http.MethodPost:
		f.setStatus(w, strings.TrimPrefix(rest, "/statuses/"), body)
	case strings.HasPrefix(rest, "/merge_requests"):
		f.mrRoutes(w, r, strings.TrimPrefix(rest, "/merge_requests"), q, body)
	default:
		msg(w, http.StatusNotFound, "404 Not Found")
	}
}

func rawQueryForLog(u *url.URL) string {
	if u.RawQuery == "" {
		return ""
	}
	q := u.Query()
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+q.Get(k))
	}
	return "?" + strings.Join(parts, "&")
}

func (f *fakeGitLab) refFiles(ref string) (map[string]string, bool) {
	if ref == "" {
		ref = "main"
	}
	fs, ok := f.files[ref]
	return fs, ok
}

func (f *fakeGitLab) tree(w http.ResponseWriter, r *http.Request, q url.Values) {
	fs, ok := f.refFiles(q.Get("ref"))
	if !ok {
		msg(w, 404, "404 Tree Not Found")
		return
	}
	dir := strings.Trim(q.Get("path"), "/")
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	seen := map[string]bool{}
	var entries []map[string]string
	var names []string
	for p := range fs {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		rel, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		name, _, nested := strings.Cut(rel, "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		typ := "blob"
		if nested {
			typ = "tree"
		}
		entries = append(entries, map[string]string{"id": "x", "name": name, "type": typ, "path": prefix + name, "mode": "100644"})
	}
	if len(entries) == 0 {
		msg(w, 404, "404 Tree Not Found")
		return
	}
	lo, hi := f.page(w, r, len(entries))
	writeJSON(w, 200, entries[lo:hi])
}

func (f *fakeGitLab) fileRoutes(w http.ResponseWriter, rest string, q url.Values) {
	enc, kind, _ := strings.Cut(rest, "/")
	path, err := url.PathUnescape(enc)
	if err != nil || strings.Contains(enc, "/") {
		msg(w, 400, "bad file path")
		return
	}
	fs, ok := f.refFiles(q.Get("ref"))
	content, found := fs[path]
	if !ok || !found {
		msg(w, 404, "404 File Not Found")
		return
	}
	switch kind {
	case "raw":
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, content)
	case "blame":
		lines := strings.Split(strings.TrimSuffix(content, "\n"), "\n")
		half := len(lines) / 2
		chunks := []map[string]any{
			{"commit": map[string]any{"id": shaMain, "author_name": "Alice Example", "author_email": "alice@example.test"}, "lines": lines[:half+1]},
		}
		if len(lines) > half+1 {
			chunks = append(chunks, map[string]any{"commit": map[string]any{"id": shaFeature, "author_name": "Bob Example"}, "lines": lines[half+1:]})
		}
		writeJSON(w, 200, chunks)
	default:
		msg(w, 404, "404 Not Found")
	}
}

func (f *fakeGitLab) compare(w http.ResponseWriter, q url.Values) {
	if q.Get("from") != "main" || q.Get("to") != branchFeat || q.Get("straight") != "true" {
		msg(w, 404, "404 Commit Not Found")
		return
	}
	writeJSON(w, 200, map[string]any{"diffs": compareDiffs()})
}

func compareDiffs() []map[string]any {
	return []map[string]any{
		{"old_path": "cmd/app/main.go", "new_path": "cmd/app/main.go", "a_mode": "100644", "b_mode": "100644",
			"diff": "@@ -1,3 +1,3 @@\n package main\n \n-func main() {}\n+func main() { login() }\n"},
		{"old_path": "cmd/app/login.go", "new_path": "cmd/app/login.go", "a_mode": "0", "b_mode": "100644", "new_file": true,
			"diff": "@@ -0,0 +1,3 @@\n+package main\n+\n+func login() {}\n"},
		{"old_path": "docs/old.md", "new_path": "docs/guide.md", "a_mode": "100644", "b_mode": "100644", "renamed_file": true, "diff": ""},
		{"old_path": "legacy.txt", "new_path": "legacy.txt", "a_mode": "100644", "b_mode": "0", "deleted_file": true,
			"diff": "@@ -1 +0,0 @@\n-legacy\n"},
	}
}

func (f *fakeGitLab) createBranch(w http.ResponseWriter, body map[string]string) {
	name, ref := body["branch"], body["ref"]
	if _, dup := f.branches[name]; dup {
		msg(w, 400, "Branch already exists")
		return
	}
	sha, ok := f.branches[ref]
	if !ok {
		msg(w, 400, "Invalid reference name: "+ref)
		return
	}
	f.branches[name] = sha
	if fs, ok := f.files[ref]; ok {
		f.files[name] = fs
	}
	writeJSON(w, 201, map[string]any{"name": name, "commit": map[string]string{"id": sha}})
}

func (f *fakeGitLab) search(w http.ResponseWriter, r *http.Request, q url.Values) {
	if q.Get("scope") != "blobs" {
		msg(w, 400, "scope does not have a valid value")
		return
	}
	var hits []map[string]any
	var names []string
	for p := range f.files["main"] {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, p := range names {
		if strings.Contains(f.files["main"][p], q.Get("search")) {
			hits = append(hits, map[string]any{"path": p, "filename": p, "startline": 3, "data": "..."})
			hits = append(hits, map[string]any{"path": p, "filename": p, "startline": 9, "data": "..."})
		}
	}
	lo, hi := f.page(w, r, len(hits))
	writeJSON(w, 200, hits[lo:hi])
}

func (f *fakeGitLab) setStatus(w http.ResponseWriter, sha string, body map[string]string) {
	state, name := body["state"], body["name"]
	switch state {
	case "pending", "running", "success", "failed", "canceled":
	default:
		msg(w, 400, "state does not have a valid value")
		return
	}
	for i := len(f.statuses) - 1; i >= 0; i-- {
		s := &f.statuses[i]
		if s.SHA != sha || s.Name != name || (s.State != "pending" && s.State != "running") {
			continue
		}
		via := map[string]string{"pending": "enqueue", "running": "run"}[state]
		if (state == "pending") || (state == "running" && s.State == "running") {
			msg(w, 400, fmt.Sprintf("Cannot transition status via :%s from :%s (Reason(s): Status cannot transition via \"%s\")", via, s.State, via))
			return
		}
		s.State, s.URL, s.Desc = state, body["target_url"], body["description"]
		writeJSON(w, 201, map[string]string{"status": state, "name": name})
		return
	}
	f.statuses = append(f.statuses, fakeStatus{SHA: sha, Name: name, State: state, URL: body["target_url"], Desc: body["description"]})
	writeJSON(w, 201, map[string]string{"status": state, "name": name})
}

func (f *fakeGitLab) mrJSON(m *fakeMR) map[string]any {
	return map[string]any{
		"iid": m.IID, "title": m.Title, "description": m.Desc, "state": m.State,
		"source_branch": m.Src, "target_branch": m.Dst, "sha": m.SHA,
		"web_url":    testHost + "/" + testProject + "/-/merge_requests/" + strconv.Itoa(m.IID),
		"created_at": m.Created.Format(time.RFC3339Nano), "updated_at": m.Updated.Format(time.RFC3339Nano),
		"diff_refs": map[string]string{"head_sha": m.SHA, "base_sha": shaMain},
	}
}

func (f *fakeGitLab) mr(iid int) *fakeMR {
	for _, m := range f.mrs {
		if m.IID == iid {
			return m
		}
	}
	return nil
}

func (f *fakeGitLab) mrRoutes(w http.ResponseWriter, r *http.Request, rest string, q url.Values, body map[string]string) {
	if rest == "" {
		switch r.Method {
		case http.MethodGet:
			f.listMRs(w, r, q)
		case http.MethodPost:
			f.openMR(w, body)
		default:
			msg(w, 405, "405 Method Not Allowed")
		}
		return
	}
	parts := strings.Split(strings.TrimPrefix(rest, "/"), "/")
	iid, err := strconv.Atoi(parts[0])
	m := f.mr(iid)
	if err != nil || m == nil {
		msg(w, 404, "404 Merge Request Not Found")
		return
	}
	switch {
	case len(parts) == 1 && r.Method == http.MethodGet:
		writeJSON(w, 200, f.mrJSON(m))
	case len(parts) == 2 && parts[1] == "changes":
		out := f.mrJSON(m)
		out["changes"] = compareDiffs()[:3]
		writeJSON(w, 200, out)
	case len(parts) >= 2 && parts[1] == "notes":
		f.noteRoutes(w, r, iid, parts[2:], body)
	default:
		msg(w, 404, "404 Not Found")
	}
}

func (f *fakeGitLab) listMRs(w http.ResponseWriter, r *http.Request, q url.Values) {
	var list []*fakeMR
	for _, m := range f.mrs {
		if st := q.Get("state"); st != "" && m.State != st {
			continue
		}
		if s := q.Get("source_branch"); s != "" && m.Src != s {
			continue
		}
		if d := q.Get("target_branch"); d != "" && m.Dst != d {
			continue
		}
		if ua := q.Get("updated_after"); ua != "" {
			t, err := time.Parse(time.RFC3339Nano, ua)
			if err != nil || m.Updated.Before(t) {
				continue
			}
		}
		list = append(list, m)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if q.Get("order_by") == "updated_at" {
			return list[i].Updated.Before(list[j].Updated)
		}
		return list[i].Created.Before(list[j].Created)
	})
	lo, hi := f.page(w, r, len(list))
	out := make([]map[string]any, 0, hi-lo)
	for _, m := range list[lo:hi] {
		out = append(out, f.mrJSON(m))
	}
	writeJSON(w, 200, out)
}

func (f *fakeGitLab) openMR(w http.ResponseWriter, body map[string]string) {
	src, dst := body["source_branch"], body["target_branch"]
	if _, ok := f.branches[src]; !ok {
		msg(w, 400, "source_branch does not exist")
		return
	}
	for _, m := range f.mrs {
		if m.State == "opened" && m.Src == src && m.Dst == dst {
			msg(w, 409, "Another open merge request already exists for this source branch: !"+strconv.Itoa(m.IID))
			return
		}
	}
	now := time.Date(2026, 10, 7, 8, 0, 0, 0, time.UTC)
	m := &fakeMR{IID: 8 + len(f.mrs) - 4, Title: body["title"], Desc: body["description"], Src: src, Dst: dst, SHA: f.branches[src], State: "opened", Created: now, Updated: now}
	f.mrs = append(f.mrs, m)
	writeJSON(w, 201, f.mrJSON(m))
}

func (f *fakeGitLab) noteRoutes(w http.ResponseWriter, r *http.Request, iid int, rest []string, body map[string]string) {
	noteJSON := func(n *fakeNote) map[string]any {
		return map[string]any{"id": n.ID, "body": n.Body, "system": n.System, "author": map[string]string{"username": n.Author},
			"created_at": n.Created.Format(time.RFC3339Nano), "updated_at": n.Created.Format(time.RFC3339Nano)}
	}
	switch {
	case len(rest) == 0 && r.Method == http.MethodGet:
		notes := f.notes[iid]
		lo, hi := f.page(w, r, len(notes))
		out := make([]map[string]any, 0, hi-lo)
		for _, n := range notes[lo:hi] {
			out = append(out, noteJSON(n))
		}
		writeJSON(w, 200, out)
	case len(rest) == 0 && r.Method == http.MethodPost:
		f.nextNote++
		n := &fakeNote{ID: f.nextNote, Body: body["body"], Author: "forge-qa-bot", Created: time.Date(2026, 10, 7, 8, 0, 0, 0, time.UTC)}
		f.notes[iid] = append(f.notes[iid], n)
		writeJSON(w, 201, noteJSON(n))
	case len(rest) == 1 && r.Method == http.MethodPut:
		id, _ := strconv.Atoi(rest[0])
		for _, n := range f.notes[iid] {
			if n.ID == id {
				n.Body = body["body"]
				writeJSON(w, 200, noteJSON(n))
				return
			}
		}
		msg(w, 404, "404 Note Not Found")
	default:
		msg(w, 404, "404 Not Found")
	}
}

// handlerTransport serves requests from h in process: the stand-in for the
// network that cassettes are recorded from.
type handlerTransport struct{ h http.Handler }

func (t handlerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, req)
	res := rec.Result()
	res.Request = req
	return res, nil
}

func newClient(rt http.RoundTripper) *connectors.HTTPClient {
	return connectors.NewHTTPClient(connectors.HTTPOptions{
		Transport:     rt,
		Clock:         clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
		RatePerSecond: -1,
	})
}

type secretValue string

func (s secretValue) get(context.Context) (string, error) { return string(s), nil }

func newAdapter(t testing.TB, rt http.RoundTripper, cfg gitlab.Config, opts ...gitlab.Option) *gitlab.Adapter {
	t.Helper()
	if cfg.ProjectPath == "" {
		cfg.ProjectPath = testProject
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = testHost
	}
	opts = append([]gitlab.Option{gitlab.WithWebhookSecret(secretValue(webhookSecret).get)}, opts...)
	a, err := gitlab.New(cfg, connectors.NewSecret(testToken), newClient(rt), opts...)
	if err != nil {
		t.Fatalf("gitlab.New: %v", err)
	}
	return a
}

// newFakeAdapter returns an adapter wired straight to a fresh fixture server.
func newFakeAdapter(t testing.TB, cfg gitlab.Config) (*gitlab.Adapter, *fakeGitLab) {
	t.Helper()
	return newFakeAdapterForProject(t, cfg, testProject)
}

// newFakeAdapterForProject serves the project at path, under the path prefix of
// cfg.BaseURL.
func newFakeAdapterForProject(t testing.TB, cfg gitlab.Config, project string) (*gitlab.Adapter, *fakeGitLab) {
	t.Helper()
	prefix := ""
	if u, err := url.Parse(cfg.BaseURL); err == nil {
		prefix = strings.TrimRight(u.Path, "/")
	}
	f := newFakeGitLab(prefix)
	f.project = project
	return newAdapter(t, handlerTransport{f}, cfg), f
}

// newCassetteAdapter replays testdata/cassettes/<name>.yaml. With QA_VCR_RECORD=1
// the same test records the cassette from a fresh fixture server instead.
func newCassetteAdapter(t testing.TB, name string, cfg gitlab.Config) *gitlab.Adapter {
	t.Helper()
	f := newFakeGitLab("")
	c := testutil.New(t, name,
		testutil.WithDir("testdata/cassettes"),
		testutil.WithRealTransport(handlerTransport{f}),
		testutil.WithSecrets(testToken, webhookSecret),
	)
	return newAdapter(t, c.Transport(), cfg)
}

func hookRequest(t testing.TB, token string, payload any) *http.Request {
	t.Helper()
	var b []byte
	switch v := payload.(type) {
	case string:
		b = []byte(v)
	default:
		var err error
		if b, err = json.Marshal(v); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(http.MethodPost, "/hooks/gitlab", bytes.NewReader(b))
	if token != "" {
		req.Header.Set(gitlab.HeaderToken, token)
	}
	return req
}
