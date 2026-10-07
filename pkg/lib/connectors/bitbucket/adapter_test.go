package bitbucket_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/bitbucket"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func stub(t testing.TB, kind string, h http.HandlerFunc) *bitbucket.Adapter {
	t.Helper()
	return newAdapter(t, kind, handlerTransport{h})
}

func TestBitbucket_AC5_NewRejectsBadConfig(t *testing.T) {
	rt := handlerTransport{newHost(kindCloud).h}
	cases := map[string]struct {
		kind string
		mut  func(map[string]any)
		cfg  func() map[string]any
	}{
		"cloud without workspace": {kind: kindCloud, cfg: cloudConfig, mut: func(m map[string]any) { delete(m, "workspace") }},
		"cloud without repo":      {kind: kindCloud, cfg: cloudConfig, mut: func(m map[string]any) { delete(m, "repo") }},
		"dc without baseUrl":      {kind: kindDC, cfg: dcConfig, mut: func(m map[string]any) { delete(m, "baseUrl") }},
		"dc without projectKey":   {kind: kindDC, cfg: dcConfig, mut: func(m map[string]any) { delete(m, "projectKey") }},
		"bad jira key":            {kind: kindCloud, cfg: cloudConfig, mut: func(m map[string]any) { m["jiraKey"] = "not a key" }},
		"unknown kind":            {kind: "github", cfg: cloudConfig, mut: func(map[string]any) {}},
	}
	for name, c := range cases {
		cfg := c.cfg()
		c.mut(cfg)
		raw, _ := json.Marshal(cfg)
		_, err := bitbucket.New(connectors.Spec{Kind: c.kind, Config: raw, Secret: connectors.NewSecret(fixtureToken), HTTP: httpClient(rt)}, testVault)
		if !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
	raw, _ := json.Marshal(cloudConfig())
	if _, err := bitbucket.New(connectors.Spec{Kind: kindCloud, Config: raw, HTTP: httpClient(rt)}, testVault); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("no secret: err = %v, want ErrInvalid", err)
	}
	if _, err := bitbucket.New(connectors.Spec{Kind: kindCloud, Config: []byte("{"), Secret: connectors.NewSecret("x")}, testVault); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("bad json: err = %v, want ErrInvalid", err)
	}
}

func TestBitbucket_AC5_TicketKeyExtractionTable(t *testing.T) {
	cases := []struct {
		name  string
		texts []string
		want  string
	}{
		{"feature branch", []string{"feature/HOS-7-add-login"}, "HOS-7"},
		{"bare key branch", []string{"HOS-7"}, "HOS-7"},
		{"lower case branch", []string{"bugfix/hos-7_fix-typo"}, "HOS-7"},
		{"title prefix", []string{"main", "HOS-7: Add login"}, "HOS-7"},
		{"bracketed title", []string{"main", "[HOS-7] Add login"}, "HOS-7"},
		{"user prefix branch", []string{"users/jdoe/HOS-70-thing"}, "HOS-70"},
		{"two keys, first wins", []string{"main", "HOS-7, HOS-8 together"}, "HOS-7"},
		{"other project first", []string{"main", "Fixes ABC-9 and HOS-123"}, "HOS-123"},
		{"branch beats title", []string{"feature/HOS-3-x", "HOS-4 title"}, "HOS-3"},
		{"description only", []string{"main", "Add login", "Closes HOS-55."}, "HOS-55"},
		{"quoted revert", []string{"revert-1", `Revert "HOS-7 Add login"`}, "HOS-7"},
		{"dash separated", []string{"release/2026-10/hos-12-hotfix"}, "HOS-12"},
		{"other project only", []string{"feature/ABC-7-x", "ABC-8"}, ""},
		{"prefixed word", []string{"feature/XHOS-7"}, ""},
		{"no number", []string{"feature/HOS-"}, ""},
		{"no key at all", []string{"release/2026.10", "bump deps"}, ""},
		{"empty", nil, ""},
	}
	if len(cases) < 12 {
		t.Fatal("the table must hold at least 12 forms")
	}
	for _, c := range cases {
		if got := bitbucket.ExtractTicketKey("HOS", c.texts...); got != c.want {
			t.Errorf("%s: ExtractTicketKey(%q) = %q, want %q", c.name, c.texts, got, c.want)
		}
	}
	for _, bad := range []string{"", "HOS-", "H O S", "1ABC", "A.B"} {
		if got := bitbucket.ExtractTicketKey(bad, "HOS-7 ABC-1"); got != "" {
			t.Errorf("jiraKey %q extracted %q, want extraction off", bad, got)
		}
	}
}

