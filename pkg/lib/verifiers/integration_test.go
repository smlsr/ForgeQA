//go:build integration

package verifiers

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/sandbox"
)

// TestVerifiers_AC5_endToEnd walks the whole life of the fixture verifier
// through the ports.Verifiers adapter on a real (host) sandbox: load and
// register, run unapproved (RISK), approve, run again (pass), break the
// traces (fail), deny the network (error), and check the learner heard each
// run and nothing was left behind.
func TestVerifiers_AC5_endToEnd(t *testing.T) {
	need(t, "python3")
	before := sandboxDirs(t)
	ctx := sandbox.WithRun(context.Background(), sandbox.RunInfo{ProjectID: projectID, RunID: "01RUN", TicketRef: "HOS-42", Stage: common.StageS09})
	reg := NewMemRegistry()
	learner := &recordingLearner{}
	runner := New(Options{Registry: reg, Learner: learner, EgressAllow: []string{"registry.example.test"}})
	port := NewPort(runner)

	cm, err := port.Load(ctx, sipToolDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	m, err := Load(sipToolDir)
	if err != nil {
		t.Fatal(err)
	}
	s := startSession(t)
	install(t, s, m, sipToolDir)
	in := map[string]string{"expected": putTrace(t, s, "expected.sip"), "observed": putTrace(t, s, "observed-ok.sip")}

	suite, err := port.Run(ctx, s, cm, in)
	if err != nil || suite.Status != common.TestStatusError {
		t.Fatalf("unapproved run = %+v, %v; want error status (RISK upstream)", suite, err)
	}
	res, err := runner.Run(ctx, s, m, in)
	if err != nil || res.Outcome != OutcomeRisk || res.Reason != ReasonUnapproved {
		t.Fatalf("unapproved Runner.Run = %+v, %v", res, err)
	}

	if err := reg.Approve(ctx, projectID, m.Name, m.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if res, err = runner.Run(ctx, s, m, in); err != nil || res.Outcome != OutcomePass || len(res.Evidence) != 2 {
		t.Fatalf("approved run = %+v, %v; want pass with junit and json evidence", res, err)
	}

	in["observed"] = putTrace(t, s, "observed-bad.sip")
	if res, err = runner.Run(ctx, s, m, in); err != nil || res.Outcome != OutcomeFail {
		t.Fatalf("mismatching run = %+v, %v; want fail", res, err)
	}

	netTool, netDir := makeTool(t, "needs-net", bashManifest("needs-net", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}],"needs":{"network":["example.com"]}`),
		map[string]string{"run.sh": "mkdir -p out && echo ok > out/r.txt\n"})
	install(t, s, netTool, netDir)
	if res, err = runner.Run(ctx, s, netTool, nil); err != nil || res.Outcome != OutcomeError || res.Reason != ReasonNetworkDenied {
		t.Fatalf("network run = %+v, %v; want error / network_denied", res, err)
	}

	us := learner.all()
	if len(us) != 5 {
		t.Fatalf("learner heard %d runs, want 5", len(us))
	}
	for _, u := range us {
		if u.Run.ProjectID != projectID || u.Run.TicketRef != "HOS-42" {
			t.Errorf("usage %+v lost the run info", u)
		}
	}

	if err := s.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReadFile(ctx, "traces/expected.sip"); err == nil || !isClosed(err) {
		t.Errorf("session still open after Close: %v", err)
	}
	if after := sandboxDirs(t); after > before {
		t.Errorf("%d sandbox temp dirs left behind", after-before)
	}
}

func isClosed(err error) bool { return err == ports.ErrClosed }

func sandboxDirs(t *testing.T) int {
	t.Helper()
	ms, err := filepath.Glob(filepath.Join(os.TempDir(), "qa-sandbox-*"))
	if err != nil {
		t.Fatal(err)
	}
	return len(ms)
}
