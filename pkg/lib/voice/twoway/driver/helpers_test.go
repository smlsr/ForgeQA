package driver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/compile"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/driver"
)

func TestMain(m *testing.M) {
	_ = os.Setenv("LOG_LEVEL", "error")
	os.Exit(m.Run())
}

const (
	wavKey = "qa/p/t/pass1/in.wav"
	tplKey = "qa/p/t/pass1/greeting.json"
)

var testRun = common.Run{ID: "01RUN", ProjectID: "01PROJECT", TicketRef: "FQA-1", Pass: 1}

func routesWith(extra ...driver.Route) []driver.Route {
	base := []driver.Route{
		{Dest: "sip:12345@127.0.0.1:5060", Features: []string{"translation"}, Languages: []string{"en-US", "fr-CA"}, CostClass: driver.CostLow, EnabledIn: []string{"ci", "local"}},
		{Dest: "sip:12345-deepl@127.0.0.1:5060", Features: []string{"translation", "deepl"}, Languages: []string{"en-US", "es-ES"}, CostClass: driver.CostMedium, EnabledIn: []string{"ci", "local"}},
	}
	return append(base, extra...)
}

func mustCatalog(t testing.TB, routes ...driver.Route) *driver.Catalog {
	t.Helper()
	c, err := driver.NewCatalog(routes)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return c
}

// template is a small compiled template that reads every registered source.
func template(t testing.TB) []byte {
	t.Helper()
	raw, err := compile.Marshal(compile.Template{
		Name: "greeting", AudioFilename: "in.wav",
		Tests: []compile.Test{
			{Name: "LegsCheck", Source: "STATS", Location: "legs", ValueType: "int", Operation: "=", Expected: "2"},
			{Name: "Greeting", Source: "TRANSCRIPT", Location: "elements[].text", ValueType: "string", Operation: "ContainsI", Expected: "hello"},
			{Name: "Csat", Source: "SCORE", Location: "analysis.csat_score.score", ValueType: "int", Operation: "Range", Expected: "1,5"},
		},
	})
	if err != nil {
		t.Fatalf("marshal template: %v", err)
	}
	return raw
}

type fixture struct {
	t         testing.TB
	Objects   *fakes.ObjectStore
	Evidence  *fakes.Evidence
	Approvals *fakes.Approvals
	Sandbox   *fakes.Sandbox
	Buckets   *fakes.ObjectStore
}

func newFixture(t testing.TB) *fixture {
	t.Helper()
	f := &fixture{t: t, Objects: fakes.NewObjectStore(), Approvals: fakes.NewApprovals(), Sandbox: fakes.NewSandbox(), Buckets: fakes.NewObjectStore()}
	f.Evidence = fakes.NewEvidenceOn(fakes.NewObjectStore())
	f.put(wavKey, []byte("RIFFxxxxWAVEfmt "))
	f.put(tplKey, template(t))
	return f
}

func (f *fixture) put(key string, data []byte) {
	f.t.Helper()
	if _, err := f.Objects.Put(context.Background(), key, bytes.NewReader(data), int64(len(data)), "application/octet-stream"); err != nil {
		f.t.Fatalf("put %s: %v", key, err)
	}
}

func (f *fixture) driver(cfg driver.Config, routes ...driver.Route) *driver.Driver {
	f.t.Helper()
	if len(routes) == 0 {
		routes = routesWith()
	}
	d, err := driver.New(driver.Deps{
		Catalog: mustCatalog(f.t, routes...), Objects: f.Objects, Evidence: f.Evidence, Approvals: f.Approvals,
		Buckets: func(context.Context, string) (ports.ObjectStore, error) { return f.Buckets, nil },
		Probe:   func(string, int) bool { return true },
	}, cfg)
	if err != nil {
		f.t.Fatalf("driver.New: %v", err)
	}
	return d
}

func (f *fixture) session() *recSession {
	f.t.Helper()
	s, err := f.Sandbox.Start(context.Background(), common.SandboxSpec{Image: "skill-voice"})
	if err != nil {
		f.t.Fatalf("start session: %v", err)
	}
	return &recSession{Session: s}
}