func TestBitbucket_AC5_PollReturnsEachChangeOnceAndAdvancesTheWatermark(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, h, _ := live(t, kind)
			ctx := context.Background()
			// stamp is the time the host reports for t: Data Center rounds to
			// epoch milliseconds and the fixture nudges them.
			stamp := func(v time.Time) time.Time {
				if kind == kindDC {
					return time.UnixMilli(ms(v)).UTC()
				}
				return v
			}
			h.mu.Lock()
			h.prs[0].created, h.prs[0].updated = t0.Add(30*time.Minute), t0.Add(4*time.Hour)
			h.prs = append(h.prs, &mpr{id: 13, title: "HOS-8 Other", state: "OPEN", head: "feature/HOS-8-other", base: "main", sha: sha2,
				author: "Bob Builder", created: t0.Add(time.Hour), updated: t0.Add(time.Hour)})
			h.mu.Unlock()

			res, err := a.Poll(ctx, time.Time{})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Events) != 2 || res.Events[0].Kind != bitbucket.KindPROpened || res.Events[1].Kind != bitbucket.KindPROpened {
				t.Fatalf("baseline events = %+v, want both open pull requests as pr_opened", res.Events)
			}
			if got := res.Events[0]; got.PRID != "12" || got.TicketKey != "HOS-7" || got.HeadSHA != sha3 || got.Branch != "feature/HOS-7-fmt" {
				t.Errorf("event 0 = %+v", got)
			}
			if want := stamp(t0.Add(4 * time.Hour)); !res.Watermark.Equal(want) {
				t.Fatalf("baseline watermark = %v, want the newest update %v", res.Watermark, want)
			}

			again, err := a.Poll(ctx, res.Watermark)
			if err != nil {
				t.Fatal(err)
			}
			if len(again.Events) != 0 || !again.Watermark.Equal(res.Watermark) {
				t.Errorf("second poll = %+v, want nothing new and the same watermark", again)
			}

			h.mu.Lock()
			h.prs[0].updated = t0.Add(6 * time.Hour)
			h.prs[0].sha = sha1
			h.mu.Unlock()
			upd, err := a.Poll(ctx, res.Watermark)
			if err != nil {
				t.Fatal(err)
			}
			if len(upd.Events) != 1 || upd.Events[0].Kind != bitbucket.KindPRUpdated || upd.Events[0].PRID != "12" || upd.Events[0].HeadSHA != sha1 {
				t.Fatalf("after an update = %+v, want one pr_updated for #12", upd.Events)
			}
			if want := stamp(t0.Add(6 * time.Hour)); !upd.Watermark.Equal(want) {
				t.Errorf("watermark = %v, want %v", upd.Watermark, want)
			}

			// #13 did not change since the watermark, but its branch holds a commit
			// newer than it: the commit listing finds it.
			since := t0.Add(90 * time.Minute)
			push, err := a.Poll(ctx, since)
			if err != nil {
				t.Fatal(err)
			}
			kinds := map[string]bitbucket.Event{}
			for _, e := range push.Events {
				kinds[e.PRID] = e
			}
			if e := kinds["13"]; e.Kind != bitbucket.KindPush || e.HeadSHA != sha2 || e.TicketKey != "HOS-8" {
				t.Errorf("#13 = %+v, want a push event on the open branch", e)
			}
			if e := kinds["12"]; e.Kind != bitbucket.KindPRUpdated {
				t.Errorf("#12 = %+v, want pr_updated", e)
			}
		})
	}
}

