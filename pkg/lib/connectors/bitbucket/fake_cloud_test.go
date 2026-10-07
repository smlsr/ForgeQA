package bitbucket_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	cloudOrigin = "https://api.bitbucket.org"
	cloudAPI    = cloudOrigin + "/2.0"
	cloudRepo   = "/2.0/repositories/hos/demo"
	cloudPage   = 2
)

var (
	reSrc       = regexp.MustCompile(`^/src/([^/]+)/(.*)$`)
	reHistory   = regexp.MustCompile(`^/filehistory/([^/]+)/(.+)$`)
	reDiff      = regexp.MustCompile(`^/(diff|diffstat)/([^/]+)\.\.([^/]+)$`)
	rePR        = regexp.MustCompile(`^/pullrequests/(\d+)(/diffstat|/comments(?:/(\d+))?)?$`)
	reStatus    = regexp.MustCompile(`^/commit/([^/]+)/statuses/build$`)
	reBranch    = regexp.MustCompile(`^/refs/branches/(.+)$`)
	reCommitsOf = regexp.MustCompile(`^/commits/(.+)$`)
)

// fakeCloud serves the fixture repository the way Bitbucket Cloud 2.0 does.
type fakeCloud struct{ m *model }

func (f fakeCloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	path := r.URL.Path
	if strings.HasPrefix(path, "/2.0/workspaces/hos/search/code") {
		f.search(w, r)
		return
	}
	rest, ok := strings.CutPrefix(path, cloudRepo)
	if !ok {
		notFound(w)
		return
	}
	switch {
	case rest == "" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]any{"full_name": "hos/demo"})
	case reSrc.MatchString(rest):
		f.src(w, r, reSrc.FindStringSubmatch(rest))
	case reHistory.MatchString(rest):
		f.history(w, r, reHistory.FindStringSubmatch(rest))
	case reDiff.MatchString(rest):
		f.diff(w, reDiff.FindStringSubmatch(rest))
	case rest == "/pullrequests":
		f.prs(w, r)
	case rePR.MatchString(rest):
		f.pr(w, r, rePR.FindStringSubmatch(rest))
	case reStatus.MatchString(rest):
		writeJSON(w, 201, map[string]any{"key": "forge-qa"})
	case rest == "/refs/branches" && r.Method == http.MethodPost:
		f.createBranch(w, r)
	case reBranch.MatchString(rest):
		name, _ := url.PathUnescape(reBranch.FindStringSubmatch(rest)[1])
		if sha, ok := f.m.branches[name]; ok {
			writeJSON(w, 200, map[string]any{"name": name, "target": map[string]any{"hash": sha}})
			return
		}
		notFound(w)
	case reCommitsOf.MatchString(rest):
		name, _ := url.PathUnescape(reCommitsOf.FindStringSubmatch(rest)[1])
		if sha, ok := f.m.branches[name]; ok {
			writeJSON(w, 200, map[string]any{"values": []any{map[string]any{"hash": sha}}})
			return
		}
		notFound(w)
	default:
		notFound(w)
	}
}

// page serves items two at a time with a next link on the public host.
func (f fakeCloud) page(w http.ResponseWriter, r *http.Request, items []any) {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if n < 1 {
		n = 1
	}
	lo, hi := (n-1)*cloudPage, n*cloudPage
	if lo > len(items) {
		lo = len(items)
	}
	if hi > len(items) {
		hi = len(items)
	}
	out := map[string]any{"values": items[lo:hi], "page": n}
	if hi < len(items) {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(n+1))
		out["next"] = cloudOrigin + r.URL.Path + "?" + q.Encode()
	}
	writeJSON(w, 200, out)
}

func (f fakeCloud) src(w http.ResponseWriter, r *http.Request, m []string) {
	ref, _ := url.PathUnescape(m[1])
	p := m[2]
	if p == "" || strings.HasSuffix(p, "/") {
		entries, ok := f.m.list(ref, p)
		if !ok {
			notFound(w)
			return
		}
		items := make([]any, 0, len(entries))
		for _, e := range entries {
			if e.dir {
				items = append(items, map[string]any{"type": "commit_directory", "path": e.path})
				continue
			}
			items = append(items, map[string]any{"type": "commit_file", "path": e.path, "size": e.size})
		}
		f.page(w, r, items)
		return
	}
	content, ok := f.m.file(ref, p)
	if !ok {
		notFound(w)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = io.WriteString(w, content)
}

func (f fakeCloud) history(w http.ResponseWriter, r *http.Request, m []string) {
	ref, _ := url.PathUnescape(m[1])
	if m[2] != appPath || f.m.history(ref) == nil {
		notFound(w)
		return
	}
	var items []any
	for _, c := range f.m.history(ref) {
		items = append(items, map[string]any{
			"type": "commit_file", "path": appPath,
			"commit": map[string]any{"hash": c, "author": map[string]any{
				"raw": authors[c] + " <noreply>", "user": map[string]any{"display_name": authors[c]},
			}},
		})
	}
	f.page(w, r, items)
}

func (f fakeCloud) diff(w http.ResponseWriter, m []string) {
	if m[2] != sha3 || m[3] != sha1 {
		notFound(w)
		return
	}
	if m[1] == "diff" {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, fixturePatch)
		return
	}
	writeJSON(w, 200, map[string]any{"values": []any{
		map[string]any{"status": "added", "new": map[string]any{"path": "docs/guide.md"}},
		map[string]any{"status": "modified", "old": map[string]any{"path": appPath}, "new": map[string]any{"path": appPath}},
		map[string]any{"status": "removed", "old": map[string]any{"path": "old.txt"}},
		map[string]any{"status": "renamed", "old": map[string]any{"path": "a.txt"}, "new": map[string]any{"path": "b.txt"}},
	}})
}

