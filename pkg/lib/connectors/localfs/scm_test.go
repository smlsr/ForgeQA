package localfs_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors/localfs"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestLocalfs_AC5_BareRepositoryPassesTheScmSuite(t *testing.T) {
	needGit(t)
	portstest.ScmSuite(t, func() ports.Scm { return newScm(t, bare(t)) })
}

func TestLocalfs_AC5_WorkingCopyAsFileURLPassesTheScmSuite(t *testing.T) {
	needGit(t)
	portstest.ScmSuite(t, func() ports.Scm { return newScm(t, "file://"+workingCopy(t)) })
}

func TestLocalfs_AC5_ReadsFilesBlameSearchAndDiffThroughGit(t *testing.T) {
	needGit(t)
	dir := workingCopy(t)
	s := newScm(t, dir)

	root, err := s.ListFiles(bg, "main", "")
	if err != nil {
		t.Fatalf("ListFiles(root): %v", err)
	}
	var sawMain, sawDir bool
	for _, f := range root {
		sawMain = sawMain || (f.Path == "main.go" && !f.IsDir && f.Size > 0)
		sawDir = sawDir || f.IsDir
	}
	if !sawMain || !sawDir {
		t.Errorf("ListFiles(root) = %+v, want main.go with a size and at least one directory", root)
	}
	if one, err := s.ListFiles(bg, "main", "main.go"); err != nil || len(one) != 1 || one[0].Path != "main.go" {
		t.Errorf("ListFiles(file) = %+v, %v", one, err)
	}
	if _, err := s.ListFiles(bg, "main", "no/such/dir"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("ListFiles(missing) = %v, want ErrNotFound", err)
	}
	if _, err := s.ListFiles(bg, "no-such-branch", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("ListFiles(unknown ref) = %v, want ErrNotFound", err)
	}

	want, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetFile(bg, "main", "main.go")
	if err != nil || string(got) != string(want) {
		t.Errorf("GetFile = %d bytes, %v; want the committed %d bytes", len(got), err, len(want))
	}
	if _, err := s.GetFile(bg, "main", "../../etc/passwd"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("GetFile(escape) = %v, want ErrNotFound", err)
	}
	if _, err := s.GetFile(bg, "main", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("GetFile(root) = %v, want ErrNotFound", err)
	}
	if _, err := s.GetFile(bg, "-p", "main.go"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("GetFile(option-like ref) = %v, want ErrInvalid", err)
	}

	bl, err := s.Blame(bg, "main", "main.go")
	if err != nil || len(bl) == 0 {
		t.Fatalf("Blame = %v, %v", bl, err)
	}
	head := sh(t, dir, "rev-parse", "HEAD")
	if bl[0].Line != 1 || bl[0].Author != "Ada Dev" || bl[0].Commit != head {
		t.Errorf("Blame[0] = %+v, want line 1 by Ada Dev at %s", bl[0], head)
	}
	if _, err := s.Blame(bg, "main", "missing.go"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Blame(missing) = %v, want ErrNotFound", err)
	}

	hits, err := s.Search(bg, "package main")
	if err != nil || len(hits) == 0 {
		t.Fatalf("Search = %v, %v", hits, err)
	}
	if none, err := s.Search(bg, "zz-no-such-text-zz"); err != nil || len(none) != 0 {
		t.Errorf("Search(no match) = %v, %v", none, err)
	}
	if _, err := s.Search(bg, ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Search(empty) = %v, want ErrInvalid", err)
	}

	base := sh(t, dir, "rev-parse", "HEAD")
	write(t, filepath.Join(dir, "added.txt"), "x\n")
	sh(t, dir, "add", "-A")
	sh(t, dir, "commit", "--quiet", "-m", "add")
	d, err := s.Diff(bg, base, "main")
	if err != nil || len(d.Files) != 1 || d.Files[0].Path != "added.txt" || d.Files[0].Status != "added" {
		t.Errorf("Diff = %+v, %v", d, err)
	}
}

