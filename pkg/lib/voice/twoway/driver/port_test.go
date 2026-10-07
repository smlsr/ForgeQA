package driver

import (
	"context"
	"errors"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

func TestPort_AC6_runsARouteOfTheCatalog(t *testing.T) {
	e := newEnv(t, Config{})
	e.script(0)
	e.seed(t, "run-1", junitAllPass)
	p := NewPort(e.driver, NewCatalog(lowRoute()))
	res, err := p.Run(context.Background(), e.session, common.TwowayRunSpec{Route: "12345", WavKey: wavKey, TemplateKey: templateKey, Bucket: "disk", OutPrefix: "out", TimeoutSec: 90})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.TransactionID != testTID || len(res.Artifacts) != 4 || len(res.NativeResults) != 2 {
		t.Errorf("result = %+v", res)
	}
	if key := res.Artifacts["STATS"]; key != "out/run-1/"+testTID+"_stats.json" {
		t.Errorf("STATS key = %q", key)
	}
}

func TestPort_AC6_emptyAndUnknownRoutes(t *testing.T) {
	e := newEnv(t, Config{})
	p := NewPort(e.driver, NewCatalog(lowRoute()))
	if _, err := p.Run(context.Background(), e.session, common.TwowayRunSpec{WavKey: wavKey, TemplateKey: templateKey}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("empty route: err = %v, want ErrInvalid", err)
	}
	if _, err := p.Run(context.Background(), e.session, common.TwowayRunSpec{Route: "nope", WavKey: wavKey, TemplateKey: templateKey}); !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("unknown route: err = %v, want ErrNotFound", err)
	}
}

func TestNew_AC6_needsAnObjectStore(t *testing.T) {
	if _, err := New(Deps{}, Config{}); !errors.Is(err, ports.ErrInvalid) {
		t.Errorf("err = %v, want ErrInvalid", err)
	}
}
