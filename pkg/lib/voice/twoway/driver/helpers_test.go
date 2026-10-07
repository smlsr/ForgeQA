package driver

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/scenario"
)

const (
	testTID      = "CA0123456789abcdef0123456789abcdef"
	testServer   = "11111111-2222-3333-4444-555555555555"
	testClient   = "66666666-7777-8888-9999-000000000000"
	wavKey       = "qa/p/t/pass1/in.wav"
	templateKey  = "qa/p/t/pass1/translation-refund-es-en.json"
	stdoutIDs    = "TransactionID: " + testTID + "\nServerCID: " + testServer + "\nClientCID: " + testClient + "\n"
	junitMixed   = `<?xml version="1.0" encoding="UTF-8"?><testsuites tests="3" failures="1"><testsuite name=""><testcase classname="" name="LegsCheck" time="0.001"></testcase><testcase classname="" name="Score_CallerSentiment_Range" time="0.002"></testcase><testcase classname="" name="AC4_event_refund_marker" time="0.003"><failure message="Failed" type="">Have: N/A&#xA;Expected: != N/A&#xA;</failure></testcase></testsuite></testsuites>`
	junitAllPass = `<?xml version="1.0" encoding="UTF-8"?><testsuites tests="2" failures="0"><testsuite name=""><testcase classname="" name="LegsCheck" time="0.001"></testcase><testcase classname="" name="Score_CallerSentiment_Range" time="0.002"></testcase></testsuite></testsuites>`
)

var suffixes = map[string]string{"TRANSCRIPT": ".json", "STATS": "_stats.json", "QA": "_qa.json", "SCORE": "_score.json"}

var samples = map[string]string{
	"TRANSCRIPT": "sample_transcript.json", "STATS": "sample_stats.json", "QA": "sample_qa.json", "SCORE": "sample_score.json",
}

func repoFile(t testing.TB, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return data
}

func sample(t testing.TB, source string) []byte {
	return repoFile(t, "FORGEQA/e2e-spec/examples/artifacts/"+samples[source])
}

func tinyWAV() []byte {
	h := make([]byte, 44)
	copy(h, "RIFF")
	copy(h[8:], "WAVEfmt ")
	copy(h[36:], "data")
	return h
}

// env is a driver wired to fakes, with the WAV and the translation-refund template in the store.
type env struct {
	store     *fakes.ObjectStore
	bucket    *fakes.ObjectStore
	approvals *fakes.Approvals
	sandbox   *fakes.Sandbox
	session   ports.Session
	driver    *Driver
	runs      atomic.Int32
}

func newEnv(t testing.TB, cfg Config, opts ...Option) *env {
	t.Helper()
	e := &env{store: fakes.NewObjectStore(), bucket: fakes.NewObjectStore(), approvals: fakes.NewApprovals(), sandbox: fakes.NewSandbox()}
	ctx := context.Background()
	if _, err := e.store.Put(ctx, wavKey, bytes.NewReader(tinyWAV()), -1, "audio/wav"); err != nil {
		t.Fatal(err)
	}
	tpl := repoFile(t, "FORGEQA/examples/twoway/translation-refund-es-en.compiled.json")
	if _, err := e.store.Put(ctx, templateKey, bytes.NewReader(tpl), -1, "application/json"); err != nil {
		t.Fatal(err)
	}
	sess, err := e.sandbox.Start(ctx, common.SandboxSpec{Image: "skill-voice"})
	if err != nil {
		t.Fatal(err)
	}
	e.session = sess
	opts = append([]Option{WithRunIDs(func() string { return fmt.Sprintf("run-%d", e.runs.Add(1)) })}, opts...)
	e.driver, err = New(Deps{Store: e.store, Bucket: e.bucket, Approvals: e.approvals}, cfg, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// script makes the fake twoway print the ids and exit with code.
func (e *env) script(code int) {
	e.sandbox.OnExec("gotestsum", common.ExecOutput{ExitCode: code, Stdout: stdoutIDs})
}

// seed writes the junit report and the artifacts of a call into the run folder
// the driver will use, leaving out the sources named in skip.
func (e *env) seed(t testing.TB, run, junit string, skip ...string) {
	t.Helper()
	ctx := context.Background()
	dir := "qa-voice/" + run + "/"
	if junit != "" {
		must(t, e.session.WriteFile(ctx, dir+"e2e-report-translation-refund-es-en.xml", []byte(junit)))
	}
	for source, suffix := range suffixes {
		if contains(skip, source) {
			continue
		}
		must(t, e.session.WriteFile(ctx, dir+testTID+suffix, sample(t, source)))
	}
}

func (e *env) spec(route Route) RunSpec {
	return RunSpec{Route: route, WavKey: wavKey, TemplateKey: templateKey}
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func lowRoute() Route {
	return Route{Route: scenario.Route{Dest: "12345", Features: []string{"translation"}, Languages: []string{"en-US", "fr-CA"}, CostClass: scenario.CostLow}}
}

func costlyRoute() Route {
	return Route{Route: scenario.Route{Dest: "12345_assemblyaiASR_googleTTS_deepl", Features: []string{"translation", "assemblyai_asr"}, Languages: []string{"en-US", "es-ES"}, CostClass: scenario.CostHigh}}
}

func statusOf(res RunResult, name string) common.TestStatus {
	for _, r := range res.NativeResults {
		if r.Name == name {
			return r.Status
		}
	}
	return ""
}
