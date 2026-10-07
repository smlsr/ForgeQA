package bitbucket_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const dcBase = "https://bitbucket.fixture.test/stash"

// fakeDC serves the Bitbucket Data Center 1.0 JSON shapes the adapter reads.
type fakeDC struct{ *model }

var (
	dcBrowseRe = regexp.MustCompile(`^/browse(?:/(.*))?$`)
	dcRawRe    = regexp.MustCompile(`^/raw/(.+)$`)
	dcPRRe     = regexp.MustCompile(`^/pull-requests/(\d+)(/[a-z]+)?(?:/(\d+))?$`)
	dcStatusRe = regexp.MustCompile(`^/rest/build-status/1\.0/commits/([^/]+)$`)
	dcRepoPref = "/stash/rest/api/1.0/projects/HOS/repos/app"
)

// ms is the Data Center epoch-millisecond form of t, nudged until its 13 digits
// are not a Luhn-valid number: the cassette scrubber masks those as card numbers.
func ms(t time.Time) int64 {
	n := t.UnixMilli()
	for luhnValid(strconv.FormatInt(n, 10)) {
		n++
	}
	return n
}

func luhnValid(digits string) bool {
	sum, double := 0, false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if double {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

func (f fakeDC) dcPR(p *mpr) map[string]any {
	return map[string]any{
		"id": p.id, "title": p.title, "description": p.desc, "state": p.state,
		"createdDate": ms(p.created), "updatedDate": ms(p.updated),
		"author":  map[string]any{"user": map[string]any{"displayName": p.author}},
		"fromRef": map[string]any{"displayId": p.head, "latestCommit": p.sha},
		"toRef":   map[string]any{"displayId": p.base},
		"links":   map[string]any{"self": []any{map[string]any{"href": dcBase + "/projects/HOS/repos/app/pull-requests/" + strconv.Itoa(p.id)}}},
	}
}

func page(vals []any) map[string]any {
	return map[string]any{"values": vals, "size": len(vals), "isLastPage": true, "start": 0}
}

func (f fakeDC) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record(r)
	p := r.URL.EscapedPath()
	if sm := dcStatusRe.FindStringSubmatch(strings.TrimPrefix(p, "/stash")); sm != nil {
		var body map[string]any
		_ = json.Unmarshal(readBody(r), &body)
		body["sha"] = sm[1]
		f.statuses = append(f.statuses, body)
		w.WriteHeader(204)
		return
	}
	rest, ok := strings.CutPrefix(p, dcRepoPref)
	if !ok {
		f.notFound(w)
		return
	}
	un := func(s string) string { v, _ := url.PathUnescape(s); return v }
	q := r.URL.Query()
	switch {
	case rest == "":
		writeJSON(w, 200, map[string]any{"slug": "app", "project": map[string]any{"key": "HOS"}})
	case dcBrowseRe.MatchString(rest):
		f.browse(w, q, un(dcBrowseRe.FindStringSubmatch(rest)[1]))
	case dcRawRe.MatchString(rest):
		c, ok := f.resolve(q.Get("at"))
		body, has := c.files[un(dcRawRe.FindStringSubmatch(rest)[1])]
		if !ok || !has {
			f.notFound(w)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(body))
	case rest == "/branches" && r.Method == http.MethodGet:
		vals := []any{}
		for name := range f.branches {
			if strings.Contains(name, q.Get("filterText")) {
				vals = append(vals, map[string]any{"displayId": name})
			}
		}
		writeJSON(w, 200, page(vals))
	case rest == "/branches":
		var b struct{ Name, StartPoint string }
		_ = json.Unmarshal(readBody(r), &b)
		c, ok := f.resolve(b.StartPoint)
		if !ok {
			writeJSON(w, 404, map[string]any{"errors": []any{map[string]any{"message": "start point not found"}}})
			return
		}
		f.branches[b.Name] = c.sha
		writeJSON(w, 201, map[string]any{"displayId": b.Name})
	case rest == "/compare/changes":
		f.compare(w, q)
	case rest == "/compare/diff":
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("diff --git a/src/main.go b/src/main.go\n"))
	case rest == "/pull-requests":
		f.listOrOpenPRs(w, r)
	case dcPRRe.MatchString(rest):
		f.pr(w, r, dcPRRe.FindStringSubmatch(rest))
	default:
		f.notFound(w)
	}
}

func (f fakeDC) notFound(w http.ResponseWriter) {
	writeJSON(w, 404, map[string]any{"errors": []any{map[string]any{"message": "does not exist"}}})
}

func (f fakeDC) browse(w http.ResponseWriter, q url.Values, path string) {
	c, ok := f.resolve(q.Get("at"))
	if !ok {
		f.notFound(w)
		return
	}
	if body, isFile := c.files[path]; isFile {
		out := map[string]any{"size": len(body), "isLastPage": true, "start": 0}
		if q.Get("blame") == "true" {
			out["blame"] = f.blameSpans(path)
		}
		writeJSON(w, 200, out)
		return
	}
	names, isDir := dirEntries(c.files, path)
	if len(names) == 0 && path != "" {
		f.notFound(w)
		return
	}
	vals := []any{}
	for _, n := range names {
		name := n[strings.LastIndex(n, "/")+1:]
		e := map[string]any{"path": map[string]any{"name": name, "toString": name}, "type": "FILE", "size": len(c.files[n])}
		if isDir[n] {
			e = map[string]any{"path": map[string]any{"name": name, "toString": name}, "type": "DIRECTORY"}
		}
		vals = append(vals, e)
	}
	writeJSON(w, 200, map[string]any{"children": page(vals)})
}

