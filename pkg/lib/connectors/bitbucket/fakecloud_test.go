package bitbucket_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const cloudBase = "https://api.bitbucket.org/2.0"

// fakeCloud serves the Bitbucket Cloud 2.0 JSON shapes the adapter reads, backed
// by a model. It stands in for the vendor where a recording cannot be made here.
type fakeCloud struct{ *model }

var (
	cloudSrcRe     = regexp.MustCompile(`^/src/([^/]+)/(.*)$`)
	cloudHistRe    = regexp.MustCompile(`^/filehistory/([^/]+)/(.+)$`)
	cloudBranchRe  = regexp.MustCompile(`^/refs/branches/(.+)$`)
	cloudPRRe      = regexp.MustCompile(`^/pullrequests/(\d+)(/[a-z]+)?(?:/(\d+))?$`)
	cloudStatusRe  = regexp.MustCompile(`^/commit/([^/]+)/statuses/build$`)
	cloudCommitRe  = regexp.MustCompile(`^/commit/([^/]+)$`)
	cloudSpecRe    = regexp.MustCompile(`^/(diff|diffstat)/(.+)\.\.(.+)$`)
	cloudSearchURL = "/2.0/workspaces/acme/search/code"
)

func cloudTime(t time.Time) string { return t.Format("2006-01-02T15:04:05.000000+00:00") }

func (f fakeCloud) cloudPR(p *mpr) map[string]any {
	return map[string]any{
		"id": p.id, "title": p.title, "description": p.desc, "state": p.state,
		"created_on": cloudTime(p.created), "updated_on": cloudTime(p.updated),
		"author":      map[string]any{"display_name": p.author},
		"source":      map[string]any{"branch": map[string]any{"name": p.head}, "commit": map[string]any{"hash": p.sha}},
		"destination": map[string]any{"branch": map[string]any{"name": p.base}},
		"links":       map[string]any{"html": map[string]any{"href": "https://bitbucket.org/acme/app/pull-requests/" + strconv.Itoa(p.id)}},
	}
}

func (f fakeCloud) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(r)
	p := r.URL.EscapedPath()
	if p == cloudSearchURL {
		writeJSON(w, 200, map[string]any{"values": []any{
			map[string]any{"file": map[string]any{"path": "src/main.go"}},
			map[string]any{"file": map[string]any{"path": "src/main.go"}},
			map[string]any{"file": map[string]any{"path": "docs/guide.md"}},
		}})
		return
	}
	rest, ok := strings.CutPrefix(p, "/2.0/repositories/acme/app")
	if !ok {
		f.notFound(w)
		return
	}
	if rest == "" {
		writeJSON(w, 200, map[string]any{"full_name": "acme/app"})
		return
	}
	un := func(s string) string { v, _ := url.PathUnescape(s); return v }
	switch {
	case cloudSrcRe.MatchString(rest):
		m := cloudSrcRe.FindStringSubmatch(rest)
		f.src(w, un(m[1]), un(m[2]))
	case cloudHistRe.MatchString(rest):
		m := cloudHistRe.FindStringSubmatch(rest)
		hist := f.historyOf(un(m[1]), un(m[2]))
		vals := []any{}
		for _, c := range hist {
			vals = append(vals, map[string]any{
				"path": un(m[2]),
				"commit": map[string]any{"hash": c.sha, "author": map[string]any{
					"raw": c.author + " <" + strings.ToLower(strings.Fields(c.author)[0]) + ">",
				}},
			})
		}
		if len(vals) == 0 {
			f.notFound(w)
			return
		}
		writeJSON(w, 200, map[string]any{"values": vals})
	case cloudBranchRe.MatchString(rest):
		name := un(cloudBranchRe.FindStringSubmatch(rest)[1])
		sha, ok := f.branches[name]
		if !ok {
			f.notFound(w)
			return
		}
		writeJSON(w, 200, map[string]any{"name": name, "target": map[string]any{"hash": sha}})
	case rest == "/refs/branches" && r.Method == http.MethodPost:
		var b struct {
			Name   string `json:"name"`
			Target struct {
				Hash string `json:"hash"`
			} `json:"target"`
		}
		_ = json.Unmarshal(readBody(r), &b)
		if _, dup := f.branches[b.Name]; dup {
			writeJSON(w, 400, map[string]any{"error": map[string]any{"message": "branch already exists"}})
			return
		}
		f.branches[b.Name] = b.Target.Hash
		writeJSON(w, 201, map[string]any{"name": b.Name})
	case cloudStatusRe.MatchString(rest):
		var body map[string]any
		_ = json.Unmarshal(readBody(r), &body)
		body["sha"] = un(cloudStatusRe.FindStringSubmatch(rest)[1])
		f.statuses = append(f.statuses, body)
		writeJSON(w, 201, body)
	case cloudCommitRe.MatchString(rest):
		c, ok := f.resolve(un(cloudCommitRe.FindStringSubmatch(rest)[1]))
		if !ok {
			f.notFound(w)
			return
		}
		writeJSON(w, 200, map[string]any{"hash": c.sha})
	case cloudSpecRe.MatchString(rest):
		m := cloudSpecRe.FindStringSubmatch(rest)
		f.spec(w, m[1], un(m[2]), un(m[3]))
	case rest == "/pullrequests":
		f.listOrOpenPRs(w, r)
	case cloudPRRe.MatchString(rest):
		f.pr(w, r, cloudPRRe.FindStringSubmatch(rest))
	default:
		f.notFound(w)
	}
}

