package verifiers

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
)

func TestVerifiers_AC5_portConformance(t *testing.T) {
	portstest.VerifiersSuite(t, func() ports.Verifiers {
		return NewPort(New(Options{Registry: NewMemRegistry(), ProjectID: projectID}))
	})
}

func TestVerifiers_AC5_portLoadAndRun(t *testing.T) {
	_, dir := makeTool(t, "via-port", bashManifest("via-port", `"outputs":[{"name":"r","kind":"text","path":"out/r.txt"}]`),
		map[string]string{"run.sh": "mkdir -p out && echo ok > out/r.txt\n"})
	reg := NewMemRegistry()
	port := NewPort(New(Options{Registry: reg, ProjectID: projectID}))

	cm, err := port.Load(context.Background(), dir)
	if err != nil || cm.Name != "via-port" || cm.Approved || cm.Fingerprint == "" {
		t.Fatalf("Load = %+v, %v; want the registered form, unapproved", cm, err)
	}
	if _, err := reg.Get(context.Background(), projectID, "via-port"); err != nil {
		t.Errorf("Load did not register the verifier: %v", err)
	}

	s := startSession(t)
	m, _ := Load(dir)
	install(t, s, m, dir)

	suite, err := port.Run(context.Background(), s, cm, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if suite.Status != common.TestStatusError || suite.Tests[0].Attempts[len(suite.Tests[0].Attempts)-1].Error != string(ReasonUnapproved) {
		t.Fatalf("unapproved suite = %+v, want status error naming unapproved_verifier, never pass", suite)
	}

	if err := reg.Approve(context.Background(), projectID, "via-port", cm.Fingerprint); err != nil {
		t.Fatal(err)
	}
	if cm, err = port.Load(context.Background(), dir); err != nil || !cm.Approved {
		t.Fatalf("Load after approval = %+v, %v; want approved", cm, err)
	}
	if suite, err = port.Run(context.Background(), s, cm, nil); err != nil || suite.Status != common.TestStatusPass {
		t.Fatalf("approved suite = %+v, %v; want pass", suite, err)
	}

	if _, err := port.Load(context.Background(), dir+"-missing"); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("Load(missing) = %v, want ErrNotFound", err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := port.Load(cancelled, dir); !errors.Is(err, context.Canceled) {
		t.Errorf("Load with a cancelled context = %v", err)
	}
}
