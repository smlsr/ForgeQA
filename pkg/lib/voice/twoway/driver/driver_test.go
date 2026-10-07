package driver_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/voice/twoway/driver"
)

func costly() driver.Route {
	return driver.Route{Dest: "sip:12345-assemblyai@127.0.0.1:5060", Features: []string{"translation", "assemblyai_asr"}, Languages: []string{"en-US", "es-ES"}, CostClass: driver.CostHigh, EnabledIn: []string{"ci", "local"}}
}

func TestDriver_AC4_costlyRouteNeedsAnApproval(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{}, routesWith(costly())...)
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)

	_, err := d.Run(context.Background(), sess, f.spec("12345-assemblyai"))
	var need *driver.ApprovalRequiredError
	if !errors.Is(err, driver.ErrApprovalRequired) || !errors.As(err, &need) {
		t.Fatalf("Run = %v, want ErrApprovalRequired", err)
	}
	if len(sess.Argvs()) != 0 {
		t.Fatalf("a call was placed before the approval: %v", sess.Argvs())
	}
	reqs := f.Approvals.CallsTo("Request")
	if len(reqs) != 1 || reqs[0].Args[1] != string(common.ApprovalKindCostlySkill) {
		t.Fatalf("approval requests = %+v, want one costly_skill", reqs)
	}
	pending, err := f.Approvals.Await(context.Background(), need.ApprovalID)
	if !errors.Is(err, ports.ErrAwaiting) || pending.Kind != common.ApprovalKindCostlySkill || pending.Subject != "12345-assemblyai" {
		t.Fatalf("approval = %+v (%v), want a pending costly_skill for the route", pending, err)
	}

	spec := f.spec("12345-assemblyai")
	spec.ApprovalID = need.ApprovalID
	if _, err := d.Run(context.Background(), sess, spec); !errors.Is(err, driver.ErrApprovalRequired) {
		t.Fatalf("Run with a pending approval = %v, want ErrApprovalRequired", err)
	}
	if _, err := f.Approvals.Decide(context.Background(), need.ApprovalID, common.ApprovalDecision{Approve: true, Actor: "qa-lead"}); err != nil {
		t.Fatal(err)
	}
	res, err := d.Run(context.Background(), sess, spec)
	if err != nil {
		t.Fatalf("Run with the approval granted: %v", err)
	}
	if res.TransactionID != "CAtid0001" || len(sess.Argvs()) != 1 {
		t.Errorf("result = %+v after %d calls, want the call placed once", res.TwowayRunResult, len(sess.Argvs()))
	}
}

func TestDriver_AC4_rejectedOrForeignApprovalDoesNotRun(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{}, routesWith(costly())...)
	sess := f.session()
	spec := f.spec("12345-assemblyai")
	_, err := d.Run(context.Background(), sess, spec)
	var need *driver.ApprovalRequiredError
	if !errors.As(err, &need) {
		t.Fatalf("Run = %v", err)
	}
	if _, err := f.Approvals.Decide(context.Background(), need.ApprovalID, common.ApprovalDecision{Approve: false, Actor: "qa-lead", Reason: "budget"}); err != nil {
		t.Fatal(err)
	}
	spec.ApprovalID = need.ApprovalID
	if _, err := d.Run(context.Background(), sess, spec); !errors.Is(err, driver.ErrApprovalRequired) || !strings.Contains(err.Error(), "rejected") {
		t.Errorf("Run with a rejected approval = %v, want ErrApprovalRequired (rejected)", err)
	}
	other, err := f.Approvals.Request(context.Background(), common.ApprovalRequest{ProjectID: "p", Kind: common.ApprovalKindCostlySkill, Subject: "other-route"})
	if err != nil {
		t.Fatal(err)
	}
	spec.ApprovalID = other.ID
	if _, err := d.Run(context.Background(), sess, spec); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Run with an approval for another route = %v, want ErrInvalid", err)
	}
	spec.ApprovalID = "missing"
	if _, err := d.Run(context.Background(), sess, spec); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Run with an unknown approval = %v, want ErrNotFound", err)
	}
	if n := len(sess.Argvs()); n != 0 {
		t.Errorf("%d calls were placed, want none", n)
	}
}

