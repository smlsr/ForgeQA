package driver

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestDriver_AC1_runStoresIdsNativeResultsAndArtifacts(t *testing.T) {
	e := newEnv(t, Config{})
	e.script(1)
	e.seed(t, "run-1", junitMixed)

	res, err := e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.TransactionID != testTID || res.ServerCID != testServer || res.ClientCID != testClient {
		t.Errorf("ids = %q %q %q", res.TransactionID, res.ServerCID, res.ClientCID)
	}
	if len(res.NativeResults) != 3 {
		t.Fatalf("native results = %d, want 3: %+v", len(res.NativeResults), res.NativeResults)
	}
	if statusOf(res, "LegsCheck") != common.TestStatusPass || statusOf(res, "AC4_event_refund_marker") != common.TestStatusFail {
		t.Errorf("statuses: %+v", res.NativeResults)
	}
	if len(res.Native) != 1 || res.Native[0].Have != "N/A" || res.Native[0].Expected != "!= N/A" {
		t.Errorf("Have/Expected = %+v", res.Native)
	}
	for _, src := range []string{"TRANSCRIPT", "STATS", "QA", "SCORE"} {
		key := res.Artifacts[src]
		if key == "" {
			t.Fatalf("no artifact for %s: %v", src, res.Artifacts)
		}
		if !bytes.Equal(storeBytes(t, e, key), sample(t, src)) {
			t.Errorf("%s evidence differs from the bucket object", src)
		}
	}
	if len(res.Missing) != 0 || res.ClassificationHint != "" {
		t.Errorf("missing=%v hint=%q, want none", res.Missing, res.ClassificationHint)
	}
	for _, name := range []string{"in.wav", "stdout.txt", "e2e-report-translation-refund-es-en.xml"} {
		if res.Evidence[name] == "" {
			t.Errorf("no %s evidence: %v", name, res.Evidence)
		}
	}
	if !bytes.Equal(storeBytes(t, e, res.Evidence["in.wav"]), tinyWAV()) {
		t.Errorf("in.wav evidence differs from the input WAV")
	}
}

func TestDriver_AC2_missingScoreIsAnEnvironmentProblem(t *testing.T) {
	e := newEnv(t, Config{})
	e.script(0)
	e.seed(t, "run-1", junitAllPass, "SCORE")

	res, err := e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "SCORE" {
		t.Fatalf("Missing = %v, want [SCORE]", res.Missing)
	}
	if res.ClassificationHint != "environment" {
		t.Errorf("ClassificationHint = %q, want environment", res.ClassificationHint)
	}
	if !contains(res.Hints, "route must enable qa_scoring/translation_scoring") {
		t.Errorf("Hints = %v", res.Hints)
	}
	if got := statusOf(res, "Score_CallerSentiment_Range"); got == common.TestStatusPass || got == "" {
		t.Errorf("a SCORE test is %q, want not passed", got)
	}
	if got := statusOf(res, "LegsCheck"); got != common.TestStatusPass {
		t.Errorf("a STATS test is %q, want pass", got)
	}
	if _, ok := res.Artifacts["SCORE"]; ok {
		t.Errorf("SCORE has an artifact key: %v", res.Artifacts)
	}
}

func TestDriver_AC3_concurrentRunsUseDistinctPortsAndPrefixes(t *testing.T) {
	e := newEnv(t, Config{PortRange: [2]int{5100, 5101}})
	e.driver.pool.probe = func(string, int) bool { return true }
	e.script(0)
	e.seed(t, "run-1", junitAllPass)
	e.seed(t, "run-2", junitAllPass)

	var wg sync.WaitGroup
	results := make([]RunResult, 2)
	errs := make([]error, 2)
	gate := make(chan struct{})
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			results[i], errs[i] = e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
		}()
	}
	close(gate)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	}
	a, b := results[0], results[1]
	if flag(a.Argv, "-listen") == flag(b.Argv, "-listen") {
		t.Errorf("both runs listen on %s", flag(a.Argv, "-listen"))
	}
	if flag(a.Argv, "-out") == flag(b.Argv, "-out") {
		t.Errorf("both runs write to %s", flag(a.Argv, "-out"))
	}
	if flag(a.Argv, "--junitfile") == flag(b.Argv, "--junitfile") {
		t.Errorf("both runs write junit to %s", flag(a.Argv, "--junitfile"))
	}
	for name, ka := range a.Evidence {
		if kb := b.Evidence[name]; kb == ka {
			t.Errorf("evidence %s of both runs is stored at %s", name, ka)
		}
	}
	calls := e.sandbox.CallsTo("Exec")
	if len(calls) != 2 || calls[0].Args[0] == calls[1].Args[0] {
		t.Errorf("recorded exec argv are not distinct: %v", calls)
	}
}

