package gitlab_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	fakeProject = "acme/app"
	fakeToken   = "glpat-fixture-0123456789"
)

type fakeNote struct {
	ID     int    `json:"id"`
	Body   string `json:"body"`
	System bool   `json:"system"`
	Author struct {
		Username string `json:"username"`
	} `json:"author"`
}

type fakeMR struct {
	IID          int    `json:"iid"`
	Title        string `json:"title"`
	Description  string `json:"description"`
	State        string `json:"state"`
	SourceBranch string `json:"source_branch"`
	TargetBranch string `json:"target_branch"`
	SHA          string `json:"sha"`
	WebURL       string `json:"web_url"`
	notes        []fakeNote
}

type fakeStatus struct{ SHA, Name, State, TargetURL, Description string }

// fakeGitLab is an in-memory GitLab API v4 for one project. Cassettes are
// recorded against it, and the conformance suite runs against it, so no test
// reaches a live instance.
type fakeGitLab struct {
	t   *testing.T
	srv *httptest.Server

	mu       sync.Mutex
	branches map[string]string
	files    map[string]string
	mrs      []*fakeMR
	statuses []fakeStatus
	nextID   int
}

func fakeSHA(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])[:40]
}

func newFakeGitLab(t *testing.T) *fakeGitLab {
	t.Helper()
	f := &fakeGitLab{
		t:        t,
		branches: map[string]string{"main": fakeSHA("main"), "feature/FQA-12-login": fakeSHA("feature/FQA-12-login")},
		files: map[string]string{
			"README.md":      "# app\n",
			"src/main.go":    "package main\n\nfunc main() {}\n",
			"src/util.go":    "package main\n\nfunc helper() string { return \"needle\" }\n",
			"src/pkg/doc.md": "docs\n",
		},
		nextID: 9100,
	}
	for i := 1; i <= 105; i++ {
		f.files[fmt.Sprintf("gen/file-%03d.txt", i)] = "generated\n"
	}
	mr := &fakeMR{
		IID: 5, Title: "FQA-12 Add login", Description: "Adds the login form.\n\nCloses FQA-12.",
		State: "opened", SourceBranch: "feature/FQA-12-login", TargetBranch: "main",
		SHA: f.branches["feature/FQA-12-login"], WebURL: "https://gitlab.com/acme/app/-/merge_requests/5",
	}
	mr.notes = []fakeNote{
		makeNote(9001, "assigned to @jdoe", true, "root"),
		makeNote(9002, "Looks good to me.", false, "reviewer"),
		makeNote(9003, "<!-- forge-qa:verdict -->\nQA verdict: pending", false, "forge-qa-bot"),
	}
	f.mrs = []*fakeMR{mr}

	mux := http.NewServeMux()
	p := "/api/v4/projects/{id}"
	mux.HandleFunc("GET "+p, f.handle(f.project))
	mux.HandleFunc("GET "+p+"/repository/tree", f.handle(f.tree))
	mux.HandleFunc("GET "+p+"/repository/files/{path}/raw", f.handle(f.raw))
	mux.HandleFunc("GET "+p+"/repository/files/{path}/blame", f.handle(f.blame))
	mux.HandleFunc("GET "+p+"/repository/compare", f.handle(f.compare))
	mux.HandleFunc("POST "+p+"/repository/branches", f.handle(f.createBranch))
	mux.HandleFunc("GET "+p+"/merge_requests", f.handle(f.listMRs))
	mux.HandleFunc("POST "+p+"/merge_requests", f.handle(f.openMR))
	mux.HandleFunc("GET "+p+"/merge_requests/{iid}", f.handle(f.getMR))
	mux.HandleFunc("GET "+p+"/merge_requests/{iid}/diffs", f.handle(f.mrDiffs))
	mux.HandleFunc("GET "+p+"/merge_requests/{iid}/notes", f.handle(f.listNotes))
	mux.HandleFunc("POST "+p+"/merge_requests/{iid}/notes", f.handle(f.addNote))
	mux.HandleFunc("PUT "+p+"/merge_requests/{iid}/notes/{note}", f.handle(f.editNote))
	mux.HandleFunc("POST "+p+"/statuses/{sha}", f.handle(f.setStatus))
	mux.HandleFunc("GET "+p+"/search", f.handle(f.search))
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func makeNote(id int, body string, system bool, user string) fakeNote {
	n := fakeNote{ID: id, Body: body, System: system}
	n.Author.Username = user
	return n
}

type handler func(w http.ResponseWriter, r *http.Request) (any, int)

func (f *fakeGitLab) handle(h handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("PRIVATE-TOKEN") != fakeToken {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "401 Unauthorized"})
			return
		}
		if r.PathValue("id") != fakeProject {
			writeJSON(w, http.StatusNotFound, map[string]string{"message": "404 Project Not Found"})
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		body, code := h(w, r)
		if code == 0 {
			code = http.StatusOK
		}
		if s, ok := body.(string); ok {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(code)
			_, _ = w.Write([]byte(s))
			return
		}
		writeJSON(w, code, body)
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func notFound() (any, int) { return map[string]string{"message": "404 Not found"}, http.StatusNotFound }

// page slices n items by ?page and ?per_page and sets X-Next-Page.
func page(w http.ResponseWriter, r *http.Request, n int) (lo, hi int) {
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	pg, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if per <= 0 {
		per = 20
	}
	if pg <= 0 {
		pg = 1
	}
	lo = min((pg-1)*per, n)
	hi = min(lo+per, n)
	if hi < n {
		w.Header().Set("X-Next-Page", strconv.Itoa(pg+1))
	}
	return lo, hi
}

func (f *fakeGitLab) project(http.ResponseWriter, *http.Request) (any, int) {
	return map[string]any{"id": 42, "path_with_namespace": fakeProject}, 0
}

func (f *fakeGitLab) refExists(ref string) bool {
	if ref == "" || ref == "HEAD" {
		return true
	}
	_, ok := f.branches[ref]
	return ok
}

func (f *fakeGitLab) tree(w http.ResponseWriter, r *http.Request) (any, int) {
	ref := r.URL.Query().Get("ref")
	if !f.refExists(ref) {
		return notFound()
	}
	dir := strings.Trim(r.URL.Query().Get("path"), "/")
	prefix := ""
	if dir != "" {
		prefix = dir + "/"
	}
	seen := map[string]string{}
	for p := range f.files {
		rest, ok := strings.CutPrefix(p, prefix)
		if !ok {
			continue
		}
		name, _, nested := strings.Cut(rest, "/")
		if nested {
			seen[prefix+name] = "tree"
		} else {
			seen[prefix+name] = "blob"
		}
	}
	paths := make([]string, 0, len(seen))
	for p := range seen {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	lo, hi := page(w, r, len(paths))
	out := []map[string]string{}
	for _, p := range paths[lo:hi] {
		out = append(out, map[string]string{"id": fakeSHA(p), "name": p[strings.LastIndex(p, "/")+1:], "type": seen[p], "path": p})
	}
	return out, 0
}

func (f *fakeGitLab) raw(_ http.ResponseWriter, r *http.Request) (any, int) {
	if !f.refExists(r.URL.Query().Get("ref")) {
		return notFound()
	}
	c, ok := f.files[r.PathValue("path")]
	if !ok {
		return notFound()
	}
	return c, 0
}

func (f *fakeGitLab) blame(_ http.ResponseWriter, r *http.Request) (any, int) {
	c, ok := f.files[r.PathValue("path")]
	if !ok || !f.refExists(r.URL.Query().Get("ref")) {
		return notFound()
	}
	lines := strings.Split(strings.TrimSuffix(c, "\n"), "\n")
	split := min(2, len(lines))
	rng := func(sha, name string, ls []string) map[string]any {
		return map[string]any{"commit": map[string]string{"id": fakeSHA(sha), "author_name": name}, "lines": ls}
	}
	out := []any{rng("c1", "Ada Lovelace", lines[:split])}
	if len(lines) > split {
		out = append(out, rng("c2", "Grace Hopper", lines[split:]))
	}
	return out, 0
}

func fixtureDiffs() []map[string]any {
	d := func(oldP, newP, diff string, nf, rn, del bool) map[string]any {
		return map[string]any{"old_path": oldP, "new_path": newP, "new_file": nf, "renamed_file": rn, "deleted_file": del, "diff": diff}
	}
	return []map[string]any{
		d("src/login.go", "src/login.go", "@@ -1,2 +1,3 @@\n package main\n+func login() {}\n \n", false, false, false),
		d("src/form.go", "src/form.go", "@@ -0,0 +1 @@\n+package main\n", true, false, false),
		d("old/readme.md", "docs/readme.md", "", false, true, false),
		d("src/legacy.go", "src/legacy.go", "@@ -1 +0,0 @@\n-package main\n", false, false, true),
	}
}

func (f *fakeGitLab) compare(_ http.ResponseWriter, r *http.Request) (any, int) {
	q := r.URL.Query()
	if !f.refExists(q.Get("from")) || !f.refExists(q.Get("to")) {
		return notFound()
	}
	return map[string]any{"commits": []any{}, "diffs": fixtureDiffs()}, 0
}

func (f *fakeGitLab) createBranch(_ http.ResponseWriter, r *http.Request) (any, int) {
	var b struct{ Branch, Ref string }
	_ = json.NewDecoder(r.Body).Decode(&b)
	if _, ok := f.branches[b.Branch]; ok {
		return map[string]string{"message": "Branch already exists"}, http.StatusBadRequest
	}
	if !f.refExists(b.Ref) {
		return map[string]string{"message": "Invalid reference name: " + b.Ref}, http.StatusBadRequest
	}
	f.branches[b.Branch] = f.branches[b.Ref]
	return map[string]string{"name": b.Branch}, http.StatusCreated
}

func (f *fakeGitLab) listMRs(w http.ResponseWriter, r *http.Request) (any, int) {
	q := r.URL.Query()
	var match []*fakeMR
	for _, m := range f.mrs {
		if s := q.Get("state"); s != "" && m.State != s {
			continue
		}
		if s := q.Get("source_branch"); s != "" && m.SourceBranch != s {
			continue
		}
		if s := q.Get("target_branch"); s != "" && m.TargetBranch != s {
			continue
		}
		match = append(match, m)
	}
	lo, hi := page(w, r, len(match))
	out := make([]*fakeMR, 0, hi-lo)
	out = append(out, match[lo:hi]...)
	return out, 0
}

func (f *fakeGitLab) openMR(_ http.ResponseWriter, r *http.Request) (any, int) {
	var b struct {
		SourceBranch string `json:"source_branch"`
		TargetBranch string `json:"target_branch"`
		Title        string `json:"title"`
		Description  string `json:"description"`
	}
	_ = json.NewDecoder(r.Body).Decode(&b)
	for _, m := range f.mrs {
		if m.State == "opened" && m.SourceBranch == b.SourceBranch && m.TargetBranch == b.TargetBranch {
			return map[string]string{"message": "Another open merge request already exists for this source branch: !" + strconv.Itoa(m.IID)}, http.StatusConflict
		}
	}
	if !f.refExists(b.SourceBranch) || !f.refExists(b.TargetBranch) {
		return map[string]string{"message": "branch does not exist"}, http.StatusBadRequest
	}
	iid := len(f.mrs) + 5
	m := &fakeMR{
		IID: iid, Title: b.Title, Description: b.Description, State: "opened",
		SourceBranch: b.SourceBranch, TargetBranch: b.TargetBranch, SHA: f.branches[b.SourceBranch],
		WebURL: "https://gitlab.com/acme/app/-/merge_requests/" + strconv.Itoa(iid),
	}
	f.mrs = append(f.mrs, m)
	return m, http.StatusCreated
}

func (f *fakeGitLab) mr(r *http.Request) *fakeMR {
	iid, err := strconv.Atoi(r.PathValue("iid"))
	if err != nil {
		return nil
	}
	for _, m := range f.mrs {
		if m.IID == iid {
			return m
		}
	}
	return nil
}

func (f *fakeGitLab) getMR(_ http.ResponseWriter, r *http.Request) (any, int) {
	if m := f.mr(r); m != nil {
		return m, 0
	}
	return notFound()
}

func (f *fakeGitLab) mrDiffs(w http.ResponseWriter, r *http.Request) (any, int) {
	if f.mr(r) == nil {
		return notFound()
	}
	all := fixtureDiffs()
	lo, hi := page(w, r, len(all))
	return all[lo:hi], 0
}

func (f *fakeGitLab) listNotes(w http.ResponseWriter, r *http.Request) (any, int) {
	m := f.mr(r)
	if m == nil {
		return notFound()
	}
	lo, hi := page(w, r, len(m.notes))
	return m.notes[lo:hi], 0
}

func (f *fakeGitLab) addNote(_ http.ResponseWriter, r *http.Request) (any, int) {
	m := f.mr(r)
	if m == nil {
		return notFound()
	}
	var b struct{ Body string }
	_ = json.NewDecoder(r.Body).Decode(&b)
	f.nextID++
	n := makeNote(f.nextID, b.Body, false, "forge-qa-bot")
	m.notes = append(m.notes, n)
	return n, http.StatusCreated
}

func (f *fakeGitLab) editNote(_ http.ResponseWriter, r *http.Request) (any, int) {
	m := f.mr(r)
	if m == nil {
		return notFound()
	}
	id, _ := strconv.Atoi(r.PathValue("note"))
	var b struct{ Body string }
	_ = json.NewDecoder(r.Body).Decode(&b)
	for i := range m.notes {
		if m.notes[i].ID == id {
			m.notes[i].Body = b.Body
			return m.notes[i], 0
		}
	}
	return notFound()
}

func (f *fakeGitLab) setStatus(_ http.ResponseWriter, r *http.Request) (any, int) {
	sha := r.PathValue("sha")
	if !isHex(sha) {
		return notFound()
	}
	var b struct {
		State       string `json:"state"`
		Name        string `json:"name"`
		TargetURL   string `json:"target_url"`
		Description string `json:"description"`
	}
	_ = json.NewDecoder(r.Body).Decode(&b)
	if n := len(f.statuses); n > 0 && f.statuses[n-1].SHA == sha && f.statuses[n-1].Name == b.Name && f.statuses[n-1].State == b.State && b.State == "pending" {
		return map[string]string{"message": "Cannot transition status via :enqueue from :pending"}, http.StatusBadRequest
	}
	f.statuses = append(f.statuses, fakeStatus{SHA: sha, Name: b.Name, State: b.State, TargetURL: b.TargetURL, Description: b.Description})
	return map[string]any{"id": len(f.statuses), "status": b.State, "name": b.Name, "target_url": b.TargetURL}, http.StatusCreated
}

func (f *fakeGitLab) search(w http.ResponseWriter, r *http.Request) (any, int) {
	q := r.URL.Query().Get("search")
	var paths []string
	for p, c := range f.files {
		if strings.Contains(c, q) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var out []map[string]any
	for _, p := range paths {
		for i, line := range strings.Split(f.files[p], "\n") {
			if strings.Contains(line, q) {
				out = append(out, map[string]any{"basename": strings.TrimSuffix(p, ".go"), "data": line, "path": p, "filename": p, "ref": "main", "startline": i + 1})
			}
		}
	}
	lo, hi := page(w, r, len(out))
	return out[lo:hi], 0
}

// moveHead gives MR iid a new head commit, as a push to its branch would.
func (f *fakeGitLab) moveHead(iid int, seed string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, m := range f.mrs {
		if m.IID == iid {
			m.SHA = fakeSHA(seed)
			f.branches[m.SourceBranch] = m.SHA
			return m.SHA
		}
	}
	return ""
}

var hexSHA = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

func isHex(s string) bool { return hexSHA.MatchString(s) }