func TestDriver_AC4_allowCostlyFlagSkipsTheApproval(t *testing.T) {
	f := newFixture(t)
	cfg := driver.ConfigFromEnv(func(k string) string {
		if k == driver.EnvAllowCostly {
			return "true"
		}
		return ""
	})
	d := f.driver(cfg, routesWith(costly())...)
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)
	if _, err := d.Run(context.Background(), sess, f.spec("12345-assemblyai")); err != nil {
		t.Fatalf("Run with QA_ALLOW_COSTLY_SKILLS=true: %v", err)
	}
	if n := len(f.Approvals.CallsTo("Request")); n != 0 {
		t.Errorf("%d approvals requested, want none", n)
	}
}

func TestDriver_AC4_noApprovalsPortRefusesACostlyRoute(t *testing.T) {
	f := newFixture(t)
	d, err := driver.New(driver.Deps{Catalog: mustCatalog(t, costly()), Objects: f.Objects, Evidence: f.Evidence, Probe: func(string, int) bool { return true }}, driver.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Run(context.Background(), f.session(), f.spec("12345-assemblyai")); !errors.Is(err, driver.ErrApprovalRequired) {
		t.Errorf("Run = %v, want ErrApprovalRequired", err)
	}
}

func TestDriver_AC6_argvGolden(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{Bin: "/opt/twoway/twoway"}, routesWith(driver.Route{Dest: "tenanted", Features: []string{"tenant"}, Headers: map[string]string{"X-ADDI-Tenant": "TWOWAYTEST"}})...)
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)
	spec := f.spec("12345")
	spec.PortRange = [2]int{5120, 5130}
	if _, err := d.Run(context.Background(), sess, spec); err != nil {
		t.Fatal(err)
	}
	spec.Route = "tenanted"
	spec.OutPrefix = "custom"
	if _, err := d.Run(context.Background(), sess, spec); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, a := range sess.Argvs() {
		got.WriteString(normalizeArgv(a) + "\n")
	}
	want, err := os.ReadFile("testdata/argv.golden")
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("argv differs from testdata/argv.golden\n got:\n%s want:\n%s", got.String(), want)
	}
}

func TestDriver_AC6_cwdMakesPathsRelativeToTheTwowayDirectory(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{Cwd: "AutomatedSIP/twoway", Bin: "./twoway"})
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)
	if _, err := d.Run(context.Background(), sess, f.spec("12345")); err != nil {
		t.Fatal(err)
	}
	argv := sess.Argvs()[0]
	if sess.cwds[0] != "AutomatedSIP/twoway" {
		t.Errorf("cwd = %q", sess.cwds[0])
	}
	for _, flag := range []string{"-wav", "-template", "-out", "--junitfile"} {
		if v := flagValue(argv, flag); !strings.HasPrefix(v, "../../.qa-voice/") {
			t.Errorf("%s = %q, want a path relative to AutomatedSIP/twoway", flag, v)
		}
	}
}

func TestDriver_AC6_artifactsFromAGCSBucket(t *testing.T) {
	f := newFixture(t)
	for name, body := range allObjects {
		if _, err := f.Buckets.Put(context.Background(), name, strings.NewReader(body), int64(len(body)), "application/json"); err != nil {
			t.Fatal(err)
		}
	}
	d := f.driver(driver.Config{Bucket: "addi-dev-tests"})
	sess := f.session()
	sess.onExec = func(s *recSession, argv []string) (common.ExecOutput, error) {
		if flagValue(argv, "-bucket") != "addi-dev-tests" {
			t.Errorf("-bucket = %q", flagValue(argv, "-bucket"))
		}
		return twowayWrote(allPass, nil)(s, argv)
	}
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 0 || len(res.Artifacts) != 4 {
		t.Fatalf("missing %v, artifacts %v; want the four objects from the bucket", res.Missing, res.Artifacts)
	}
	if got := string(readEvidence(t, f, common.ArtifactRef{Key: res.Artifacts["STATS"]})); got != `{"legs":2}` {
		t.Errorf("STATS evidence = %q", got)
	}
}

