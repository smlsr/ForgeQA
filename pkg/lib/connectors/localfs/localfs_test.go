package localfs_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/localfs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

func ctx() context.Context { return context.Background() }

func hermetic(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Fatalf("git is required to run these tests: %v", err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Fixture")
	t.Setenv("GIT_AUTHOR_EMAIL", "fixture@example.invalid")
	t.Setenv("GIT_COMMITTER_NAME", "Fixture")
	t.Setenv("GIT_COMMITTER_EMAIL", "fixture@example.invalid")
}

func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newRepo returns a repository with one commit on main. bare selects a bare
// clone of it.
func newRepo(t *testing.T, bare bool) string {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, "work")
	sh(t, root, "init", "--quiet", "-b", "main", work)
	write(t, work, "README.md", "# fixture\nneedle in a haystack\n")
	write(t, work, "src/app.go", "package app\n\nfunc Run() {}\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "initial")
	if !bare {
		return work
	}
	b := filepath.Join(root, "remote.git")
	sh(t, root, "clone", "--quiet", "--bare", work, b)
	return b
}

func newAdapter(t *testing.T, location string, opts ...localfs.Option) *localfs.Adapter {
	t.Helper()
	a, err := localfs.New(ctx(), location, opts...)
	if err != nil {
		t.Fatalf("New(%s): %v", location, err)
	}
	return a
}

func TestLocalFS_AC5_ScmAdapterConformance(t *testing.T) {
	hermetic(t)
	for name, bare := range map[string]bool{"working_tree": false, "bare": true} {
		t.Run(name, func(t *testing.T) {
			portstest.ScmSuite(t, func() ports.Scm { return newAdapter(t, newRepo(t, bare)) })
		})
	}
}

func TestLocalFS_AC5_ReadsGoThroughGit(t *testing.T) {
	hermetic(t)
	repo := newRepo(t, false)
	a := newAdapter(t, "file://"+repo)

	top, err := a.ListFiles(ctx(), "main", "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]common.RepoFile{}
	for _, f := range top {
		got[f.Path] = f
	}
	if !got["src"].IsDir || got["README.md"].Size == 0 || got["README.md"].IsDir {
		t.Errorf("root listing = %+v", top)
	}
	sub, err := a.ListFiles(ctx(), "main", "src")
	if err != nil || len(sub) != 1 || sub[0].Path != "src/app.go" {
		t.Errorf("ListFiles(src) = %+v, %v", sub, err)
	}
	b, err := a.GetFile(ctx(), "main", "src/app.go")
	if err != nil || !strings.Contains(string(b), "func Run") {
		t.Errorf("GetFile = %q, %v", b, err)
	}
	if _, err := a.GetFile(ctx(), "main", "../outside"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("GetFile(..) = %v, want ErrInvalid", err)
	}
	bl, err := a.Blame(ctx(), "main", "src/app.go")
	if err != nil || len(bl) != 3 || bl[2].Line != 3 || bl[0].Author != "Fixture" {
		t.Errorf("Blame = %+v, %v", bl, err)
	}
	hits, err := a.Search(ctx(), "NEEDLE")
	if err != nil || len(hits) != 1 || hits[0].Path != "README.md" {
		t.Errorf("Search = %+v, %v", hits, err)
	}
	if _, err := a.Search(ctx(), ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Search(empty) = %v, want ErrInvalid", err)
	}

	base := sh(t, repo, "rev-parse", "HEAD")
	sh(t, repo, "mv", "src/app.go", "src/main.go")
	write(t, repo, "README.md", "# changed\n")
	sh(t, repo, "add", "-A")
	sh(t, repo, "commit", "--quiet", "-m", "rename")
	d, err := a.Diff(ctx(), base, "main")
	if err != nil {
		t.Fatal(err)
	}
	var renamed bool
	for _, f := range d.Files {
		if f.OldPath == "src/app.go" && f.Path == "src/main.go" && f.Status == "renamed" {
			renamed = true
		}
	}
	if !renamed || !strings.Contains(d.Patch, "rename from src/app.go") {
		t.Errorf("Diff = %+v", d)
	}
}

func TestLocalFS_AC5_PullRequestsCommentsAndStatusesAreRecordedAsJSON(t *testing.T) {
	hermetic(t)
	repo := newRepo(t, false)
	clk := clock.NewFake(time.Date(2026, 10, 7, 9, 30, 0, 0, time.UTC))
	a := newAdapter(t, repo, localfs.WithClock(clk))
	head := sh(t, repo, "rev-parse", "main")

	pr, err := a.OpenPR(ctx(), "qa/HOS-1/pass1", "main", "QA: HOS-1 pass 1", "generated tests")
	if err != nil {
		t.Fatalf("OpenPR: %v", err)
	}
	if pr.ID != "1" || pr.State != "open" || pr.HeadSHA != head {
		t.Errorf("pull request = %+v", pr)
	}
	if got := sh(t, repo, "rev-parse", "qa/HOS-1/pass1"); got != head {
		t.Errorf("OpenPR created the branch at %s, want main at %s", got, head)
	}
	again, err := a.OpenPR(ctx(), "qa/HOS-1/pass1", "main", "ignored", "ignored")
	if err != nil || again.ID != pr.ID || again.Title != pr.Title {
		t.Errorf("second OpenPR = %+v, %v", again, err)
	}
	second, err := a.OpenPR(ctx(), "qa/HOS-2/pass1", "main", "QA: HOS-2", "")
	if err != nil || second.ID != "2" {
		t.Errorf("second pull request = %+v, %v", second, err)
	}
	if _, err := a.OpenPR(ctx(), "qa/x", "nobase", "t", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("OpenPR(unknown base) = %v, want ErrNotFound", err)
	}
	if _, err := a.OpenPR(ctx(), "main", "main", "t", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("OpenPR(head == base) = %v, want ErrInvalid", err)
	}

	list, err := a.ListPRs(ctx())
	if err != nil || len(list) != 2 || list[0].ID != "1" || list[1].ID != "2" {
		t.Errorf("ListPRs = %+v, %v", list, err)
	}

	c1, err := a.UpsertPRComment(ctx(), pr.ID, "qa:verdict", "first")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := a.UpsertPRComment(ctx(), pr.ID, "qa:verdict", "second")
	if err != nil || c1 != c2 {
		t.Errorf("same marker gave %q then %q (%v)", c1, c2, err)
	}
	other, err := a.UpsertPRComment(ctx(), pr.ID, "qa:gate", "gate")
	if err != nil || other == c1 {
		t.Errorf("another marker gave %q (%v)", other, err)
	}

	var rec struct {
		ID       string `json:"id"`
		Title    string `json:"title"`
		Body     string `json:"body"`
		Head     string `json:"head"`
		Base     string `json:"base"`
		State    string `json:"state"`
		Comments []struct {
			ID, Marker, Body string
		} `json:"comments"`
	}
	readJSON(t, filepath.Join(repo, ".forge-qa", "prs", "1.json"), &rec)
	if rec.ID != "1" || rec.Head != "qa/HOS-1/pass1" || rec.Base != "main" || rec.Body != "generated tests" || len(rec.Comments) != 2 || rec.Comments[0].Body != "second" {
		t.Errorf("pr record = %+v", rec)
	}

	if err := a.SetStatus(ctx(), head, "forge-qa/gate", "success", "https://qa.example/run/1", "all green"); err != nil {
		t.Fatal(err)
	}
	if err := a.SetStatus(ctx(), head, "forge-qa/gate", "failure", "", "red"); err != nil {
		t.Fatal(err)
	}
	var st struct{ SHA, Name, State, Description string }
	readJSON(t, filepath.Join(repo, ".forge-qa", "statuses", head, "forge-qa%2Fgate.json"), &st)
	if st.State != "failure" || st.Name != "forge-qa/gate" || st.SHA != head || st.Description != "red" {
		t.Errorf("status record = %+v", st)
	}
	for _, bad := range [][4]string{{"../x", "n", "success"}, {head, "", "success"}, {head, "n", "bogus"}} {
		if err := a.SetStatus(ctx(), bad[0], bad[1], bad[2], "", ""); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("SetStatus(%v) = %v, want ErrInvalid", bad, err)
		}
	}
	if _, err := a.GetPR(ctx(), "../1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("GetPR(../1) = %v, want ErrNotFound", err)
	}

	if status := sh(t, repo, "status", "--porcelain"); status != "" {
		t.Errorf(".forge-qa shows up in git status:\n%s", status)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func TestLocalFS_AC5_ConcurrentOpenPRGivesDistinctIDs(t *testing.T) {
	hermetic(t)
	a := newAdapter(t, newRepo(t, true))
	var (
		wg  sync.WaitGroup
		mu  sync.Mutex
		ids = map[string]bool{}
	)
	for _, name := range []string{"qa/a/pass1", "qa/b/pass1", "qa/c/pass1", "qa/d/pass1"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pr, err := a.OpenPR(ctx(), name, "main", name, "")
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			ids[pr.ID] = true
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(ids) != 4 {
		t.Errorf("ids = %v, want four distinct", ids)
	}
}

func TestLocalFS_AC5_WebhookIsUnsupportedAndProbeReports(t *testing.T) {
	hermetic(t)
	a := newAdapter(t, newRepo(t, false))
	req := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader("{}"))
	if _, err := a.WebhookVerify(ctx(), req); !errors.Is(err, localfs.ErrWebhookUnsupported) {
		t.Errorf("WebhookVerify = %v, want ErrWebhookUnsupported", err)
	}
	p, err := a.Probe(ctx())
	if err != nil || !p.OK || !strings.HasPrefix(p.Detail, "repository ") {
		t.Errorf("Probe = %+v, %v", p, err)
	}
}

func TestLocalFS_NewRejectsBadLocations(t *testing.T) {
	hermetic(t)
	notRepo := t.TempDir()
	repo := newRepo(t, false)
	sub := filepath.Join(repo, "src")
	for name, loc := range map[string]string{
		"empty":        "",
		"missing":      filepath.Join(t.TempDir(), "none"),
		"not a repo":   notRepo,
		"subdirectory": sub,
		"remote host":  "file://example.invalid/srv/repo",
	} {
		if _, err := localfs.New(ctx(), loc); err == nil {
			t.Errorf("%s: New(%q) succeeded", name, loc)
		}
	}
	if _, err := localfs.New(ctx(), repo); err != nil {
		t.Errorf("New(path): %v", err)
	}
	if _, err := localfs.New(ctx(), "file://localhost"+repo); err != nil {
		t.Errorf("New(file://localhost): %v", err)
	}
}

func TestLocalFS_RegistrationBuildsAnAdapterFromConnectorConfig(t *testing.T) {
	hermetic(t)
	repo := newRepo(t, false)
	reg := localfs.Registration()
	if reg.Kind != "local_fs" || reg.Scm == nil || connectors.RoleOf(reg.Kind) != connectors.RoleScm {
		t.Fatalf("registration = %+v", reg)
	}
	cfg, _ := json.Marshal(map[string]string{"path": repo})
	scm, err := reg.Scm(ctx(), connectors.Spec{Kind: "local_fs", Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := scm.GetFile(ctx(), "main", "README.md"); err != nil || !strings.Contains(string(b), "fixture") {
		t.Errorf("GetFile through the factory = %q, %v", b, err)
	}
	if err := connectors.ValidateConfig("local_fs", cfg); err != nil {
		t.Errorf("schema rejects the config the factory accepts: %v", err)
	}
	for _, bad := range []string{`{}`, `not json`, `{"path":""}`} {
		if _, err := reg.Scm(ctx(), connectors.Spec{Kind: "local_fs", Config: json.RawMessage(bad)}); err == nil {
			t.Errorf("Factory accepted config %s", bad)
		}
	}
}