func TestBitbucket_AC5_BlameFollowsLinesBackThroughHistory(t *testing.T) {
	a, _, _ := live(t, kindCloud)
	ctx := context.Background()
	lines, err := a.Blame(ctx, sha2, "src/main.go")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range lines {
		got = append(got, l.Author)
	}
	want := []string{"Ann Author", "Ann Author", "Bob Builder", "Bob Builder", "Ann Author"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("blame at commit 2 = %v, want %v", got, want)
	}
	if _, err := a.Blame(ctx, "main", "no/such.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown path err = %v, want ErrNotFound", err)
	}
	if _, err := a.Blame(ctx, "", "src/main.go"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty ref err = %v, want ErrInvalid", err)
	}
	single, err := a.Blame(ctx, "main", "README.md")
	if err != nil || len(single) != 1 || single[0].Commit != sha1 {
		t.Errorf("README blame = %+v, %v; want its one line on the first commit", single, err)
	}
}

func TestBitbucket_AC5_DiffReturnsPatchAndRenameAwareFiles(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, _, cap := live(t, kind)
			d, err := a.Diff(context.Background(), sha1, sha3)
			if err != nil {
				t.Fatal(err)
			}
			want := []common.ChangedFile{{Path: "docs/guide.md", Status: "added"}, {Path: "src/main.go", Status: "modified"}}
			if !reflect.DeepEqual(d.Files, want) {
				t.Errorf("files = %+v, want %+v", d.Files, want)
			}
			if !strings.Contains(d.Patch, "diff --git") {
				t.Errorf("patch = %q", d.Patch)
			}
			if kind == kindCloud {
				if n := len(cap.matching(http.MethodGet, "/diff/"+sha3+".."+sha1)); n != 1 {
					t.Errorf("cloud diff spec: %d calls to /diff/head..base, want 1: %+v", n, cap.all())
				}
			}
			if _, err := a.Diff(context.Background(), "", sha3); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("empty base err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestBitbucket_AC5_ChangedFileStatusesFromBothHosts(t *testing.T) {
	cloud := stub(t, kindCloud, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"values": []any{
			map[string]any{"status": "renamed", "old": map[string]any{"path": "a.go"}, "new": map[string]any{"path": "b.go"}},
			map[string]any{"status": "removed", "old": map[string]any{"path": "gone.go"}, "new": nil},
		}})
	})
	dcA := stub(t, kindDC, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, page([]any{
			map[string]any{"path": map[string]any{"toString": "b.go"}, "srcPath": map[string]any{"toString": "a.go"}, "type": "MOVE"},
			map[string]any{"path": map[string]any{"toString": "gone.go"}, "type": "DELETE"},
			map[string]any{"path": map[string]any{"toString": "copy.go"}, "type": "COPY"},
		}))
	})
	want := []common.ChangedFile{{Path: "b.go", OldPath: "a.go", Status: "renamed"}, {Path: "gone.go", Status: "deleted"}}
	d, err := cloud.GetPRDetail(context.Background(), "5")
	if err != nil || !reflect.DeepEqual(d.Files, want) {
		t.Errorf("cloud files = %+v, %v; want %+v", d.Files, err, want)
	}
	if d, err := dcA.GetPRDetail(context.Background(), "5"); err != nil || len(d.Files) != 3 || d.Files[0] != want[0] || d.Files[1] != want[1] || d.Files[2].Status != "added" {
		t.Errorf("dc files = %+v, %v", d.Files, err)
	}
}

func TestBitbucket_AC5_SearchCloudIsServerSideAndDataCenterGrepsTheClone(t *testing.T) {
	a, _, cap := live(t, kindCloud)
	files, err := a.Search(context.Background(), "fmt.Sprint")
	if err != nil {
		t.Fatal(err)
	}
	want := []common.RepoFile{{Path: "src/main.go"}, {Path: "docs/guide.md"}}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("cloud search = %+v, want %+v (deduplicated)", files, want)
	}
	if q := cap.all()[0].Query; !strings.Contains(q, "repo%3Aapp") || !strings.Contains(q, "fmt.Sprint") {
		t.Errorf("cloud search query = %s, want it scoped to the repository", q)
	}
	if _, err := a.Search(context.Background(), "  "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("blank query err = %v, want ErrInvalid", err)
	}

	var gotDir, gotQuery string
	cfg := dcConfig()
	cfg["cloneDir"] = "/clones/app"
	dcA := newAdapterWith(t, kindDC, cfg, handlerTransport{newHost(kindDC).h}, bitbucket.WithLocalSearch(
		func(_ context.Context, dir, q string) ([]common.RepoFile, error) {
			gotDir, gotQuery = dir, q
			return []common.RepoFile{{Path: "src/main.go"}}, nil
		}))
	if files, err := dcA.Search(context.Background(), "needle"); err != nil || len(files) != 1 || gotDir != "/clones/app" || gotQuery != "needle" {
		t.Errorf("dc search = %+v, %v (dir %q, query %q)", files, err, gotDir, gotQuery)
	}
	noClone := newAdapter(t, kindDC, handlerTransport{newHost(kindDC).h})
	if _, err := noClone.Search(context.Background(), "needle"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("dc search without cloneDir err = %v, want ErrInvalid", err)
	}
}

