//go:build integration

package driver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/driver"
)

// These tests place real calls: fixtures/qa/voice-mock stands in for the twoway
// binary, gotestsum writes the JUnit file, and the host sandbox runs both. They
// need gotestsum on PATH or in GOPATH/bin (make ci-tools installs it).

var (
	mockOnce sync.Once
	mockBin  string
	mockErr  error
)

func voiceMock(t *testing.T) string {
	t.Helper()
	mockOnce.Do(func() {
		dir, err := os.MkdirTemp("", "voice-mock-")
		if err != nil {
			mockErr = err
			return
		}
		mockBin = filepath.Join(dir, "voice-mock")
		cmd := exec.Command("go", "build", "-o", mockBin, "bitbucket.org/ttec-digital-ip/hos-forgeqa/fixtures/qa/voice-mock")
		cmd.Dir = repoRoot(t)
		if out, err := cmd.CombinedOutput(); err != nil {
			mockErr = &buildError{out: string(out), err: err}
		}
	})
	if mockErr != nil {
		t.Fatalf("build fixtures/qa/voice-mock: %v", mockErr)
	}
	return mockBin
}

type buildError struct {
	out string
	err error
}

func (e *buildError) Error() string { return e.err.Error() + ": " + e.out }

func gotestsumDir(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("gotestsum"); err == nil {
		return filepath.Dir(p)
	}
	out, err := exec.Command("go", "env", "GOPATH").Output()
	if err == nil {
		bin := filepath.Join(strings.TrimSpace(string(out)), "bin")
		if _, err := os.Stat(filepath.Join(bin, "gotestsum")); err == nil {
			return bin
		}
	}
	t.Fatal("gotestsum is not installed: run `make ci-tools` (go install gotest.tools/gotestsum)")
	return ""
}

