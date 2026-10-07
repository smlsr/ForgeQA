package verifiers

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func approvedRunner(t *testing.T, m Manifest) (*Runner, *MemRegistry) {
	t.Helper()
	reg := NewMemRegistry()
	r := New(Options{Registry: reg, ProjectID: projectID})
	if _, err := r.Register(context.Background(), m); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := reg.Approve(context.Background(), projectID, m.Name, m.Fingerprint); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	return r, reg
}

func TestVerifiers_AC1_sipHeaderDiffRunsInSandbox(t *testing.T) {
	need(t, "python3")
	m, err := Load(sipToolDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	runner, _ := approvedRunner(t, m)

	t.Run("matching traces pass and the json diff is evidence", func(t *testing.T) {
		s := startSession(t)
		install(t, s, m, sipToolDir)
		in := map[string]string{"expected": putTrace(t, s, "expected.sip"), "observed": putTrace(t, s, "observed-ok.sip")}
		res, err := runner.Run(context.Background(), s, m, in)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if res.Outcome != OutcomePass || res.Suite.Status != common.TestStatusPass {
			t.Fatalf("outcome %s suite %s reason %s detail %q, want pass", res.Outcome, res.Suite.Status, res.Reason, res.Detail)
		}
		if len(res.Suite.Tests) != 7 {
			t.Fatalf("got %d tests, want one per expected header (7)", len(res.Suite.Tests))
		}
		for _, tr := range res.Suite.Tests {
			if tr.Status != common.TestStatusPass {
				t.Errorf("%s = %s, want pass", tr.Name, tr.Status)
			}
		}
		kinds := map[string]Evidence{}
		for _, e := range res.Evidence {
			kinds[e.Kind] = e
		}
		if _, ok := kinds[OutputJUnit]; !ok {
			t.Errorf("no junit evidence in %+v", res.Evidence)
		}
		diff, ok := kinds[OutputJSON]
		if !ok || !strings.Contains(string(diff.Data), `"missing": []`) || diff.SHA256 == "" {
			t.Errorf("json diff evidence = %+v, want the tool's diff with a sha256", diff)
		}
		var haveRef bool
		for _, a := range res.Suite.Artifacts {
			haveRef = haveRef || (a.Kind == OutputJSON && a.Key == "verifiers/sip-header-diff/out/diff.json" && a.SHA256 == diff.SHA256)
		}
		if !haveRef {
			t.Errorf("artifacts %+v do not reference the json diff", res.Suite.Artifacts)
		}
		if res.Suite.SkillKey != SkillKey {
			t.Errorf("SkillKey = %q, want %q", res.Suite.SkillKey, SkillKey)
		}
	})

	t.Run("a differing header fails and the diff names it", func(t *testing.T) {
		s := startSession(t)
		install(t, s, m, sipToolDir)
		in := map[string]string{"expected": putTrace(t, s, "expected.sip"), "observed": putTrace(t, s, "observed-bad.sip")}
		res, err := runner.Run(context.Background(), s, m, in)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if res.Outcome != OutcomeFail {
			t.Fatalf("outcome %s (%s), want fail: a product mismatch is a fail, not an error", res.Outcome, res.Reason)
		}
		tr := findTest(t, res, "X-Route-Queue")
		if tr.Status != common.TestStatusFail || !strings.Contains(tr.Attempts[0].Error, "support-tier-2") || !strings.Contains(tr.Attempts[0].Error, "billing") {
			t.Errorf("X-Route-Queue result = %+v, want a failure naming both values", tr)
		}
		for _, e := range res.Evidence {
			if e.Kind == OutputJSON && !strings.Contains(string(e.Data), "billing") {
				t.Errorf("diff evidence does not show the changed value: %s", e.Data)
			}
		}
	})
}

func TestVerifiers_AC2_networkOutsideAllowListIsError(t *testing.T) {
	manifest := bashManifest("net-probe", `"outputs":[{"name":"r","kind":"json","path":"out/r.json","assert":[{"path":"$.ok","op":"=","expected":true}]}],"needs":{"network":["example.com"]}`)
	script := "mkdir -p out && touch out/ran && echo '{\"ok\":true}' > out/r.json\n"
	m, dir := makeTool(t, "net-probe", manifest, map[string]string{"run.sh": script})

	t.Run("host missing from the allow-list is network_denied and the tool never runs", func(t *testing.T) {
		s := startSession(t, "registry.example.test")
		install(t, s, m, dir)
		learner := &recordingLearner{}
		runner := New(Options{AllowUnapproved: true, EgressAllow: []string{"registry.example.test"}, Learner: learner})
		res, err := runner.Run(context.Background(), s, m, nil)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if res.Outcome != OutcomeError || res.Reason != ReasonNetworkDenied || res.Suite.Status != common.TestStatusError {
			t.Fatalf("outcome %s reason %s suite %s, want error / network_denied / error", res.Outcome, res.Reason, res.Suite.Status)
		}
		if !strings.Contains(res.Detail, "example.com") {
			t.Errorf("detail %q does not name the denied host", res.Detail)
		}
		if _, err := s.ReadFile(context.Background(), m.Dir+"/out/ran"); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("the tool ran although its network was denied (ReadFile err = %v)", err)
		}
		for _, tr := range res.Suite.Tests {
			if tr.Status == common.TestStatusFail {
				t.Errorf("%s is a product fail, want error", tr.Name)
			}
		}
		if us := learner.all(); len(us) != 1 || us[0].Reason != ReasonNetworkDenied {
			t.Errorf("learner saw %+v, want one network_denied usage", us)
		}
	})

	t.Run("an empty allow-list denies everything", func(t *testing.T) {
		s := startSession(t)
		install(t, s, m, dir)
		res, err := New(Options{AllowUnapproved: true}).Run(context.Background(), s, m, nil)
		if err != nil || res.Reason != ReasonNetworkDenied {
			t.Fatalf("Run = %+v, %v; want network_denied", res, err)
		}
	})

	t.Run("a host on the allow-list runs", func(t *testing.T) {
		s := startSession(t, "*.com")
		install(t, s, m, dir)
		res, err := New(Options{AllowUnapproved: true, EgressAllow: []string{"example.com"}}).Run(context.Background(), s, m, nil)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if res.Outcome != OutcomePass {
			t.Fatalf("outcome %s (%s %s), want pass", res.Outcome, res.Reason, res.Detail)
		}
	})

	t.Run("a url input is checked like needs.network", func(t *testing.T) {
		um, udir := makeTool(t, "url-probe", bashManifest("url-probe", `"inputs":[{"name":"target","kind":"url","required":true}],"outputs":[{"name":"t","kind":"text","path":"out/t.txt"}]`),
			map[string]string{"run.sh": "mkdir -p out && echo \"$VERIFIER_INPUT_TARGET\" > out/t.txt\n"})
		s := startSession(t)
		install(t, s, um, udir)
		runner := New(Options{AllowUnapproved: true, EgressAllow: []string{"api.example.test"}})
		res, err := runner.Run(context.Background(), s, um, map[string]string{"target": "https://elsewhere.example.test/health"})
		if err != nil || res.Reason != ReasonNetworkDenied {
			t.Fatalf("Run = %+v, %v; want network_denied for elsewhere.example.test", res, err)
		}
		res, err = runner.Run(context.Background(), s, um, map[string]string{"target": "https://api.example.test/health"})
		if err != nil || res.Outcome != OutcomePass {
			t.Fatalf("Run = %+v, %v; want pass for the allowed host", res, err)
		}
	})

	t.Run("the egress proxy refusal printed by the tool is network_denied", func(t *testing.T) {
		pm, pdir := makeTool(t, "proxy-probe", bashManifest("proxy-probe", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`),
			map[string]string{"run.sh": "echo 'egress to this host is not allowed' >&2; exit 22\n"})
		s := startSession(t)
		install(t, s, pm, pdir)
		res, err := New(Options{AllowUnapproved: true}).Run(context.Background(), s, pm, nil)
		if err != nil || res.Reason != ReasonNetworkDenied || res.Outcome != OutcomeError {
			t.Fatalf("Run = %+v, %v; want error / network_denied", res, err)
		}
	})
}

func TestVerifiers_AC3_unapprovedIsRiskUntilApproved(t *testing.T) {
	m, dir := makeTool(t, "always-green", bashManifest("always-green", `"outputs":[{"name":"r","kind":"json","path":"out/r.json","assert":[{"path":"$.mismatches","op":"=","expected":0}]}]`),
		map[string]string{"run.sh": "mkdir -p out && echo '{\"mismatches\":0}' > out/r.json\n"})
	s := startSession(t)
	install(t, s, m, dir)
	reg := NewMemRegistry()
	runner := New(Options{Registry: reg, ProjectID: projectID})

	res, err := runner.Run(context.Background(), s, m, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Outcome != OutcomeRisk || res.Reason != ReasonUnapproved {
		t.Fatalf("outcome %s reason %s, want risk / unapproved_verifier", res.Outcome, res.Reason)
	}
	if res.Suite.Status != common.TestStatusPass {
		t.Errorf("suite status %s: the tool passed and the result must say so next to the risk", res.Suite.Status)
	}
	rec, err := reg.Get(context.Background(), projectID, m.Name)
	if err != nil || rec.Approved || rec.Fingerprint != m.Fingerprint || rec.Path != "tests/tools/always-green/verifier.json" {
		t.Fatalf("registered row = %+v, %v; want unapproved with the manifest's fingerprint", rec, err)
	}

	if err := reg.Approve(context.Background(), projectID, m.Name, m.Fingerprint); err != nil {
		t.Fatalf("Approve: %v", err)
	}
	res, err = runner.Run(context.Background(), s, m, nil)
	if err != nil {
		t.Fatalf("Run after approval: %v", err)
	}
	if res.Outcome != OutcomePass || res.Reason != ReasonNone || !res.Approved {
		t.Fatalf("after approval: outcome %s reason %s approved %v, want pass", res.Outcome, res.Reason, res.Approved)
	}
}

func TestVerifiers_AC3_approvalDoesNotSurviveAnEdit(t *testing.T) {
	m, dir := makeTool(t, "edited", bashManifest("edited", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`),
		map[string]string{"run.sh": "mkdir -p out && echo v1 > out/r.txt\n"})
	runner, reg := approvedRunner(t, m)
	s := startSession(t)
	install(t, s, m, dir)

	if res, err := runner.Run(context.Background(), s, m, nil); err != nil || res.Outcome != OutcomePass {
		t.Fatalf("approved run = %+v, %v; want pass", res, err)
	}
	if err := s.WriteFile(context.Background(), m.Dir+"/run.sh", []byte("mkdir -p out && echo v2 > out/r.txt\n")); err != nil {
		t.Fatal(err)
	}
	res, err := runner.Run(context.Background(), s, m, nil)
	if err != nil || res.Reason != ReasonFingerprintMismatch || res.Outcome != OutcomeError {
		t.Fatalf("edited tool run = %+v, %v; want error / fingerprint_mismatch", res, err)
	}

	if err := os.WriteFile(dir+"/run.sh", []byte("mkdir -p out && echo v2 > out/r.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m2, err := Load(dir)
	if err != nil || m2.Fingerprint == m.Fingerprint {
		t.Fatalf("Load after edit = %v, fingerprint changed: %v", err, m2.Fingerprint != m.Fingerprint)
	}
	if err := reg.Approve(context.Background(), projectID, m2.Name, m2.Fingerprint); !errors.Is(err, ports.ErrInvalidState) {
		t.Errorf("approving a fingerprint that is not the registered one = %v, want ErrInvalidState", err)
	}
	rec, err := runner.Register(context.Background(), m2)
	if err != nil || rec.Approved {
		t.Fatalf("re-register after edit = %+v, %v; want unapproved", rec, err)
	}
	res, err = runner.Run(context.Background(), s, m2, nil)
	if err != nil || res.Outcome != OutcomeRisk || res.Reason != ReasonUnapproved {
		t.Fatalf("edited and re-loaded run = %+v, %v; want risk / unapproved_verifier", res, err)
	}
}

func TestVerifiers_AC3_requireApprovalCanBeSwitchedOff(t *testing.T) {
	m, dir := makeTool(t, "lenient", bashManifest("lenient", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`),
		map[string]string{"run.sh": "mkdir -p out && echo ok > out/r.txt\n"})
	s := startSession(t)
	install(t, s, m, dir)
	res, err := New(Options{AllowUnapproved: true, Registry: NewMemRegistry(), ProjectID: projectID}).Run(context.Background(), s, m, nil)
	if err != nil || res.Outcome != OutcomePass || res.Approved {
		t.Fatalf("Run = %+v, %v; want pass without approval when verifiers.requireApproval is off", res, err)
	}
	res, err = New(Options{}).Run(context.Background(), s, m, nil)
	if err != nil || res.Outcome != OutcomeRisk {
		t.Fatalf("Run without a registry = %+v, %v; want risk, nothing is approved", res, err)
	}
}

func TestVerifiers_AC4_jsonAssertFailureShowsExpectedAndGot(t *testing.T) {
	manifest := bashManifest("mismatch-count", `"outputs":[{"name":"report","kind":"json","path":"out/report.json","assert":[{"path":"$.mismatches","op":"=","expected":0}]}]`)
	run := func(t *testing.T, body string) Result {
		t.Helper()
		m, dir := makeTool(t, "mismatch-count", manifest, map[string]string{"run.sh": "mkdir -p out && echo '" + body + "' > out/report.json\n"})
		s := startSession(t)
		install(t, s, m, dir)
		res, err := New(Options{AllowUnapproved: true}).Run(context.Background(), s, m, nil)
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		return res
	}

	res := run(t, `{"mismatches":2}`)
	if res.Outcome != OutcomeFail || len(res.Suite.Tests) != 1 {
		t.Fatalf("outcome %s with %d tests, want fail with one test", res.Outcome, len(res.Suite.Tests))
	}
	tr := res.Suite.Tests[0]
	if tr.Status != common.TestStatusFail {
		t.Errorf("status %s, want fail", tr.Status)
	}
	if got := tr.Attempts[0].Error; got != "expected 0 got 2" {
		t.Errorf("message %q, want %q", got, "expected 0 got 2")
	}
	if !strings.Contains(tr.Name, "$.mismatches = 0") {
		t.Errorf("name %q does not show the assertion", tr.Name)
	}

	if res := run(t, `{"mismatches":0}`); res.Outcome != OutcomePass || res.Suite.Tests[0].Status != common.TestStatusPass {
		t.Fatalf("mismatches 0: outcome %s, want pass", res.Outcome)
	}
}

func TestVerifiers_AC5_runFailuresAreErrorsNotProductFails(t *testing.T) {
	type tc struct {
		name, manifest, script string
		files                  map[string]string
		inputs                 map[string]string
		want                   Reason
	}
	out := `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`
	cases := []tc{
		{name: "tool crash with no output", manifest: bashManifest("crash", out), script: "echo boom >&2; exit 3\n", want: ReasonToolFailed},
		{name: "exit 0 without declared output", manifest: bashManifest("silent", out), script: "true\n", want: ReasonOutputMissing},
		{name: "exit code above 1 is a crash even with output", manifest: bashManifest("loud", out), script: "mkdir -p out; echo x > out/r.txt; exit 2\n", want: ReasonToolFailed},
		{name: "junit that is not xml", manifest: bashManifest("badxml", `"outputs":[{"name":"r","kind":"junit","path":"out/r.xml"}]`), script: "mkdir -p out; echo 'not xml' > out/r.xml\n", want: ReasonOutputInvalid},
		{name: "json that is not json", manifest: bashManifest("badjson", `"outputs":[{"name":"r","kind":"json","path":"out/r.json"}]`), script: "mkdir -p out; echo '{' > out/r.json\n", want: ReasonOutputInvalid},
		{name: "required input absent", manifest: bashManifest("needs-input", `"inputs":[{"name":"trace","kind":"file","required":true}],`+out), script: "true\n", want: ReasonInputMissing},
		{name: "input file not in the workspace", manifest: bashManifest("ghost-input", `"inputs":[{"name":"trace","kind":"file"}],`+out), script: "true\n", inputs: map[string]string{"trace": "traces/ghost.sip"}, want: ReasonInputMissing},
		{name: "timeout", manifest: bashManifest("slow", `"timeoutSeconds":1,`+out), script: "sleep 20\n", want: ReasonTimeout},
		{name: "write outside the scope", manifest: bashManifest("escape", out), script: "mkdir -p out; echo x > out/r.txt; echo y > ../../../outside.txt\n", want: ReasonPolicyDenied},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var hdr struct{ Name string }
			if err := json.Unmarshal([]byte(c.manifest), &hdr); err != nil {
				t.Fatal(err)
			}
			m, dir := makeTool(t, hdr.Name, c.manifest, map[string]string{"run.sh": c.script})
			s := startSession(t)
			install(t, s, m, dir)
			res, err := New(Options{AllowUnapproved: true}).Run(context.Background(), s, m, c.inputs)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.Outcome != OutcomeError || res.Reason != c.want || res.Suite.Status != common.TestStatusError {
				t.Fatalf("outcome %s reason %s (%s), want error / %s", res.Outcome, res.Reason, res.Detail, c.want)
			}
		})
	}

	t.Run("a verifier folder that is not in the workspace", func(t *testing.T) {
		m, _ := makeTool(t, "absent", bashManifest("absent", out), map[string]string{"run.sh": "true\n"})
		res, err := New(Options{AllowUnapproved: true}).Run(context.Background(), startSession(t), m, nil)
		if err != nil || res.Reason != ReasonToolMissing {
			t.Fatalf("Run = %+v, %v; want tool_missing", res, err)
		}
	})

	t.Run("undeclared inputs and invalid manifests are call errors", func(t *testing.T) {
		m, dir := makeTool(t, "strict", bashManifest("strict", out), map[string]string{"run.sh": "true\n"})
		s := startSession(t)
		install(t, s, m, dir)
		if _, err := New(Options{}).Run(context.Background(), s, m, map[string]string{"nope": "x"}); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("undeclared input err = %v, want ErrInvalid", err)
		}
		if _, err := New(Options{}).Run(context.Background(), s, Manifest{Name: "Bad Name"}, nil); !errors.Is(err, ports.ErrInvalid) {
			t.Errorf("invalid manifest err = %v, want ErrInvalid", err)
		}
		if _, err := New(Options{}).Run(context.Background(), s, m, map[string]string{}); err != nil {
			t.Errorf("empty inputs err = %v", err)
		}
	})

	t.Run("env input and output names reach the tool", func(t *testing.T) {
		m, dir := makeTool(t, "env-echo", bashManifest("env-echo", `"inputs":[{"name":"mode","kind":"env"}],"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`),
			map[string]string{"run.sh": "mkdir -p out && echo \"$VERIFIER_NAME $VERIFIER_INPUT_MODE $VERIFIER_OUTPUT_R\" > \"$VERIFIER_OUTPUT_R\"\n"})
		s := startSession(t)
		install(t, s, m, dir)
		res, err := New(Options{AllowUnapproved: true}).Run(context.Background(), s, m, map[string]string{"mode": "strict"})
		if err != nil || res.Outcome != OutcomePass {
			t.Fatalf("Run = %+v, %v", res, err)
		}
		if got := strings.TrimSpace(string(res.Evidence[0].Data)); got != "env-echo strict out/r.txt" {
			t.Errorf("tool saw %q", got)
		}
	})
}

func TestVerifiers_AC5_learnerSignal(t *testing.T) {
	m, dir := makeTool(t, "signal", bashManifest("signal", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`),
		map[string]string{"run.sh": "mkdir -p out && echo ok > out/r.txt\n"})
	s := startSession(t)
	install(t, s, m, dir)
	learner := &recordingLearner{}
	runner := New(Options{Registry: NewMemRegistry(), ProjectID: projectID, Learner: learner})
	for i := 0; i < 2; i++ {
		if _, err := runner.Run(context.Background(), s, m, nil); err != nil {
			t.Fatalf("Run %d: %v", i, err)
		}
	}
	us := learner.all()
	if len(us) != 2 {
		t.Fatalf("learner saw %d usages, want 2", len(us))
	}
	if us[0].Manifest.Name != "signal" || us[0].Outcome != OutcomeRisk || us[0].Reason != ReasonUnapproved || us[0].Approved || us[0].CompletedAt.IsZero() {
		t.Errorf("usage = %+v, want signal / risk / unapproved with a completion time", us[0])
	}

	var viaFunc int
	fn := LearnerFunc(func(context.Context, Usage) { viaFunc++ })
	if _, err := New(Options{AllowUnapproved: true, Learner: fn}).Run(context.Background(), s, m, nil); err != nil || viaFunc != 1 {
		t.Errorf("LearnerFunc calls = %d, err %v; want 1", viaFunc, err)
	}
}