func TestBitbucket_AC5_DataCenterSearchRunsRipgrepOnTheClone(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep is not installed")
	}
	dir := t.TempDir()
	for name, body := range map[string]string{"a/one.go": "needle here\n", "b/two.go": "nothing\n", "three.md": "a needle too\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := dcConfig()
	cfg["cloneDir"] = dir
	a := newAdapterWith(t, kindDC, cfg, handlerTransport{newHost(kindDC).h})
	got, err := a.Search(context.Background(), "needle")
	want := []common.RepoFile{{Path: "a/one.go"}, {Path: "three.md"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("search = %+v, %v; want %+v", got, err, want)
	}
	if none, err := a.Search(context.Background(), "absent-text"); err != nil || len(none) != 0 {
		t.Errorf("no match = %+v, %v; want an empty result", none, err)
	}
	if odd, err := a.Search(context.Background(), "-e --files"); err != nil || len(odd) != 0 {
		t.Errorf("a query that looks like a flag = %+v, %v; want it searched as text", odd, err)
	}
}

func TestBitbucket_AC5_CreateBranchResolvesTheStartRefAndLeavesExistingAlone(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			a, h, cap := live(t, kind)
			ctx := context.Background()
			if err := a.CreateBranch(ctx, "qa/T-9/pass1", "main"); err != nil {
				t.Fatal(err)
			}
			if h.branches["qa/T-9/pass1"] != sha3 {
				t.Errorf("branch points at %q, want the head of main", h.branches["qa/T-9/pass1"])
			}
			if err := a.CreateBranch(ctx, "qa/T-9/from-sha", sha1); err != nil {
				t.Fatal(err)
			}
			if h.branches["qa/T-9/from-sha"] != sha1 {
				t.Errorf("branch from a sha points at %q", h.branches["qa/T-9/from-sha"])
			}
			cap.reset()
			if err := a.CreateBranch(ctx, "qa/T-9/pass1", sha1); err != nil {
				t.Fatal(err)
			}
			for _, r := range cap.all() {
				if r.Method != http.MethodGet {
					t.Errorf("existing branch: %s %s", r.Method, r.Path)
				}
			}
			if h.branches["qa/T-9/pass1"] != sha3 {
				t.Error("an existing branch was moved")
			}
			if err := a.CreateBranch(ctx, "qa/T-9/bad", "no-such-ref"); !errors.Is(err, ports.ErrNotFound) {
				t.Errorf("unknown start ref err = %v, want ErrNotFound", err)
			}
			if err := a.CreateBranch(ctx, "", "main"); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("empty name err = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestBitbucket_AC5_ExistingBranchRaceIsNotAnError(t *testing.T) {
	cloud := stub(t, kindCloud, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/refs/branches/main"):
			writeJSON(w, 200, map[string]any{"target": map[string]any{"hash": sha3}})
		case r.Method == http.MethodGet:
			writeJSON(w, 404, map[string]any{"error": map[string]any{"message": "no"}})
		default:
			writeJSON(w, 400, map[string]any{"error": map[string]any{"message": "Branch already exists"}})
		}
	})
	if err := cloud.CreateBranch(context.Background(), "x", "main"); err != nil {
		t.Errorf("cloud: %v", err)
	}
	dcA := stub(t, kindDC, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			writeJSON(w, 200, page(nil))
			return
		}
		writeJSON(w, 409, map[string]any{"errors": []any{map[string]any{"message": "exists"}}})
	})
	if err := dcA.CreateBranch(context.Background(), "x", "main"); err != nil {
		t.Errorf("dc: %v", err)
	}
}

