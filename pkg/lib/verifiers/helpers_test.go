package verifiers

import (
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
)

const (
	sipToolDir = "../../../skills/custom-verifier/examples/sip-header-diff"
	tracesDir  = "testdata/traces"
	projectID  = "01PROJECT"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("LOG_LEVEL", "fatal")
	os.Exit(m.Run())
}

func need(t *testing.T, bin string) {
	t.Helper()
	if _, err := exec.LookPath(bin); err != nil {
		t.Skipf("%s is not installed", bin)
	}
}

// startSession starts a host sandbox whose write scope covers the verifier
// folders and the trace inputs.
func startSession(t *testing.T, egress ...string) ports.Session {
	t.Helper()
	need(t, "git")
	sb, err := sandbox.NewHost(sandbox.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := sb.Start(context.Background(), common.SandboxSpec{
		WriteScope:  common.WriteScope{Allow: []string{"tests/tools/**", "traces/**"}},
		EgressAllow: egress,
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s
}

// install copies a verifier folder from the host into tests/tools/<name> of the session.
func install(t *testing.T, s ports.Session, m Manifest, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return s.WriteFile(context.Background(), m.Dir+"/"+filepath.ToSlash(rel), b)
	})
	if err != nil {
		t.Fatalf("install %s: %v", m.Name, err)
	}
}

func putTrace(t *testing.T, s ports.Session, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(tracesDir, name))
	if err != nil {
		t.Fatal(err)
	}
	p := "traces/" + name
	if err := s.WriteFile(context.Background(), p, b); err != nil {
		t.Fatal(err)
	}
	return p
}

// makeTool writes a verifier folder to a temp dir and loads it.
func makeTool(t *testing.T, name, manifest string, files map[string]string) (Manifest, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	all := map[string]string{ManifestFile: manifest}
	for k, v := range files {
		all[k] = v
	}
	for k, v := range all {
		p := filepath.Join(dir, k)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(v), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := Load(dir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return m, dir
}

func bashManifest(name string, extra string) string {
	return `{"name":"` + name + `","language":"bash","entry":"run.sh",` + extra + `}`
}

// recordingLearner collects Usage values.
type recordingLearner struct {
	mu   sync.Mutex
	uses []Usage
}

func (l *recordingLearner) VerifierUsed(_ context.Context, u Usage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.uses = append(l.uses, u)
}

func (l *recordingLearner) all() []Usage {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Usage(nil), l.uses...)
}

func findTest(t *testing.T, r Result, contains string) common.TestResult {
	t.Helper()
	for _, tr := range r.Suite.Tests {
		if strings.Contains(tr.Name, contains) {
			return tr
		}
	}
	t.Fatalf("no test containing %q in %+v", contains, r.Suite.Tests)
	return common.TestResult{}
}