func cloudPRJSON(p *fakePR) map[string]any {
	return map[string]any{
		"id": p.ID, "title": p.Title, "description": p.Desc, "state": p.State,
		"created_on": p.Created.Format(time.RFC3339Nano), "updated_on": p.Updated.Format(time.RFC3339Nano),
		"source":      map[string]any{"branch": map[string]any{"name": p.Head}, "commit": map[string]any{"hash": p.SHA}},
		"destination": map[string]any{"branch": map[string]any{"name": p.Base}},
		"links":       map[string]any{"html": map[string]any{"href": fmt.Sprintf("https://bitbucket.org/hos/demo/pull-requests/%d", p.ID)}},
	}
}

func (f fakeCloud) prs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		body := readBody(r)
		head := body["source"].(map[string]any)["branch"].(map[string]any)["name"].(string)
		base := body["destination"].(map[string]any)["branch"].(map[string]any)["name"].(string)
		p := &fakePR{ID: f.m.nextPR, Title: body["title"].(string), Head: head, Base: base, SHA: f.m.branches[head], State: "OPEN",
			Created: time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC), Updated: time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)}
		f.m.nextPR++
		f.m.prs = append(f.m.prs, p)
		writeJSON(w, 201, cloudPRJSON(p))
		return
	}
	list := append([]*fakePR(nil), f.m.prs...)
	if r.URL.Query().Get("sort") == "-updated_on" {
		sort.SliceStable(list, func(i, j int) bool { return list[i].Updated.After(list[j].Updated) })
	}
	items := make([]any, 0, len(list))
	for _, p := range list {
		if p.State == "OPEN" {
			items = append(items, cloudPRJSON(p))
		}
	}
	f.page(w, r, items)
}

func (f fakeCloud) pr(w http.ResponseWriter, r *http.Request, m []string) {
	id, _ := strconv.Atoi(m[1])
	p := f.m.pr(id)
	if p == nil {
		notFound(w)
		return
	}
	switch {
	case m[2] == "":
		writeJSON(w, 200, cloudPRJSON(p))
	case m[2] == "/diffstat":
		var items []any
		for _, c := range changedFiles(id) {
			items = append(items, map[string]any{"status": c["status"], "new": map[string]any{"path": c["path"]}})
		}
		f.page(w, r, items)
	case m[3] != "" && r.Method == http.MethodPut:
		cid, _ := strconv.Atoi(m[3])
		for _, c := range f.m.comments[id] {
			if c.ID == cid {
				c.Text = readBody(r)["content"].(map[string]any)["raw"].(string)
				writeJSON(w, 200, map[string]any{"id": c.ID})
				return
			}
		}
		notFound(w)
	case r.Method == http.MethodPost:
		c := &fakeComment{ID: f.m.nextCmt, Text: readBody(r)["content"].(map[string]any)["raw"].(string)}
		f.m.nextCmt++
		f.m.comments[id] = append(f.m.comments[id], c)
		writeJSON(w, 201, map[string]any{"id": c.ID})
	default:
		var items []any
		for _, c := range f.m.comments[id] {
			items = append(items, map[string]any{"id": c.ID, "deleted": false, "content": map[string]any{"raw": c.Text}})
		}
		f.page(w, r, items)
	}
}

func (f fakeCloud) createBranch(w http.ResponseWriter, r *http.Request) {
	body := readBody(r)
	name := body["name"].(string)
	hash := body["target"].(map[string]any)["hash"].(string)
	if _, dup := f.m.branches[name]; dup {
		writeJSON(w, 400, map[string]any{"error": "branch exists"})
		return
	}
	f.m.branches[name] = hash
	writeJSON(w, 201, map[string]any{"name": name})
}

func (f fakeCloud) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("search_query")
	term := strings.Fields(q)[0]
	var items []any
	paths := make([]string, 0)
	for p, c := range f.m.files[sha3] {
		if strings.Contains(c, term) {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range paths {
		items = append(items, map[string]any{"type": "code_search_result", "file": map[string]any{"path": p}})
	}
	f.page(w, r, items)
}