func TestDriver_AC4_costlyRouteNeedsAnApproval(t *testing.T) {
	e := newEnv(t, Config{ProjectID: "proj-1"})
	e.script(0)
	e.seed(t, "run-1", junitAllPass)
	spec := e.spec(costlyRoute())

	_, err := e.driver.Run(context.Background(), e.session, spec)
	if !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("Run err = %v, want ErrApprovalRequired", err)
	}
	var need *ApprovalRequiredError
	if !errors.As(err, &need) || need.ApprovalID == "" {
		t.Fatalf("error carries no approval id: %v", err)
	}
	reqs := e.approvals.CallsTo("Request")
	if len(reqs) != 1 || reqs[0].Args[1] != string(common.ApprovalKindCostlySkill) {
		t.Fatalf("approval requests = %v, want one costly_skill", reqs)
	}
	if len(e.sandbox.CallsTo("Exec")) != 0 {
		t.Errorf("twoway ran before the approval")
	}

	spec.ApprovalID = need.ApprovalID
	if _, err := e.driver.Run(context.Background(), e.session, spec); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("pending approval: err = %v, want ErrApprovalRequired", err)
	}
	if _, err := e.approvals.Decide(context.Background(), need.ApprovalID, common.ApprovalDecision{Approve: true, Actor: "reviewer"}); err != nil {
		t.Fatal(err)
	}
	res, err := e.driver.Run(context.Background(), e.session, spec)
	if err != nil {
		t.Fatalf("approved Run: %v", err)
	}
	if res.TransactionID != testTID {
		t.Errorf("approved run has no ids: %+v", res)
	}
}

func TestDriver_AC4_aRejectedOrForeignApprovalDoesNotUnlockTheRoute(t *testing.T) {
	e := newEnv(t, Config{})
	e.script(0)
	e.seed(t, "run-1", junitAllPass)
	spec := e.spec(costlyRoute())
	_, err := e.driver.Run(context.Background(), e.session, spec)
	var need *ApprovalRequiredError
	if !errors.As(err, &need) {
		t.Fatalf("Run err = %v", err)
	}
	if _, err := e.approvals.Decide(context.Background(), need.ApprovalID, common.ApprovalDecision{Approve: false, Actor: "reviewer"}); err != nil {
		t.Fatal(err)
	}
	spec.ApprovalID = need.ApprovalID
	if _, err := e.driver.Run(context.Background(), e.session, spec); !errors.Is(err, ErrApprovalRequired) {
		t.Errorf("rejected approval: err = %v, want ErrApprovalRequired", err)
	}

	other, err := e.approvals.Request(context.Background(), common.ApprovalRequest{ProjectID: "p", Kind: common.ApprovalKindCostlySkill, Subject: "some-other-route"})
	must(t, err)
	_, err = e.approvals.Decide(context.Background(), other.ID, common.ApprovalDecision{Approve: true, Actor: "reviewer"})
	must(t, err)
	spec.ApprovalID = other.ID
	if _, err := e.driver.Run(context.Background(), e.session, spec); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("approval for another route: err = %v, want ErrInvalid", err)
	}
}

func TestDriver_AC4_allowCostlyRunsWithoutApproval(t *testing.T) {
	e := newEnv(t, Config{AllowCostly: true})
	e.script(0)
	e.seed(t, "run-1", junitAllPass)
	if _, err := e.driver.Run(context.Background(), e.session, e.spec(costlyRoute())); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if n := len(e.approvals.CallsTo("Request")); n != 0 {
		t.Errorf("%d approvals requested with QA_ALLOW_COSTLY_SKILLS on", n)
	}
}