func TestBitbucket_AC5_OpenPRSendsTheConfiguredReviewers(t *testing.T) {
	for _, kind := range allKinds {
		t.Run(kind, func(t *testing.T) {
			cfg := cloudConfig()
			reviewers := []string{"{1234abcd-0000-4000-8000-00000000abcd}", "712020:aaaa"}
			if kind == kindDC {
				cfg, reviewers = dcConfig(), []string{"ann", "bob"}
			}
			cfg["reviewers"] = reviewers
			h := newHost(kind)
			c := &capture{next: handlerTransport{h.h}}
			a := newAdapterWith(t, kind, cfg, c)
			pr, err := a.OpenPR(context.Background(), "feature/HOS-7-fmt", "release", "QA: HOS-7", "body")
			if err != nil {
				t.Fatal(err)
			}
			if pr.ID != "13" || pr.Head != "feature/HOS-7-fmt" || pr.Base != "release" {
				t.Errorf("pull request = %+v", pr)
			}
			posts := c.matching(http.MethodPost, "")
			if len(posts) != 1 {
				t.Fatalf("%d POSTs, want 1", len(posts))
			}
			body := mustJSON(t, posts[0].Body)
			rs, _ := body["reviewers"].([]any)
			if len(rs) != 2 || body["title"] != "QA: HOS-7" {
				t.Fatalf("body = %s", posts[0].Body)
			}
			first, _ := rs[0].(map[string]any)
			if kind == kindCloud && (first["uuid"] != reviewers[0] || mustJSONItem(rs[1])["account_id"] != reviewers[1]) {
				t.Errorf("cloud reviewers = %v", rs)
			}
			if kind == kindDC && mustJSONItem(first["user"])["name"] != "ann" {
				t.Errorf("dc reviewers = %v", rs)
			}
			if _, err := a.OpenPR(context.Background(), "", "main", "t", ""); !errors.Is(err, ports.ErrInvalid) {
				t.Errorf("empty head err = %v, want ErrInvalid", err)
			}
		})
	}
}

func mustJSONItem(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func TestBitbucket_AC5_RefsWithSlashesAreEscapedInPaths(t *testing.T) {
	a, _, cap := live(t, kindCloud)
	if _, err := a.GetFile(context.Background(), "feature/HOS-7-fmt", "src/main.go"); err != nil {
		t.Fatal(err)
	}
	if p := cap.all()[0].Path; !strings.HasSuffix(p, "/src/feature%2FHOS-7-fmt/src/main.go") {
		t.Errorf("path = %s, want the ref escaped and the file path kept", p)
	}
}

func TestBitbucket_AC5_UnknownPullRequestIdsAreNotFound(t *testing.T) {
	for _, kind := range allKinds {
		a, _, cap := live(t, kind)
		for _, id := range []string{"999999", "abc", "", "-3", "../x"} {
			if _, err := a.GetPR(context.Background(), id); !errors.Is(err, ports.ErrNotFound) {
				t.Errorf("%s GetPR(%q) err = %v, want ErrNotFound", kind, id, err)
			}
		}
		for _, r := range cap.all() {
			if strings.Contains(r.Path, "abc") || strings.Contains(r.Path, "..") {
				t.Errorf("%s: a malformed id reached the host: %s", kind, r.Path)
			}
		}
	}
}

func TestBitbucket_AC5_HostErrorsMapToThePortSentinels(t *testing.T) {
	cases := []struct {
		status int
		is     error
	}{
		{401, bitbucket.ErrUnauthorized}, {403, bitbucket.ErrUnauthorized}, {404, ports.ErrNotFound},
		{409, ports.ErrConflict}, {400, ports.ErrInvalid}, {422, ports.ErrInvalid},
	}
	for _, kind := range allKinds {
		for _, c := range cases {
			a := stub(t, kind, func(w http.ResponseWriter, r *http.Request) {
				writeJSON(w, c.status, map[string]any{"error": map[string]any{"message": "nope " + strings.Repeat("x", 500)}})
			})
			_, err := a.GetPR(context.Background(), "5")
			var he *bitbucket.HTTPError
			if !errors.Is(err, c.is) || !errors.As(err, &he) || he.Status != c.status {
				t.Errorf("%s status %d: err = %v, want %v", kind, c.status, err, c.is)
			}
			if err != nil && len(err.Error()) > 400 {
				t.Errorf("error message is %d bytes, want it bounded", len(err.Error()))
			}
		}
	}
}

func TestBitbucket_AC5_RetriesAfter429AndReportsPersistentServerErrors(t *testing.T) {
	var calls atomic.Int32
	a := stub(t, kindCloud, func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		writeJSON(w, 200, map[string]any{"id": 5, "title": "ok", "state": "OPEN"})
	})
	pr, err := a.GetPR(context.Background(), "5")
	if err != nil || pr.Title != "ok" || calls.Load() != 2 {
		t.Errorf("pr = %+v, err = %v, calls = %d; want a retry and a result", pr, err, calls.Load())
	}
	down := stub(t, kindDC, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) })
	_, err = down.GetPR(context.Background(), "5")
	var he *bitbucket.HTTPError
	if !errors.As(err, &he) || he.Status != 503 {
		t.Errorf("persistent 503: err = %v, want an HTTPError with status 503", err)
	}
}