func TestDriver_AC6_aBucketNeedsAnOpener(t *testing.T) {
	f := newFixture(t)
	d, err := driver.New(driver.Deps{Catalog: mustCatalog(t, routesWith()...), Objects: f.Objects, Evidence: f.Evidence, Probe: func(string, int) bool { return true }}, driver.Config{Bucket: "addi-dev-tests"})
	if err != nil {
		t.Fatal(err)
	}
	sess := f.session()
	if _, err := d.Run(context.Background(), sess, f.spec("12345")); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Run = %v, want ErrInvalid", err)
	}
	if len(sess.Argvs()) != 0 {
		t.Errorf("a call was placed against a bucket it cannot read")
	}
}

func TestDriver_AC6_waitsForALateArtifact(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{Bucket: "addi-dev-tests", ArtifactWait: 3 * time.Second, PollEvery: 10 * time.Millisecond})
	for name, body := range allObjects {
		if name == "CAtid0001_score.json" {
			continue
		}
		if _, err := f.Buckets.Put(context.Background(), name, strings.NewReader(body), int64(len(body)), "application/json"); err != nil {
			t.Fatal(err)
		}
	}
	sess := f.session()
	sess.onExec = twowayWrote(allPass, nil)
	go func() {
		time.Sleep(60 * time.Millisecond)
		_, _ = f.Buckets.Put(context.Background(), "CAtid0001_score.json", strings.NewReader(`{"late":true}`), -1, "application/json")
	}()
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 0 || res.ClassificationHint != "" {
		t.Errorf("missing %v hint %q, want the late SCORE object picked up", res.Missing, res.ClassificationHint)
	}
}

func TestDriver_AC6_junitNativeResultsKeepHaveAndExpected(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = twowayWrote(junitXML(
		okCase("LegsCheck"),
		failCase("Greeting", "Have: Thank you for calling Expected: ContainsI hello\n"),
		`<testcase name="Csat" time="0"><skipped message="x"></skipped></testcase>`,
	), allObjects)
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]common.TestResult{}
	for _, r := range res.NativeResults {
		by[r.Name] = r
	}
	if by["LegsCheck"].Status != common.TestStatusPass || by["Csat"].Status != common.TestStatusSkipped {
		t.Errorf("statuses = %+v", by)
	}
	g := by["Greeting"]
	if g.Status != common.TestStatusFail || g.Attempts[0].Error != "Have: Thank you for calling Expected: ContainsI hello" {
		t.Errorf("Greeting = %+v, want the fail with Have/Expected", g)
	}
	if res.ClassificationHint != driver.HintProduct {
		t.Errorf("hint = %q, want product: the call ran, artifacts are all there, a test failed", res.ClassificationHint)
	}
}

func TestDriver_AC6_missingStatsHasAGenericHint(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	objects := map[string]string{"CAtid0001.json": "{}", "CAtid0001_qa.json": "{}", "CAtid0001_score.json": "{}"}
	sess.onExec = twowayWrote(allPass, objects)
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Missing) != 1 || res.Missing[0] != "STATS" || res.ClassificationHint != driver.HintEnvironment {
		t.Fatalf("missing %v hint %q", res.Missing, res.ClassificationHint)
	}
	if len(res.Hints) != 1 || !strings.Contains(res.Hints[0], "CAtid0001_stats.json") || strings.Contains(res.Hints[0], "qa_scoring") {
		t.Errorf("hints = %v, want the STATS object name and no scoring advice", res.Hints)
	}
	for _, r := range res.NativeResults {
		if r.Name == "LegsCheck" && r.Status == common.TestStatusPass {
			t.Errorf("LegsCheck reads STATS and must not pass when STATS is missing")
		}
	}
}

