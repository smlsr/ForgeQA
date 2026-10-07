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
)

const (
	dcSite = "https://bitbucket.example.test"
	dcRepo = "/rest/api/1.0/projects/HOS/repos/demo"
	dcPage = 2
)

var (
	reDCBrowse  = regexp.MustCompile(`^/browse(?:/(.*))?$`)
	reDCRaw     = regexp.MustCompile(`^/raw/(.+)$`)
	reDCPR      = regexp.MustCompile(`^/pull-requests/(\d+)(/changes|/activities|/comments(?:/(\d+))?)?$`)
	reDCStatus  = regexp.MustCompile(`^/rest/build-status/1\.0/commits/([^/]+)$`)
	reDCCompare = regexp.MustCompile(`^/compare/(diff|changes)$`)
)

// fakeDC serves the fixture repository the way Bitbucket Data Center 1.0 does.
type fakeDC struct{ m *model }

func (f fakeDC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.m.mu.Lock()
	defer f.m.mu.Unlock()
	path := r.URL.Path
	if reDCStatus.MatchString(path) && r.Method == http.MethodPost {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	rest, ok := strings.CutPrefix(path, dcRepo)
	if !ok {
		notFound(w)
		return
	}
	q := r.URL.Query()
	switch {
	case rest == "" && r.Method == http.MethodGet:
		writeJSON(w, 200, map[string]any{"slug": "demo", "project": map[string]any{"key": "HOS"}})
	case reDCBrowse.MatchString(rest):
		f.browse(w, r, reDCBrowse.FindStringSubmatch(rest)[1])
	case reDCRaw.MatchString(rest):
		p, _ := url.PathUnescape(reDCRaw.FindStringSubmatch(rest)[1])
		content, ok := f.m.file(q.Get("at"), p)
		if !ok {
			notFound(w)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, content)
	case reDCCompare.MatchString(rest):
		f.compare(w, reDCCompare.FindStringSubmatch(rest)[1], q)
	case rest == "/pull-requests":
		f.prs(w, r)
	case reDCPR.MatchString(rest):
		f.pr(w, r, reDCPR.FindStringSubmatch(rest))
	case rest == "/branches":
		f.branches(w, r)
	case rest == "/commits":
		if sha, ok := f.m.branches[q.Get("until")]; ok {
			writeJSON(w, 200, map[string]any{"values": []any{map[string]any{"id": sha}}, "isLastPage": true})
			return
		}
		notFound(w)
	default:
		notFound(w)
	}
}

// page serves items two at a time in Data Center's envelope; nest wraps it.
func (f fakeDC) page(w http.ResponseWriter, r *http.Request, items []any, nest string, extra map[string]any) {
	start, _ := strconv.Atoi(r.URL.Query().Get("start"))
	hi := start + dcPage
	if hi > len(items) {
		hi = len(items)
	}
	if start > len(items) {
		start = len(items)
	}
	p := map[string]any{"values": items[start:hi], "size": hi - start, "start": start, "isLastPage": hi >= len(items)}
	if hi < len(items) {
		p["nextPageStart"] = hi
	}
	if nest == "" {
		for k, v := range extra {
			p[k] = v
		}
		writeJSON(w, 200, p)
		return
	}
	out := map[string]any{nest: p}
	for k, v := range extra {
		out[k] = v
	}
	writeJSON(w, 200, out)
}

func (f fakeDC) browse(w http.ResponseWriter, r *http.Request, rawPath string) {
	p, _ := url.PathUnescape(rawPath)
	ref := r.URL.Query().Get("at")
	if content, ok := f.m.file(ref, p); ok && p != "" {
		extra := map[string]any{}
		if r.URL.Query().Get("blame") == "true" {
			extra["blame"] = f.blame(p, ref, content)
		}
		writeJSON(w, 200, map[string]any{"lines": []any{}, "start": 0, "isLastPage": true, "blame": extra["blame"]})
		return
	}
	entries, ok := f.m.list(ref, p)
	if !ok {
		notFound(w)
		return
	}
	dir := strings.Trim(p, "/")
	items := make([]any, 0, len(entries))
	for _, e := range entries {
		name := strings.TrimPrefix(e.path, dir+"/")
		if dir == "" {
			name = e.path
		}
		if e.dir {
			items = append(items, map[string]any{"path": map[string]any{"toString": name}, "type": "DIRECTORY"})
			continue
		}
		items = append(items, map[string]any{"path": map[string]any{"toString": name}, "type": "FILE", "size": e.size})
	}
	f.page(w, r, items, "children", map[string]any{"path": map[string]any{"toString": dir}})
}

// blame groups the hand-written attribution into spans, as Data Center does.
func (f fakeDC) blame(path, ref, content string) []any {
	if path != appPath || content != appHead {
		return []any{}
	}
	var out []any
	for i := 0; i < len(wantBlame); {
		j := i
		for j < len(wantBlame) && wantBlame[j] == wantBlame[i] {
			j++
		}
		out = append(out, map[string]any{
			"commitId": wantBlame[i].commit, "fromLineNumber": i + 1, "spannedLines": j - i,
			"author": map[string]any{"name": strings.ToLower(strings.Fields(wantBlame[i].author)[0]), "displayName": wantBlame[i].author},
		})
		i = j
	}
	return out
}

func (f fakeDC) compare(w http.ResponseWriter, kind string, q url.Values) {
	if q.Get("from") != sha1 || q.Get("to") != sha3 {
		notFound(w)
		return
	}
	if kind == "diff" {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, fixturePatch)
		return
	}
	writeJSON(w, 200, map[string]any{"isLastPage": true, "values": []any{
		map[string]any{"path": map[string]any{"toString": "docs/guide.md"}, "type": "ADD"},
		map[string]any{"path": map[string]any{"toString": appPath}, "type": "MODIFY"},
		map[string]any{"path": map[string]any{"toString": "old.txt"}, "type": "DELETE"},
		map[string]any{"path": map[string]any{"toString": "b.txt"}, "srcPath": map[string]any{"toString": "a.txt"}, "type": "MOVE"},
	}})
}