func TestDriver_AC6_argvMatchesTheGolden(t *testing.T) {
	e := newEnv(t, Config{Bin: "/opt/twoway/twoway", Bucket: "addi-dev-tests", Cwd: "AutomatedSIP/twoway", ListenBind: "127.0.0.1", PortRange: [2]int{5100, 5199}})
	e.driver.pool.probe = func(string, int) bool { return true }
	e.script(0)
	route := lowRoute()
	route.TenantHeader = "TWOWAYTEST"

	res, err := e.driver.Run(context.Background(), e.session, e.spec(route))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	got := strings.Join(res.Argv, "\n") + "\n"
	want := string(mustRead(t, "testdata/argv.golden"))
	if got != want {
		t.Errorf("argv differs from testdata/argv.golden:\n%s\nwant:\n%s", got, want)
	}
	if cwd := e.sandbox.CallsTo("Exec"); len(cwd) != 1 {
		t.Errorf("exec calls = %d", len(cwd))
	}
}

func TestDriver_AC6_destUsesTheTemplateAndPassesTheTenantHeader(t *testing.T) {
	d, err := New(Deps{Store: newEnv(t, Config{}).store}, Config{})
	must(t, err)
	if got, want := d.dest(lowRoute()), "sip:12345@127.0.0.1:5060"; got != want {
		t.Errorf("dest = %q, want %q", got, want)
	}
	uri := lowRoute()
	uri.Dest = "sip:glossary@10.0.0.1:5060"
	uri.TenantHeader = "TENANT ONE"
	if got, want := d.dest(uri), "sip:glossary@10.0.0.1:5060?X-ADDI-Tenant=TENANT+ONE"; got != want {
		t.Errorf("dest = %q, want %q", got, want)
	}
}

func TestDriver_AC6_downloadsArtifactsFromAGCSBucket(t *testing.T) {
	e := newEnv(t, Config{Bucket: "addi-dev-tests"})
	e.script(0)
	e.seed(t, "run-1", junitAllPass, "TRANSCRIPT", "STATS", "QA", "SCORE")
	for source, suffix := range suffixes {
		if _, err := e.bucket.Put(context.Background(), testTID+suffix, bytes.NewReader(sample(t, source)), -1, "application/json"); err != nil {
			t.Fatal(err)
		}
	}
	res, err := e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Missing) != 0 || len(res.Artifacts) != 4 {
		t.Fatalf("missing=%v artifacts=%v", res.Missing, res.Artifacts)
	}
	if flag(res.Argv, "-bucket") != "addi-dev-tests" {
		t.Errorf("-bucket = %q", flag(res.Argv, "-bucket"))
	}
	if !bytes.Equal(storeBytes(t, e, res.Artifacts["STATS"]), sample(t, "STATS")) {
		t.Errorf("STATS evidence differs from the bucket object")
	}
}

func TestDriver_AC6_aGCSBucketNeedsAnObjectStore(t *testing.T) {
	e := newEnv(t, Config{})
	d, err := New(Deps{Store: e.store}, Config{Bucket: "addi-dev-tests"})
	must(t, err)
	_, err = d.Run(context.Background(), e.session, e.spec(lowRoute()))
	if !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
}