// blameSpans is the Data Center blame of src/main.go at sha3, written out by hand
// so the Cloud derivation is checked against an independent answer.
func (f fakeDC) blameSpans(path string) []any {
	if path != "src/main.go" {
		return []any{}
	}
	span := func(name, commit string, line, n int) any {
		return map[string]any{"author": map[string]any{"name": strings.ToLower(strings.Fields(name)[0]), "displayName": name}, "commitHash": commit, "lineNumber": line, "spannedLines": n}
	}
	return []any{span("Ann Author", sha1, 1, 2), span("Bob Builder", sha2, 3, 2), span("Carol Coder", sha3, 5, 1)}
}

func (f fakeDC) compare(w http.ResponseWriter, q url.Values) {
	s, ok1 := f.resolve(q.Get("to"))
	d, ok2 := f.resolve(q.Get("from"))
	if !ok1 || !ok2 {
		f.notFound(w)
		return
	}
	vals := []any{}
	for _, n := range sortedKeys(s.files) {
		switch old, had := d.files[n]; {
		case !had:
			vals = append(vals, map[string]any{"path": map[string]any{"toString": n}, "type": "ADD"})
		case old != s.files[n]:
			vals = append(vals, map[string]any{"path": map[string]any{"toString": n}, "type": "MODIFY"})
		}
	}
	writeJSON(w, 200, page(vals))
}

func (f fakeDC) listOrOpenPRs(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodPost {
		var b struct {
			Title, Description string
			FromRef, ToRef     struct{ ID string }
			Reviewers          []any
		}
		_ = json.Unmarshal(readBody(r), &b)
		head := strings.TrimPrefix(b.FromRef.ID, "refs/heads/")
		p := &mpr{id: f.nextPR, title: b.Title, desc: b.Description, state: "OPEN", head: head, base: strings.TrimPrefix(b.ToRef.ID, "refs/heads/"),
			sha: f.branches[head], author: "FORGE-QA Bot", created: t0.Add(5 * time.Hour), updated: t0.Add(5 * time.Hour)}
		f.nextPR++
		f.prs = append(f.prs, p)
		writeJSON(w, 201, f.dcPR(p))
		return
	}
	vals := []any{}
	for _, p := range f.prs {
		if p.state == "OPEN" {
			vals = append(vals, f.dcPR(p))
		}
	}
	writeJSON(w, 200, page(vals))
}

func (f fakeDC) pr(w http.ResponseWriter, r *http.Request, m []string) {
	id, _ := strconv.Atoi(m[1])
	p := f.prByID(id)
	if p == nil {
		f.notFound(w)
		return
	}
	switch m[2] {
	case "":
		writeJSON(w, 200, f.dcPR(p))
	case "/changes":
		writeJSON(w, 200, page([]any{
			map[string]any{"path": map[string]any{"toString": "src/main.go"}, "type": "MODIFY"},
			map[string]any{"path": map[string]any{"toString": "docs/guide.md"}, "type": "ADD"},
		}))
	case "/commits":
		writeJSON(w, 200, page([]any{map[string]any{"id": p.sha, "authorTimestamp": ms(t0.Add(2 * time.Hour))}}))
	case "/activities":
		vals := []any{map[string]any{"action": "OPENED"}}
		for _, c := range f.comments[id] {
			vals = append(vals, map[string]any{"action": "COMMENTED", "comment": map[string]any{
				"id": c.id, "version": c.version, "text": c.raw, "author": map[string]any{"displayName": c.user},
			}})
		}
		writeJSON(w, 200, page(vals))
	case "/comments":
		if m[3] == "" {
			var b struct{ Text string }
			_ = json.Unmarshal(readBody(r), &b)
			c := &mcomment{id: f.nextCmt, raw: b.Text, user: "FORGE-QA Bot"}
			f.nextCmt++
			f.comments[id] = append(f.comments[id], c)
			writeJSON(w, 201, map[string]any{"id": c.id, "version": 0})
			return
		}
		cid, _ := strconv.Atoi(m[3])
		for _, c := range f.comments[id] {
			if c.id != cid {
				continue
			}
			var b struct {
				Text    string
				Version int
			}
			_ = json.Unmarshal(readBody(r), &b)
			if b.Version != c.version {
				writeJSON(w, 409, map[string]any{"errors": []any{map[string]any{"message": "stale comment version"}}})
				return
			}
			c.raw, c.version = b.Text, c.version+1
			writeJSON(w, 200, map[string]any{"id": c.id, "version": c.version})
			return
		}
		f.notFound(w)
	default:
		f.notFound(w)
	}
}