func dcPRJSON(p *fakePR) map[string]any {
	return map[string]any{
		"id": p.ID, "title": p.Title, "description": p.Desc, "state": p.State,
		"createdDate": p.Created.UnixMilli(), "updatedDate": p.Updated.UnixMilli(),
		"fromRef": map[string]any{"displayId": p.Head, "latestCommit": p.SHA},
		"toRef":   map[string]any{"displayId": p.Base},
		"links":   map[string]any{"self": []any{map[string]any{"href": fmt.Sprintf("%s/projects/HOS/repos/demo/pull-requests/%d", dcSite, p.ID)}}},
	}
}

func (f fakeDC) prs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		body := readBody(r)
		from := strings.TrimPrefix(body["fromRef"].(map[string]any)["id"].(string), "refs/heads/")
		to := strings.TrimPrefix(body["toRef"].(map[string]any)["id"].(string), "refs/heads/")
		p := &fakePR{ID: f.m.nextPR, Title: body["title"].(string), Head: from, Base: to, SHA: f.m.branches[from], State: "OPEN",
			Created: f.m.prs[0].Created.AddDate(0, 0, 2), Updated: f.m.prs[0].Created.AddDate(0, 0, 2)}
		f.m.nextPR++
		f.m.prs = append(f.m.prs, p)
		writeJSON(w, 201, dcPRJSON(p))
		return
	}
	var items []any
	for _, p := range f.m.prs {
		if p.State == "OPEN" {
			items = append(items, dcPRJSON(p))
		}
	}
	f.page(w, r, items, "", nil)
}

func (f fakeDC) pr(w http.ResponseWriter, r *http.Request, m []string) {
	id, _ := strconv.Atoi(m[1])
	p := f.m.pr(id)
	if p == nil {
		notFound(w)
		return
	}
	switch {
	case m[2] == "":
		writeJSON(w, 200, dcPRJSON(p))
	case m[2] == "/changes":
		var items []any
		types := map[string]string{"added": "ADD", "modified": "MODIFY"}
		for _, c := range changedFiles(id) {
			items = append(items, map[string]any{"path": map[string]any{"toString": c["path"]}, "type": types[c["status"]]})
		}
		f.page(w, r, items, "", nil)
	case m[2] == "/activities":
		items := []any{map[string]any{"action": "OPENED"}}
		for _, c := range f.m.comments[id] {
			items = append(items, map[string]any{"action": "COMMENTED", "comment": map[string]any{"id": c.ID, "version": c.Version, "text": c.Text}})
		}
		f.page(w, r, items, "", nil)
	case m[3] != "" && r.Method == http.MethodPut:
		cid, _ := strconv.Atoi(m[3])
		body := readBody(r)
		for _, c := range f.m.comments[id] {
			if c.ID == cid {
				if int(body["version"].(float64)) != c.Version {
					writeJSON(w, 409, map[string]any{"errors": []any{map[string]any{"message": "stale version"}}})
					return
				}
				c.Text = body["text"].(string)
				c.Version++
				writeJSON(w, 200, map[string]any{"id": c.ID, "version": c.Version})
				return
			}
		}
		notFound(w)
	case r.Method == http.MethodPost:
		c := &fakeComment{ID: f.m.nextCmt, Text: readBody(r)["text"].(string)}
		f.m.nextCmt++
		f.m.comments[id] = append(f.m.comments[id], c)
		writeJSON(w, 201, map[string]any{"id": c.ID, "version": 0})
	default:
		notFound(w)
	}
}

func (f fakeDC) branches(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		body := readBody(r)
		name := body["name"].(string)
		if _, dup := f.m.branches[name]; dup {
			writeJSON(w, 409, map[string]any{"errors": []any{map[string]any{"message": "branch exists"}}})
			return
		}
		start := body["startPoint"].(string)
		sha, ok := f.m.resolve(start)
		if !ok {
			notFound(w)
			return
		}
		f.m.branches[name] = sha
		writeJSON(w, 201, map[string]any{"displayId": name})
		return
	}
	filter := r.URL.Query().Get("filterText")
	names := make([]string, 0, len(f.m.branches))
	for name := range f.m.branches {
		if strings.Contains(name, filter) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	items := make([]any, 0, len(names))
	for _, name := range names {
		items = append(items, map[string]any{"displayId": name, "latestCommit": f.m.branches[name]})
	}
	f.page(w, r, items, "", nil)
}