func TestDriver_AC6_aCallThatNeverConnectedIsEnvironment(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = func(*recSession, []string) (common.ExecOutput, error) {
		return common.ExecOutput{ExitCode: 1, Stderr: "sip: 408 request timeout"}, nil
	}
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	if res.ClassificationHint != driver.HintEnvironment || res.TransactionID != "" {
		t.Fatalf("result = %+v", res)
	}
	if got := strings.Join(res.Hints, "|"); !strings.Contains(got, "did not connect") || !strings.Contains(got, "JUnit") {
		t.Errorf("hints = %v", res.Hints)
	}
	if len(res.Missing) != 4 {
		t.Errorf("missing = %v, want every required source", res.Missing)
	}
	for _, r := range res.NativeResults {
		if r.Status == common.TestStatusPass {
			t.Errorf("%s passed although no call happened", r.Name)
		}
	}
}

func TestDriver_AC6_aTimedOutCallIsEnvironmentNotAnError(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{Timeout: 2 * time.Second})
	sess := f.session()
	sess.onExec = func(*recSession, []string) (common.ExecOutput, error) {
		return common.ExecOutput{ExitCode: -1, Stdout: ids}, errors.New("sandbox: command timed out after 2s")
	}
	spec := f.spec("12345")
	spec.Timeout = 1500 * time.Millisecond
	res, err := d.Run(context.Background(), sess, spec)
	if err != nil {
		t.Fatalf("Run = %v, want a result", err)
	}
	if res.ClassificationHint != driver.HintEnvironment || !strings.Contains(strings.Join(res.Hints, "|"), "did not complete") {
		t.Errorf("result = %+v", res)
	}
}

func TestDriver_AC6_theExecTimeoutIsTheSpecTimeout(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	var got []int
	sess := &optsSession{recSession: f.session(), seen: &got}
	if _, err := d.Run(context.Background(), sess, f.spec("12345")); err != nil {
		t.Fatal(err)
	}
	spec := f.spec("12345")
	spec.Timeout = 90 * time.Second
	if _, err := d.Run(context.Background(), sess, spec); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != 480 || got[1] != 90 {
		t.Errorf("exec timeouts = %v, want [480 90]", got)
	}
}

type optsSession struct {
	*recSession
	seen *[]int
}

func (s *optsSession) Exec(ctx context.Context, argv []string, o common.ExecOptions) (common.ExecOutput, error) {
	*s.seen = append(*s.seen, o.TimeoutSec)
	return s.recSession.Exec(ctx, argv, o)
}

func TestDriver_AC6_errorsThatStopTheRun(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	ctx := context.Background()
	cases := map[string]struct {
		spec func() driver.RunSpec
		want error
	}{
		"empty route":      {func() driver.RunSpec { return f.spec("") }, ports.ErrInvalid},
		"unknown route":    {func() driver.RunSpec { return f.spec("nope") }, ports.ErrNotFound},
		"no wav key":       {func() driver.RunSpec { s := f.spec("12345"); s.WavKey = ""; return s }, ports.ErrInvalid},
		"wav not stored":   {func() driver.RunSpec { s := f.spec("12345"); s.WavKey = "gone.wav"; return s }, ports.ErrNotFound},
		"template missing": {func() driver.RunSpec { s := f.spec("12345"); s.TemplateKey = "gone.json"; return s }, ports.ErrNotFound},
		"bad port range":   {func() driver.RunSpec { s := f.spec("12345"); s.PortRange = [2]int{9, 3}; return s }, nil},
	}
	for name, c := range cases {
		_, err := d.Run(ctx, f.session(), c.spec())
		if err == nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: Run = %v, want %v", name, err, c.want)
		}
	}
	if _, err := d.Run(ctx, nil, f.spec("12345")); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("nil session: Run = %v, want ErrInvalid", err)
	}
	f.put("bad.json", []byte("not json"))
	s := f.spec("12345")
	s.TemplateKey = "bad.json"
	if _, err := d.Run(ctx, f.session(), s); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("unparsable template: Run = %v, want ErrInvalid", err)
	}
}