func TestBitbucket_AC5_PaginationFollowsNextLinksAndStartOffsets(t *testing.T) {
	var hosts []string
	cloudA := stub(t, kindCloud, func(w http.ResponseWriter, r *http.Request) {
		hosts = append(hosts, r.URL.Host)
		if r.URL.Query().Get("page") == "2" {
			writeJSON(w, 200, map[string]any{"values": []any{map[string]any{"id": 2, "title": "two"}}})
			return
		}
		writeJSON(w, 200, map[string]any{"values": []any{map[string]any{"id": 1, "title": "one"}}, "next": cloudBase + "/repositories/acme/app/pullrequests?page=2"})
	})
	prs, err := cloudA.ListPRs(context.Background())
	if err != nil || len(prs) != 2 || prs[1].ID != "2" {
		t.Errorf("cloud pages = %+v, %v", prs, err)
	}
	foreign := stub(t, kindCloud, func(w http.ResponseWriter, r *http.Request) {
		hosts = append(hosts, r.URL.Host)
		writeJSON(w, 200, map[string]any{"values": []any{}, "next": "https://elsewhere.example.test/steal"})
	})
	if _, err := foreign.ListPRs(context.Background()); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("foreign next link err = %v, want ErrInvalid", err)
	}
	for _, h := range hosts {
		if h != "api.bitbucket.org" {
			t.Errorf("a request went to %s", h)
		}
	}

	dcA := stub(t, kindDC, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("start") == "2" {
			writeJSON(w, 200, map[string]any{"values": []any{map[string]any{"id": 2}}, "isLastPage": true})
			return
		}
		writeJSON(w, 200, map[string]any{"values": []any{map[string]any{"id": 1}}, "isLastPage": false, "nextPageStart": 2})
	})
	if prs, err := dcA.ListPRs(context.Background()); err != nil || len(prs) != 2 {
		t.Errorf("dc pages = %+v, %v", prs, err)
	}
}

func TestBitbucket_AC5_AuthUsesBearerOrBasic(t *testing.T) {
	a, _, cap := live(t, kindCloud)
	if _, err := a.GetPR(context.Background(), "12"); err != nil {
		t.Fatal(err)
	}
	if got := cap.all()[0].Auth; got != "Bearer "+fixtureToken {
		t.Errorf("token auth = %q", got)
	}
	cfg := cloudConfig()
	cfg["username"] = "ann"
	c := &capture{next: handlerTransport{newHost(kindCloud).h}}
	basic := newAdapterWith(t, kindCloud, cfg, c)
	if _, err := basic.GetPR(context.Background(), "12"); err != nil {
		t.Fatal(err)
	}
	if got := c.all()[0].Auth; !strings.HasPrefix(got, "Basic ") {
		t.Errorf("app password auth = %q, want Basic", got)
	}
}