func hostSession(t *testing.T) ports.Session {
	t.Helper()
	sb, err := sandbox.NewHost(sandbox.Options{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := sb.Start(context.Background(), common.SandboxSpec{
		WriteScope: common.WriteScope{Allow: []string{".qa-voice/**"}},
		Env:        map[string]string{"PATH": gotestsumDir(t) + string(os.PathListSeparator) + os.Getenv("PATH")},
		TimeoutMin: 2,
	})
	if err != nil {
		t.Fatalf("start host sandbox: %v", err)
	}
	t.Cleanup(func() { _ = s.Close(context.Background()) })
	return s
}

// refundFixture stores the compiled translation-refund template and a WAV made by the mock.
func refundFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	tpl, err := os.ReadFile(filepath.Join(repoRoot(t), "FORGEQA", "examples", "twoway", "translation-refund-es-en.compiled.json"))
	if err != nil {
		t.Fatal(err)
	}
	f.put(tplKey, tpl)
	wav := filepath.Join(t.TempDir(), "in.wav")
	if out, err := exec.Command(voiceMock(t), "-mkwav", wav).CombinedOutput(); err != nil {
		t.Fatalf("voice-mock -mkwav: %v: %s", err, out)
	}
	data, err := os.ReadFile(wav)
	if err != nil {
		t.Fatal(err)
	}
	f.put(wavKey, data)
	return f
}

func TestDriver_AC1_voiceMockRunIngestsEverything(t *testing.T) {
	f := refundFixture(t)
	d := f.driver(driver.Config{Bin: voiceMock(t), Bucket: driver.BucketDisk, Timeout: time.Minute})
	res, err := d.Run(context.Background(), hostSession(t), f.spec("12345"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(res.NativeResults) != 12 {
		t.Fatalf("native results = %d, want the 12 tests of the template", len(res.NativeResults))
	}
	var fail *common.TestResult
	for i, r := range res.NativeResults {
		if r.Status == common.TestStatusFail && fail == nil {
			fail = &res.NativeResults[i]
		}
	}
	if fail == nil || !strings.HasPrefix(fail.Attempts[0].Error, "Have: ") || !strings.Contains(fail.Attempts[0].Error, " Expected: ") {
		t.Errorf("no native failure with Have/Expected parsed: %+v", fail)
	}

	if !strings.HasPrefix(res.TransactionID, "CA") || res.ServerCID == "" || res.ClientCID == "" {
		t.Errorf("ids = %q %q %q", res.TransactionID, res.ServerCID, res.ClientCID)
	}
	if len(res.Missing) != 0 || len(res.Hints) != 0 {
		t.Errorf("missing %v, hints %v; want none", res.Missing, res.Hints)
	}
	for _, src := range []string{"TRANSCRIPT", "STATS", "QA", "SCORE"} {
		key := res.Artifacts[src]
		if key == "" {
			t.Errorf("no evidence for %s", src)
			continue
		}
		var doc map[string]any
		if err := json.Unmarshal(readEvidence(t, f, common.ArtifactRef{Key: key}), &doc); err != nil {
			t.Errorf("%s evidence is not JSON: %v", src, err)
		}
	}
	var stats map[string]any
	if err := json.Unmarshal(readEvidence(t, f, common.ArtifactRef{Key: res.Artifacts["STATS"]}), &stats); err != nil || stats["transaction_id"] != res.TransactionID {
		t.Errorf("STATS evidence belongs to %v, want %s (%v)", stats["transaction_id"], res.TransactionID, err)
	}

	kinds := map[string]int{}
	for _, ref := range res.Evidence {
		kinds[ref.Kind]++
	}
	if kinds[driver.KindJUnit] != 1 || kinds[driver.KindAudio] != 1 || kinds[driver.KindLog] != 1 || kinds[driver.KindVoiceArtifact] != 4 {
		t.Errorf("evidence kinds = %v", kinds)
	}
	for _, ref := range res.Evidence {
		switch ref.Kind {
		case driver.KindJUnit:
			if !bytes.Contains(readEvidence(t, f, ref), []byte("<testcase")) {
				t.Error("the junit evidence has no test case")
			}
		case driver.KindLog:
			if !strings.Contains(string(readEvidence(t, f, ref)), "TransactionID: "+res.TransactionID) {
				t.Error("the stdout evidence lacks the transaction id")
			}
		}
	}
	if res.ClassificationHint != driver.HintProduct {
		t.Errorf("hint = %q; the mock's sample artifacts fail six tests of the template, which is a product verdict", res.ClassificationHint)
	}
}

const dropScoreScript = `#!/bin/sh
for a; do
  if [ "$prev" = "-out" ]; then dir=$(dirname "$a"); fi
  prev=$a
done
%s "$@"
rc=$?
rm -f "$dir"/*_score.json
exit $rc
`

func TestDriver_AC2_missingScoreIsAnEnvironmentHint(t *testing.T) {
	f := refundFixture(t)
	script := filepath.Join(t.TempDir(), "twoway-no-score")
	if err := os.WriteFile(script, []byte(strings.Replace(dropScoreScript, "%s", voiceMock(t), 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	d := f.driver(driver.Config{Bin: script, Timeout: time.Minute})
	res, err := d.Run(context.Background(), hostSession(t), f.spec("12345"))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "SCORE" {
		t.Fatalf("missing = %v, want [SCORE]", res.Missing)
	}
	if res.ClassificationHint != driver.HintEnvironment || len(res.Hints) != 1 || res.Hints[0] != "route must enable qa_scoring/translation_scoring" {
		t.Errorf("hint %q, hints %v", res.ClassificationHint, res.Hints)
	}
	if _, ok := res.Artifacts["SCORE"]; ok || len(res.Artifacts) != 3 {
		t.Errorf("artifacts = %v, want TRANSCRIPT, STATS and QA only", res.Artifacts)
	}

	var tpl struct {
		Tests []struct{ Name, Source string }
	}
	raw, _ := os.ReadFile(filepath.Join(repoRoot(t), "FORGEQA", "examples", "twoway", "translation-refund-es-en.compiled.json"))
	if err := json.Unmarshal(raw, &tpl); err != nil {
		t.Fatal(err)
	}
	score := map[string]bool{}
	for _, tc := range tpl.Tests {
		if tc.Source == "SCORE" {
			score[tc.Name] = true
		}
	}
	if len(score) == 0 {
		t.Fatal("the template has no SCORE test, the case proves nothing")
	}
	seen := 0
	for _, r := range res.NativeResults {
		if score[r.Name] {
			seen++
			if r.Status == common.TestStatusPass {
				t.Errorf("SCORE test %s is marked passed although the SCORE object is missing", r.Name)
			}
		}
	}
	if seen != len(score) {
		t.Errorf("%d of %d SCORE tests are in the native results", seen, len(score))
	}
}

func TestDriver_AC3_concurrentRunsUseDistinctPortsAndPrefixes(t *testing.T) {
	f := refundFixture(t)
	d := f.driver(driver.Config{Bin: voiceMock(t), Timeout: time.Minute, PortMin: 5100, PortMax: 5109})

	var (
		mu      sync.Mutex
		arrived int
		both    = make(chan struct{})
	)
	meet := func() {
		mu.Lock()
		arrived++
		if arrived == 2 {
			close(both)
		}
		mu.Unlock()
		select {
		case <-both:
		case <-time.After(30 * time.Second):
			t.Error("the two runs never overlapped")
		}
	}
	sessions := make([]*recSession, 2)
	for i := range sessions {
		sessions[i] = &recSession{Session: hostSession(t), real: true, before: meet}
	}
	results := make([]driver.Result, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = d.Run(context.Background(), sessions[i], f.spec("12345"))
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}

	a, b := sessions[0].Argvs()[0], sessions[1].Argvs()[0]
	if flagValue(a, "-listen") == flagValue(b, "-listen") {
		t.Errorf("both runs listen on %s", flagValue(a, "-listen"))
	}
	if flagValue(a, "-out") == flagValue(b, "-out") {
		t.Errorf("both runs write %s", flagValue(a, "-out"))
	}
	keys := map[string]bool{}
	for _, r := range results {
		if len(r.Missing) != 0 {
			t.Errorf("a run lost its artifacts: %v", r.Missing)
		}
		for _, ref := range r.Evidence {
			if keys[ref.Key] {
				t.Errorf("evidence key %s is used by both runs", ref.Key)
			}
			keys[ref.Key] = true
		}
	}
}