func TestDriver_AC6_missingSourcesAndNoCallbackGetEnvironmentHints(t *testing.T) {
	t.Run("a missing QA artifact names the scoring flags", func(t *testing.T) {
		e := newEnv(t, Config{})
		e.script(0)
		e.seed(t, "run-1", junitAllPass, "QA")
		res, err := e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
		must(t, err)
		if len(res.Missing) != 1 || res.Missing[0] != "QA" || !contains(res.Hints, HintScoring) {
			t.Errorf("missing=%v hints=%v", res.Missing, res.Hints)
		}
	})
	t.Run("a missing STATS artifact is named", func(t *testing.T) {
		e := newEnv(t, Config{})
		e.script(0)
		e.seed(t, "run-1", junitAllPass, "STATS")
		res, err := e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
		must(t, err)
		if res.ClassificationHint != "environment" || !contains(res.Hints, "required artifact STATS was not in the bucket") {
			t.Errorf("hint=%q hints=%v", res.ClassificationHint, res.Hints)
		}
		if got := statusOf(res, "LegsCheck"); got == common.TestStatusPass {
			t.Errorf("a STATS test passed although STATS is missing")
		}
	})
	t.Run("no ids and no junit means no callback", func(t *testing.T) {
		e := newEnv(t, Config{})
		e.sandbox.OnExec("gotestsum", common.ExecOutput{ExitCode: 3, Stderr: "sip: no answer from 127.0.0.1:5060"})
		res, err := e.driver.Run(context.Background(), e.session, e.spec(lowRoute()))
		must(t, err)
		if res.ClassificationHint != "environment" || res.TransactionID != "" {
			t.Errorf("hint=%q tid=%q", res.ClassificationHint, res.TransactionID)
		}
		if len(res.Missing) != 4 {
			t.Errorf("Missing = %v, want the four required sources", res.Missing)
		}
		if !strings.Contains(strings.Join(res.Hints, "|"), "no callback") || !strings.Contains(strings.Join(res.Hints, "|"), "no junit report") {
			t.Errorf("Hints = %v", res.Hints)
		}
	})
}

func TestDriver_AC6_inputErrors(t *testing.T) {
	e := newEnv(t, Config{})
	ctx := context.Background()
	bad := e.spec(lowRoute())
	bad.WavKey = "missing/key.wav"
	if _, err := e.driver.Run(ctx, e.session, bad); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("missing wav: err = %v, want ErrNotFound", err)
	}
	empty := e.spec(Route{})
	if _, err := e.driver.Run(ctx, e.session, empty); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty route: err = %v, want ErrInvalid", err)
	}
	if _, err := e.driver.Run(ctx, nil, e.spec(lowRoute())); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("nil session: err = %v, want ErrInvalid", err)
	}
	off := lowRoute()
	off.EnabledIn = []string{"local"}
	if _, err := e.driver.Run(ctx, e.session, e.spec(off)); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("route off in ci: err = %v, want ErrInvalid", err)
	}
	e.sandbox.FailWith("Exec", ports.ErrClosed)
	if _, err := e.driver.Run(ctx, e.session, e.spec(lowRoute())); !errors.Is(err, ports.ErrClosed) {
		t.Errorf("failing session: err = %v, want ErrClosed", err)
	}
}

func TestDriver_AC6_aRouteEnabledInTheConfiguredEnvironmentRuns(t *testing.T) {
	e := newEnv(t, Config{Env: "staging"})
	e.script(0)
	e.seed(t, "run-1", junitAllPass)
	r := lowRoute()
	r.EnabledIn = []string{"staging"}
	if _, err := e.driver.Run(context.Background(), e.session, e.spec(r)); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestConfig_AC6_readsTheThreeEnvironmentKeys(t *testing.T) {
	env := map[string]string{"QA_TWOWAY_BIN": " /opt/twoway/twoway ", "QA_TWOWAY_BUCKET": "addi-dev-tests", "QA_ALLOW_COSTLY_SKILLS": "true"}
	cfg := ConfigFromEnv(func(k string) string { return env[k] })
	if cfg.Bin != "/opt/twoway/twoway" || cfg.Bucket != "addi-dev-tests" || !cfg.AllowCostly {
		t.Errorf("cfg = %+v", cfg)
	}
	def := ConfigFromEnv(func(string) string { return "" }).withDefaults()
	if def.Bin != "./twoway" || def.Bucket != "disk" || def.AllowCostly || def.PortRange != [2]int{5100, 5199} || def.Timeout.Seconds() != 480 {
		t.Errorf("defaults = %+v", def)
	}
}

func storeBytes(t testing.TB, e *env, key string) []byte {
	t.Helper()
	rc, _, err := e.store.Get(context.Background(), key)
	if err != nil {
		t.Fatalf("get %s: %v", key, err)
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	must(t, err)
	return data
}

func flag(argv []string, name string) string {
	for i, a := range argv {
		if a == name && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}

func mustRead(t testing.TB, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	must(t, err)
	return data
}