func (f *fixture) spec(route string) driver.RunSpec {
	return driver.RunSpec{Run: testRun, Route: route, WavKey: wavKey, TemplateKey: tplKey}
}

// recSession records every argv and lets a test play twoway.
type recSession struct {
	ports.Session
	mu     sync.Mutex
	argvs  [][]string
	cwds   []string
	onExec func(s *recSession, argv []string) (common.ExecOutput, error)
	// before runs ahead of a real Exec; real forwards Exec to the wrapped session.
	before func()
	real   bool
}

func (s *recSession) Exec(ctx context.Context, argv []string, opts common.ExecOptions) (common.ExecOutput, error) {
	s.mu.Lock()
	s.argvs = append(s.argvs, append([]string(nil), argv...))
	s.cwds = append(s.cwds, opts.Cwd)
	hook, before := s.onExec, s.before
	s.mu.Unlock()
	if before != nil {
		before()
	}
	switch {
	case hook != nil:
		return hook(s, argv)
	case s.real:
		return s.Session.Exec(ctx, argv, opts)
	}
	return common.ExecOutput{}, nil
}

func (s *recSession) Argvs() [][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([][]string(nil), s.argvs...)
}

func flagValue(argv []string, flag string) string {
	for i := 0; i+1 < len(argv); i++ {
		if argv[i] == flag {
			return argv[i+1]
		}
	}
	return ""
}

const ids = "TransactionID: CAtid0001\nServerCID: srv-1\nClientCID: cli-1\n"

// twowayWrote plays a finished twoway call: it prints the call ids, writes the
// JUnit file named in argv, and writes the named bucket objects next to -out.
func twowayWrote(junit string, objects map[string]string) func(*recSession, []string) (common.ExecOutput, error) {
	return func(s *recSession, argv []string) (common.ExecOutput, error) {
		ctx := context.Background()
		if junit != "" {
			if err := s.WriteFile(ctx, flagValue(argv, "--junitfile"), []byte(junit)); err != nil {
				return common.ExecOutput{}, err
			}
		}
		dir := filepath.Dir(flagValue(argv, "-out"))
		for name, body := range objects {
			if err := s.WriteFile(ctx, filepath.Join(dir, name), []byte(body)); err != nil {
				return common.ExecOutput{}, err
			}
		}
		return common.ExecOutput{Stdout: ids}, nil
	}
}

var allObjects = map[string]string{
	"CAtid0001.json": `{"elements":[]}`, "CAtid0001_stats.json": `{"legs":2}`,
	"CAtid0001_qa.json": `{}`, "CAtid0001_score.json": `{"analysis":{}}`,
}

func junitXML(cases ...string) string {
	return `<?xml version="1.0"?><testsuites><testsuite name="">` + strings.Join(cases, "") + `</testsuite></testsuites>`
}

func okCase(name string) string {
	return fmt.Sprintf(`<testcase name=%q time="0.002"></testcase>`, name)
}

func failCase(name, text string) string {
	return fmt.Sprintf(`<testcase name=%q time="0.001"><failure message="Failed">%s</failure></testcase>`, name, text)
}

var allPass = junitXML(okCase("LegsCheck"), okCase("Greeting"), okCase("Csat"))

func readEvidence(t testing.TB, f *fixture, ref common.ArtifactRef) []byte {
	t.Helper()
	r, err := f.Evidence.Open(context.Background(), ref)
	if err != nil {
		t.Fatalf("open evidence %s: %v", ref.Key, err)
	}
	defer func() { _ = r.Close() }()
	var buf bytes.Buffer
	if _, err := buf.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func repoRoot(t testing.TB) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Fatalf("repo root %s: %v", dir, err)
	}
	return dir
}

func mustJSON(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var runIDRe = regexp.MustCompile(`\.qa-voice/([0-9a-z]{26})`)

// normalizeArgv replaces the unique run id, and the short form of it that ends
// the -out prefix, so an argv can be compared with a golden.
func normalizeArgv(argv []string) string {
	line := strings.Join(argv, " ")
	if m := runIDRe.FindStringSubmatch(line); m != nil {
		line = strings.ReplaceAll(line, "_"+m[1][18:], "_SHORT")
		line = strings.ReplaceAll(line, m[1], "RUNID")
	}
	return line
}