func TestDriver_AC6_aRouteDisabledInTheEnvironmentIsRefused(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{Env: driver.EnvStaging})
	sess := f.session()
	if _, err := d.Run(context.Background(), sess, f.spec("12345")); !errors.Is(err, ports.ErrInvalid) || !strings.Contains(err.Error(), "staging") {
		t.Errorf("Run = %v, want ErrInvalid naming staging", err)
	}
	if len(sess.Argvs()) != 0 {
		t.Error("a call was placed on a route that is not enabled here")
	}
}

func TestDriver_AC6_aDeniedWriteStopsTheRun(t *testing.T) {
	f := newFixture(t)
	f.Sandbox.FailWith("WriteFile", ports.ErrPolicyDenied)
	d := f.driver(driver.Config{})
	if _, err := d.Run(context.Background(), f.session(), f.spec("12345")); !errors.Is(err, ports.ErrPolicyDenied) {
		t.Errorf("Run = %v, want ErrPolicyDenied", err)
	}
}

func TestDriver_AC6_aFailingEvidenceStoreStopsTheRun(t *testing.T) {
	f := newFixture(t)
	f.Evidence.FailWith("Save", errors.New("object store down"))
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)
	if _, err := d.Run(context.Background(), sess, f.spec("12345")); err == nil || !strings.Contains(err.Error(), "object store down") {
		t.Errorf("Run = %v, want the store failure", err)
	}
}

func TestDriver_AC6_everyRunStoresItsEvidenceUnderItsPrefix(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = func(s *recSession, argv []string) (common.ExecOutput, error) {
		if err := s.WriteFile(context.Background(), flagValue(argv, "-out")+"_call.wav", []byte("RIFFrecording")); err != nil {
			return common.ExecOutput{}, err
		}
		return twowayWrote(allPass, allObjects)(s, argv)
	}
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, ref := range res.Evidence {
		kinds[ref.Kind]++
		if !strings.Contains(ref.Key, "/voice/"+res.OutPrefix+"/") {
			t.Errorf("evidence key %s is not under the run prefix %s", ref.Key, res.OutPrefix)
		}
	}
	want := map[string]int{driver.KindAudio: 2, driver.KindJUnit: 1, driver.KindLog: 1, driver.KindVoiceArtifact: 4}
	for k, n := range want {
		if kinds[k] != n {
			t.Errorf("evidence of kind %s = %d, want %d (all: %v)", k, kinds[k], n, kinds)
		}
	}
	if got := string(readEvidence(t, f, common.ArtifactRef{Key: res.Artifacts[driver.SourceRecording]})); got != "RIFFrecording" {
		t.Errorf("recording evidence = %q", got)
	}
}

func TestDriver_AC6_stdoutEvidenceIsRedacted(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = func(s *recSession, argv []string) (common.ExecOutput, error) {
		out, err := twowayWrote(allPass, allObjects)(s, argv)
		out.Stdout += "Authorization: Bearer abc.def.ghi\n"
		return out, err
	}
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range res.Evidence {
		if ref.Kind == driver.KindLog {
			if got := string(readEvidence(t, f, ref)); strings.Contains(got, "abc.def.ghi") {
				t.Errorf("the stdout log keeps a bearer token: %q", got)
			}
		}
	}
}

func TestDriver_AC6_portAdapterRunsAndRejectsAnEmptyRoute(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)
	p := d.ForRun(testRun)
	spec := common.TwowayRunSpec{Route: "12345", WavKey: wavKey, TemplateKey: tplKey, Bucket: "disk", OutPrefix: "out", TimeoutSec: 60}
	res, err := p.Run(context.Background(), sess, spec)
	if err != nil || res.TransactionID != "CAtid0001" || len(res.Artifacts) != 4 {
		t.Fatalf("Run = %+v, %v", res, err)
	}
	if prefix := flagValue(sess.Argvs()[0], "-out"); !strings.Contains(prefix, "/out_") {
		t.Errorf("-out = %q, want the spec prefix", prefix)
	}
	spec.Route = ""
	if _, err := p.Run(context.Background(), sess, spec); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("Run(no route) = %v, want ErrInvalid", err)
	}
}