func TestBitbucket_AC5_RegistryBuildsBothKindsAndProbeNeverLeaksTheSecret(t *testing.T) {
	redact.ResetSecrets()
	t.Cleanup(redact.ResetSecrets)
	cloudHost, dcHost := newHost(kindCloud), newHost(kindDC)
	route := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Host == "api.bitbucket.org" {
			cloudHost.h.ServeHTTP(w, r)
			return
		}
		dcHost.h.ServeHTTP(w, r)
	})
	cloudCfg, _ := json.Marshal(cloudConfig())
	dcCfg, _ := json.Marshal(dcConfig())
	badCfg, _ := json.Marshal(map[string]any{"workspace": "acme"})
	rows := func(rs ...connectors.Row) *connectors.MemoryStore { return connectors.NewMemoryStore(rs...) }
	mk := func(id, kind string, cfg []byte, ref string) connectors.Row {
		return connectors.Row{ID: id, ProjectID: "p-hos", Kind: kind, Name: id, SecretRef: ref, Config: cfg, Enabled: true}
	}

	reg := connectors.NewRegistry(rows(mk("c1", kindCloud, cloudCfg, "env:BB_TOKEN")), testVault, connectors.WithHTTPClient(httpClient(handlerTransport{route})))
	bitbucket.Register(reg, testVault)
	if got := strings.Join(reg.Kinds(), ","); got != "bitbucket,bitbucket_dc" {
		t.Errorf("registered kinds = %s", got)
	}
	res, err := reg.ForProject(context.Background(), "p-hos")
	if err != nil || res.Scm == nil || len(res.Skipped) != 0 {
		t.Fatalf("ForProject = %+v, %v", res, err)
	}
	if _, ok := res.Scm.(*bitbucket.Adapter); !ok {
		t.Errorf("scm is %T", res.Scm)
	}
	if p, err := reg.Probe(context.Background(), "p-hos", "c1"); err != nil || !p.OK || p.Detail != "acme/app" {
		t.Errorf("cloud probe = %+v, %v", p, err)
	}

	regDC := connectors.NewRegistry(rows(mk("c2", kindDC, dcCfg, "env:BB_TOKEN")), testVault, connectors.WithHTTPClient(httpClient(handlerTransport{route})))
	bitbucket.Register(regDC, testVault)
	if p, err := regDC.Probe(context.Background(), "p-hos", "c2"); err != nil || !p.OK || p.Detail != "HOS/app" {
		t.Errorf("dc probe = %+v, %v", p, err)
	}

	echo := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 401, map[string]any{"error": map[string]any{"message": "bad credentials " + r.Header.Get("Authorization")}})
	})
	regBad := connectors.NewRegistry(rows(mk("c3", kindCloud, cloudCfg, "env:BB_TOKEN"), mk("c4", kindCloud, badCfg, "env:BB_TOKEN"), mk("c5", kindDC, dcCfg, "env:NOPE")),
		testVault, connectors.WithHTTPClient(httpClient(handlerTransport{echo})))
	bitbucket.Register(regBad, testVault)
	p, err := regBad.Probe(context.Background(), "p-hos", "c3")
	if err != nil || p.OK || !strings.Contains(p.Detail, "401") {
		t.Errorf("unauthorized probe = %+v, %v; want a failed probe naming status 401", p, err)
	}
	if strings.Contains(p.Detail, fixtureToken) {
		t.Errorf("probe detail leaks the token: %s", p.Detail)
	}
	if p, _ := regBad.Probe(context.Background(), "p-hos", "c4"); p.OK {
		t.Errorf("a config without a repo must not probe ok: %+v", p)
	}
	if p, _ := regBad.Probe(context.Background(), "p-hos", "c5"); p.OK {
		t.Errorf("an unresolvable secret must not probe ok: %+v", p)
	}
}

func TestBitbucket_AC5_ListFilesRejectsAFilePathOnDataCenter(t *testing.T) {
	a, _, _ := live(t, kindDC)
	if _, err := a.ListFiles(context.Background(), "main", "src/main.go"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("listing a file err = %v, want ErrInvalid", err)
	}
	if _, err := a.ListFiles(context.Background(), "main", "no/dir"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("listing a missing directory err = %v, want ErrNotFound", err)
	}
	if _, err := a.ListFiles(context.Background(), "", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty ref err = %v, want ErrInvalid", err)
	}
}
