//go:build integration

package driver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
)

// These tests run the real gotestsum against fixtures/qa/voice-mock, the fake
// of the ADDI twoway binary. gotestsum comes from PATH or GOPATH/bin
// (make ci-tools installs it).

var (
	toolsOnce sync.Once
	toolsDir  string
	toolsErr  error
)

func goBuild(out, pkg string) error {
	cmd := exec.Command("go", "build", "-o", out, pkg)
	if b, err := cmd.CombinedOutput(); err != nil {
		return errors.New(string(b))
	}
	return nil
}

// tools builds the voice-mock and the wrapper once and returns their folder.
func tools(t *testing.T) (mock, wrap string) {
	t.Helper()
	toolsOnce.Do(func() {
		toolsDir, toolsErr = os.MkdirTemp("", "driver-tools-")
		if toolsErr != nil {
			return
		}
		if toolsErr = goBuild(filepath.Join(toolsDir, "voice-mock"), "bitbucket.org/ttec-digital-ip/hos-forgeqa/fixtures/qa/voice-mock"); toolsErr != nil {
			return
		}
		toolsErr = goBuild(filepath.Join(toolsDir, "twowaywrap"), "./testdata/twowaywrap")
	})
	if toolsErr != nil {
		t.Fatalf("build test tools: %v", toolsErr)
	}
	return filepath.Join(toolsDir, "voice-mock"), filepath.Join(toolsDir, "twowaywrap")
}

func TestMain(m *testing.M) {
	code := m.Run()
	if toolsDir != "" {
		_ = os.RemoveAll(toolsDir)
	}
	os.Exit(code)
}

func gotestsumDir(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("gotestsum"); err == nil {
		return filepath.Dir(p)
	}
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err == nil {
		dir := filepath.Join(strings.TrimSpace(string(out)), "bin")
		if _, err := os.Stat(filepath.Join(dir, "gotestsum")); err == nil {
			return dir
		}
	}
	t.Fatal("gotestsum is not installed: go install gotest.tools/gotestsum@v1.12.0")
	return ""
}

// dirSession is a ports.Session over a temporary directory that really runs commands.
type dirSession struct {
	root      string
	gotestsum string
}

var _ ports.Session = (*dirSession)(nil)

func newDirSession(t *testing.T) *dirSession {
	t.Helper()
	return &dirSession{root: t.TempDir(), gotestsum: filepath.Join(gotestsumDir(t), "gotestsum")}
}

func (s *dirSession) Exec(ctx context.Context, argv []string, opts common.ExecOptions) (common.ExecOutput, error) {
	bin := argv[0]
	if bin == "gotestsum" {
		bin = s.gotestsum
	}
	cmd := exec.CommandContext(ctx, bin, argv[1:]...)
	cmd.Dir = filepath.Join(s.root, filepath.FromSlash(opts.Cwd))
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	out := common.ExecOutput{Stdout: stdout.String(), Stderr: stderr.String()}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		out.ExitCode = ee.ExitCode()
		return out, nil
	}
	return out, err
}

func (s *dirSession) WriteFile(_ context.Context, p string, data []byte) error {
	full := filepath.Join(s.root, filepath.FromSlash(p))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o600)
}

func (s *dirSession) ReadFile(_ context.Context, p string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(p)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ports.ErrNotFound
	}
	return data, err
}

func (s *dirSession) Diff(context.Context) (common.DiffResult, error) {
	return common.DiffResult{}, nil
}

func (s *dirSession) Collect(_ context.Context, globs []string) ([]common.SandboxArtifact, error) {
	var out []common.SandboxArtifact
	for _, g := range globs {
		files, err := filepath.Glob(filepath.Join(s.root, filepath.FromSlash(g)))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			rel, _ := filepath.Rel(s.root, f)
			out = append(out, common.SandboxArtifact{Path: filepath.ToSlash(rel), Bytes: int64(len(data)), Data: data})
		}
	}
	return out, nil
}

func (s *dirSession) Close(context.Context) error { return nil }

// mockEnv is a driver over the voice-mock, a disk bucket and a real session.
func mockEnv(t *testing.T) (*Driver, *dirSession, *fakes.ObjectStore) {
	t.Helper()
	mock, wrap := tools(t)
	t.Setenv("TWOWAY_REAL", mock)
	store := fakes.NewObjectStore()
	put := func(key string, data []byte) {
		if _, err := store.Put(context.Background(), key, bytes.NewReader(data), -1, ""); err != nil {
			t.Fatal(err)
		}
	}
	put(wavKey, silentWAV())
	put(templateKey, repoFile(t, "FORGEQA/examples/twoway/translation-refund-es-en.compiled.json"))
	d, err := New(Deps{Store: store}, Config{Bin: wrap, Bucket: "disk"})
	if err != nil {
		t.Fatal(err)
	}
	return d, newDirSession(t), store
}