func (f fakeCloud) notFound(w http.ResponseWriter) {
	writeJSON(w, 404, map[string]any{"type": "error", "error": map[string]any{"message": "Resource not found"}})
}

func (f fakeCloud) src(w http.ResponseWriter, ref, path string) {
	c, ok := f.resolve(ref)
	if !ok {
		f.notFound(w)
		return
	}
	if path == "" || strings.HasSuffix(path, "/") {
		dir := strings.TrimSuffix(path, "/")
		names, isDir := dirEntries(c.files, dir)
		vals := []any{}
		for _, n := range names {
			e := map[string]any{"path": n, "type": "commit_file", "size": len(c.files[n])}
			if isDir[n] {
				e = map[string]any{"path": n, "type": "commit_directory"}
			}
			vals = append(vals, e)
		}
		writeJSON(w, 200, map[string]any{"values": vals, "pagelen": 100})
		return
	}
	body, ok := c.files[path]
	if !ok {
		f.notFound(w)
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(body))
}

func (f fakeCloud) spec(w http.ResponseWriter, kind, source, dest string) {
	// "source..destination" shows what source adds over destination.
	s, ok1 := f.resolve(source)
	d, ok2 := f.resolve(dest)
	if !ok1 || !ok2 {
		f.notFound(w)
		return
	}
	if kind == "diffstat" {
		vals := []any{}
		for _, n := range sortedKeys(s.files) {
			switch old, had := d.files[n]; {
			case !had:
				vals = append(vals, map[string]any{"status": "added", "new": map[string]any{"path": n}})
			case old != s.files[n]:
				vals = append(vals, map[string]any{"status": "modified", "old": map[string]any{"path": n}, "new": map[string]any{"path": n}})
			}
		}
		writeJSON(w, 200, map[string]any{"values": vals})
		return
	}
	w.Header().Set("Content-Type", "text/plain")
	fmt.Fprintf(w, "diff --git a/src/main.go b/src/main.go\n--- a/src/main.go\n+++ b/src/main.go\n@@ -1 +1 @@\n-%s\n+%s\n", strings.TrimSpace(d.files["src/main.go"]), strings.TrimSpace(s.files["src/main.go"]))
}

func (f fakeCloud) listOrOpenPRs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var b struct {
			Title       string `json:"title"`
			Description string `json:"description"`
			Source      struct{ Branch struct{ Name string } }
			Destination struct{ Branch struct{ Name string } }
		}
		_ = json.Unmarshal(readBody(r), &b)
		p := &mpr{id: f.nextPR, title: b.Title, desc: b.Description, state: "OPEN", head: b.Source.Branch.Name, base: b.Destination.Branch.Name,
			sha: f.branches[b.Source.Branch.Name], author: "FORGE-QA Bot", created: t0.Add(5 * time.Hour), updated: t0.Add(5 * time.Hour)}
		f.nextPR++
		f.prs = append(f.prs, p)
		writeJSON(w, 201, f.cloudPR(p))
		return
	}
	vals := []any{}
	for _, p := range f.prs {
		if p.state == "OPEN" {
			vals = append(vals, f.cloudPR(p))
		}
	}
	writeJSON(w, 200, map[string]any{"values": vals, "pagelen": 50})
}

func (f fakeCloud) pr(w http.ResponseWriter, r *http.Request, m []string) {
	id, _ := strconv.Atoi(m[1])
	p := f.prByID(id)
	if p == nil {
		f.notFound(w)
		return
	}
	if m[2] == "/comments" && m[3] != "" {
		f.editComment(w, r, id, m[3])
		return
	}
	switch m[2] {
	case "":
		writeJSON(w, 200, f.cloudPR(p))
	case "/diffstat":
		writeJSON(w, 200, map[string]any{"values": []any{
			map[string]any{"status": "modified", "old": map[string]any{"path": "src/main.go"}, "new": map[string]any{"path": "src/main.go"}},
			map[string]any{"status": "added", "new": map[string]any{"path": "docs/guide.md"}},
		}})
	case "/commits":
		writeJSON(w, 200, map[string]any{"values": []any{
			map[string]any{"hash": p.sha, "date": cloudTime(t0.Add(2 * time.Hour))},
		}})
	case "/comments":
		if r.Method == http.MethodPost {
			var b struct{ Content struct{ Raw string } }
			_ = json.Unmarshal(readBody(r), &b)
			c := &mcomment{id: f.nextCmt, raw: b.Content.Raw, user: "FORGE-QA Bot"}
			f.nextCmt++
			f.comments[id] = append(f.comments[id], c)
			writeJSON(w, 201, map[string]any{"id": c.id})
			return
		}
		vals := []any{}
		for _, c := range f.comments[id] {
			vals = append(vals, map[string]any{"id": c.id, "deleted": false, "content": map[string]any{"raw": c.raw}, "user": map[string]any{"display_name": c.user}})
		}
		writeJSON(w, 200, map[string]any{"values": vals})
	default:
		f.notFound(w)
	}
}

func (f fakeCloud) editComment(w http.ResponseWriter, r *http.Request, prID int, rawID string) {
	cid, _ := strconv.Atoi(rawID)
	for _, c := range f.comments[prID] {
		if c.id == cid && r.Method == http.MethodPut {
			var b struct{ Content struct{ Raw string } }
			_ = json.Unmarshal(readBody(r), &b)
			c.raw = b.Content.Raw
			writeJSON(w, 200, map[string]any{"id": c.id})
			return
		}
	}
	f.notFound(w)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}