func TestLocalfs_AC5_PullRequestsCommentsAndStatusesAreRecordedUnderForgeQA(t *testing.T) {
	needGit(t)
	dir := workingCopy(t)
	s := newScm(t, dir)

	pr, err := s.OpenPR(bg, "qa/HOS-77/pass1", "main", "QA: HOS-77 pass 1", "body text")
	if err != nil {
		t.Fatalf("OpenPR: %v", err)
	}
	if pr.ID != "1" || pr.State != "open" || pr.HeadSHA != sh(t, dir, "rev-parse", "main") {
		t.Errorf("OpenPR = %+v", pr)
	}
	if got := sh(t, dir, "branch", "--list", "qa/HOS-77/pass1"); !strings.Contains(got, "qa/HOS-77/pass1") {
		t.Errorf("OpenPR did not create the head branch")
	}
	if got := sh(t, dir, "branch", "--show-current"); got != "main" {
		t.Errorf("the working copy moved to %q", got)
	}

	recFile := filepath.Join(dir, ".forge-qa", "prs", "1.json")
	type prFile struct {
		ID, Title, Head, Base, State, Body string
		Comments                           []struct{ ID, Marker, Body string }
	}
	rec := readJSON[prFile](t, recFile)
	if rec.ID != "1" || rec.Head != "qa/HOS-77/pass1" || rec.Base != "main" || rec.Title != "QA: HOS-77 pass 1" || rec.Body != "body text" || rec.State != "open" {
		t.Errorf("record = %+v", rec)
	}

	again, err := s.OpenPR(bg, "qa/HOS-77/pass1", "main", "ignored title", "")
	if err != nil || again.ID != "1" {
		t.Errorf("second OpenPR = %+v, %v; want the same pull request", again, err)
	}
	second, err := s.OpenPR(bg, "qa/HOS-78/pass1", "main", "t", "")
	if err != nil || second.ID != "2" {
		t.Errorf("OpenPR(other head) = %+v, %v; want id 2", second, err)
	}
	if _, err := s.OpenPR(bg, "x", "no-such-base", "t", ""); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("OpenPR(unknown base) = %v, want ErrNotFound", err)
	}
	if _, err := s.OpenPR(bg, "main", "main", "t", ""); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("OpenPR(head == base) = %v, want ErrInvalid", err)
	}
	if list, err := s.ListPRs(bg); err != nil || len(list) != 2 || list[0].ID != "1" || list[1].ID != "2" {
		t.Errorf("ListPRs = %+v, %v", list, err)
	}

	c1, err := s.UpsertPRComment(bg, "1", "qa:verdict", "first")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := s.UpsertPRComment(bg, "1", "qa:other", "side")
	if err != nil {
		t.Fatal(err)
	}
	c3, err := s.UpsertPRComment(bg, "1", "qa:verdict", "second")
	if err != nil || c1 != c3 || c1 == c2 {
		t.Errorf("comment ids = %q %q %q, err %v", c1, c2, c3, err)
	}
	rec = readJSON[prFile](t, recFile)
	if len(rec.Comments) != 2 || rec.Comments[0].Body != "second" || rec.Comments[0].Marker != "qa:verdict" {
		t.Errorf("comments = %+v, want the verdict comment rewritten", rec.Comments)
	}
	if _, err := s.UpsertPRComment(bg, "1", " ", "x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty marker = %v, want ErrInvalid", err)
	}
	if _, err := s.GetPR(bg, "../1"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("GetPR(path-like id) = %v, want ErrNotFound", err)
	}

	sha := sh(t, dir, "rev-parse", "HEAD")
	if err := s.SetStatus(bg, sha, "forge-qa/verdict", "pending", "https://qa.example/1", "running"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetStatus(bg, sha, "forge-qa/verdict", "success", "https://qa.example/1", "pass"); err != nil {
		t.Fatal(err)
	}
	st := readJSON[struct{ SHA, Name, State, URL, Description string }](t, filepath.Join(dir, ".forge-qa", "statuses", sha+"--forge-qa_verdict.json"))
	if st.State != "success" || st.Description != "pass" || st.Name != "forge-qa/verdict" || st.SHA != sha {
		t.Errorf("status = %+v", st)
	}
	for _, bad := range []struct{ sha, name, state string }{{sha, "n", "done"}, {"zz", "n", "success"}, {sha, "", "success"}} {
		if err := s.SetStatus(bg, bad.sha, bad.name, bad.state, "", ""); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("SetStatus(%+v) = %v, want ErrInvalid", bad, err)
		}
	}

	if got := sh(t, dir, "status", "--porcelain"); got != "" {
		t.Errorf("the working copy is dirty after recording:\n%s", got)
	}
}

func readJSON[T any](t testing.TB, path string) T {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return v
}

func TestLocalfs_AC5_RecordsGoInsideABareRepository(t *testing.T) {
	needGit(t)
	b := bare(t)
	s := newScm(t, b)
	if _, err := s.OpenPR(bg, "qa/T-1/pass1", "main", "t", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(b, ".forge-qa", "prs", "1.json")); err != nil {
		t.Errorf("record missing in the bare repository: %v", err)
	}
}

func TestLocalfs_AC5_WebhookIsUnsupportedAndProbeNeedsARepository(t *testing.T) {
	needGit(t)
	s := newScm(t, workingCopy(t))
	req := httptest.NewRequest(http.MethodPost, "/hooks/scm", strings.NewReader("{}"))
	if _, err := s.WebhookVerify(bg, req); !errors.Is(err, localfs.ErrWebhookUnsupported) {
		t.Errorf("WebhookVerify = %v, want ErrWebhookUnsupported", err)
	}
	if p, err := s.Probe(bg); err != nil || !p.OK {
		t.Errorf("Probe(repository) = %+v, %v", p, err)
	}
	plain := newScm(t, t.TempDir())
	if p, err := plain.Probe(bg); err != nil || p.OK || p.Detail == "" {
		t.Errorf("Probe(plain directory) = %+v, %v; want ok=false with a detail", p, err)
	}
	if _, err := localfs.New(" "); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("New(empty) = %v, want ErrInvalid", err)
	}
	if _, err := localfs.New("file://example.com/x"); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("New(remote file url) = %v, want ErrInvalid", err)
	}
}

func TestLocalfs_AC5_RegistryBuildsTheConnectorFromARow(t *testing.T) {
	needGit(t)
	dir := workingCopy(t)
	cfg, _ := json.Marshal(map[string]string{"path": dir})
	store := connectors.NewMemoryStore(connectors.Row{ID: "c-fs", ProjectID: "p1", Kind: "local_fs", Name: "local", Config: cfg, Enabled: true})
	reg := connectors.NewRegistry(store, fakes.NewSecretResolver())
	localfs.Register(reg)

	res, err := reg.ForProject(context.Background(), "p1")
	if err != nil {
		t.Fatalf("ForProject: %v", err)
	}
	if len(res.Skipped) != 0 || res.Scm == nil {
		t.Fatalf("Resolved = %+v, want the local_fs scm and nothing skipped", res)
	}
	if got, err := res.Scm.GetFile(bg, "main", "main.go"); err != nil || len(got) == 0 {
		t.Errorf("GetFile through the registry = %d bytes, %v", len(got), err)
	}
}