func TestDriver_newRejectsMissingDeps(t *testing.T) {
	f := newFixture(t)
	cat := mustCatalog(t, routesWith()...)
	for name, deps := range map[string]driver.Deps{
		"catalog":  {Objects: f.Objects, Evidence: f.Evidence},
		"objects":  {Catalog: cat, Evidence: f.Evidence},
		"evidence": {Catalog: cat, Objects: f.Objects},
	} {
		if _, err := driver.New(deps, driver.Config{}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("New without %s = %v, want ErrInvalid", name, err)
		}
	}
}

func TestDriver_AC3_overlappingRunsOfOneDriverLeaseDistinctPorts(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{PortMin: 5100, PortMax: 5101})
	var (
		mu      sync.Mutex
		arrived int
		release = make(chan struct{})
	)
	hook := func(s *recSession, argv []string) (common.ExecOutput, error) {
		mu.Lock()
		arrived++
		if arrived == 2 {
			close(release)
		}
		mu.Unlock()
		select {
		case <-release:
		case <-time.After(5 * time.Second):
			t.Error("the second run never started while the first was running")
		}
		return twowayWrote(allPass, allObjects)(s, argv)
	}
	sessions := []*recSession{f.session(), f.session()}
	for _, s := range sessions {
		s.onExec = hook
	}
	var wg sync.WaitGroup
	results := make([]driver.Result, 2)
	errs := make([]error, 2)
	for i := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = d.Run(context.Background(), sessions[i], f.spec("12345"))
		}()
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	a, b := sessions[0].Argvs()[0], sessions[1].Argvs()[0]
	if flagValue(a, "-listen") == flagValue(b, "-listen") || flagValue(a, "-out") == flagValue(b, "-out") {
		t.Errorf("runs share a port or prefix:\n%v\n%v", a, b)
	}
	if results[0].Artifacts["STATS"] == results[1].Artifacts["STATS"] {
		t.Errorf("evidence keys collide: %s", results[0].Artifacts["STATS"])
	}
}

func TestDriver_AC3_aThirdRunWaitsForNoPort(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{PortMin: 5100, PortMax: 5100})
	started, finish := make(chan struct{}), make(chan struct{})
	first := f.session()
	first.onExec = func(s *recSession, argv []string) (common.ExecOutput, error) {
		close(started)
		<-finish
		return twowayWrote(allPass, allObjects)(s, argv)
	}
	done := make(chan error, 1)
	go func() {
		_, err := d.Run(context.Background(), first, f.spec("12345"))
		done <- err
	}()
	<-started
	if _, err := d.Run(context.Background(), f.session(), f.spec("12345")); !errors.Is(err, driver.ErrNoFreePort) {
		t.Errorf("second Run = %v, want ErrNoFreePort", err)
	}
	close(finish)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	sess := f.session()
	sess.onExec = twowayWrote(allPass, allObjects)
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil || res.Port != 5100 {
		t.Errorf("Run after the port was released = port %d, %v; want 5100", res.Port, err)
	}
}

func TestDriver_AC6_aGarbledJUnitFileIsEnvironment(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = twowayWrote("<testsuites>", allObjects)
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	if res.ClassificationHint != driver.HintEnvironment || !strings.Contains(strings.Join(res.Hints, "|"), "parse junit") {
		t.Errorf("result = %+v", res)
	}
}

func TestDriver_AC6_exitWithoutResultsGetsAHint(t *testing.T) {
	f := newFixture(t)
	d := f.driver(driver.Config{})
	sess := f.session()
	sess.onExec = func(s *recSession, argv []string) (common.ExecOutput, error) {
		out, err := twowayWrote(junitXML(), allObjects)(s, argv)
		out.ExitCode = 3
		return out, err
	}
	res, err := d.Run(context.Background(), sess, f.spec("12345"))
	if err != nil {
		t.Fatal(err)
	}
	if res.ClassificationHint != driver.HintEnvironment || !strings.Contains(strings.Join(res.Hints, "|"), "exited 3") {
		t.Errorf("result = %+v", res)
	}
}