func silentWAV() []byte {
	data := 8000 * 2
	h := make([]byte, 44, 44+data)
	copy(h, "RIFF")
	copy(h[8:], "WAVEfmt ")
	copy(h[36:], "data")
	return append(h, make([]byte, data)...)
}

func templateTests(t *testing.T) []compile.Test {
	t.Helper()
	tpl, err := compile.ParseTemplate(repoFile(t, "FORGEQA/examples/twoway/translation-refund-es-en.compiled.json"))
	if err != nil {
		t.Fatal(err)
	}
	return tpl.Tests
}

func TestIntegration_AC1_voiceMockRunReturnsIdsJUnitAndArtifacts(t *testing.T) {
	d, sess, store := mockEnv(t)
	res, err := d.Run(context.Background(), sess, RunSpec{Route: lowRoute(), WavKey: wavKey, TemplateKey: templateKey})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.HasPrefix(res.TransactionID, "CA") || res.ServerCID == "" || res.ClientCID == "" {
		t.Errorf("ids = %q %q %q", res.TransactionID, res.ServerCID, res.ClientCID)
	}
	if want := len(templateTests(t)); len(res.NativeResults) != want {
		t.Errorf("native results = %d, want %d", len(res.NativeResults), want)
	}
	for _, r := range res.NativeResults {
		if r.Status != common.TestStatusPass && r.Status != common.TestStatusFail {
			t.Errorf("%s has status %s", r.Name, r.Status)
		}
	}
	for _, src := range []string{"TRANSCRIPT", "STATS", "QA", "SCORE"} {
		key := res.Artifacts[src]
		if key == "" {
			t.Fatalf("no %s artifact: %v", src, res.Artifacts)
		}
		rc, _, err := store.Get(context.Background(), key)
		if err != nil {
			t.Fatalf("evidence %s: %v", key, err)
		}
		var doc map[string]any
		if err := json.NewDecoder(rc).Decode(&doc); err != nil {
			t.Errorf("%s evidence is not JSON: %v", src, err)
		}
		_ = rc.Close()
	}
	if len(res.Missing) != 0 || res.ClassificationHint != "" {
		t.Errorf("missing=%v hint=%q hints=%v", res.Missing, res.ClassificationHint, res.Hints)
	}
	for _, name := range []string{"in.wav", "stdout.txt", "e2e-report-translation-refund-es-en.xml"} {
		if res.Evidence[name] == "" {
			t.Errorf("no %s evidence: %v", name, res.Evidence)
		}
	}
	if !strings.Contains(storeString(t, store, res.Evidence["stdout.txt"]), res.TransactionID) {
		t.Errorf("stdout evidence lacks the transaction id")
	}
}

func TestIntegration_AC2_voiceMockWithoutScoreIsAnEnvironmentProblem(t *testing.T) {
	d, sess, _ := mockEnv(t)
	t.Setenv("TWOWAY_OMIT", "_score.json")
	res, err := d.Run(context.Background(), sess, RunSpec{Route: lowRoute(), WavKey: wavKey, TemplateKey: templateKey})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "SCORE" || res.ClassificationHint != "environment" {
		t.Fatalf("missing=%v hint=%q", res.Missing, res.ClassificationHint)
	}
	if !contains(res.Hints, "route must enable qa_scoring/translation_scoring") {
		t.Errorf("hints = %v", res.Hints)
	}
	scoreTests := 0
	for _, tc := range templateTests(t) {
		if tc.Source != "SCORE" {
			continue
		}
		scoreTests++
		if got := statusOf(res, tc.Name); got == common.TestStatusPass || got == "" {
			t.Errorf("SCORE test %s is %q", tc.Name, got)
		}
	}
	if scoreTests == 0 {
		t.Fatal("the template has no SCORE test")
	}
}

func TestIntegration_AC3_concurrentVoiceMockRunsDoNotCollide(t *testing.T) {
	d, sess, _ := mockEnv(t)
	var wg sync.WaitGroup
	results := make([]RunResult, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = d.Run(context.Background(), sess, RunSpec{Route: lowRoute(), WavKey: wavKey, TemplateKey: templateKey})
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	a, b := results[0], results[1]
	if flag(a.Argv, "-listen") == flag(b.Argv, "-listen") || flag(a.Argv, "-out") == flag(b.Argv, "-out") {
		t.Errorf("runs share a port or prefix:\n%v\n%v", a.Argv, b.Argv)
	}
	for _, r := range results {
		if len(r.Missing) != 0 || len(r.Artifacts) != 4 {
			t.Errorf("run lost artifacts: missing=%v artifacts=%v", r.Missing, r.Artifacts)
		}
	}
	for src, ka := range a.Artifacts {
		if b.Artifacts[src] == ka {
			t.Errorf("%s evidence of both runs is stored at %s", src, ka)
		}
	}
}

func storeString(t *testing.T, store *fakes.ObjectStore, key string) string {
	t.Helper()
	rc, _, err := store.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer func() { _ = rc.Close() }()
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(rc)
	return buf.String()
}
