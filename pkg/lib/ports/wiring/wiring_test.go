package wiring_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/wiring"
)

type warning struct {
	event  string
	fields map[string]string
}

func env(kv ...string) func(string) string {
	m := map[string]string{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return func(k string) string { return m[k] }
}

func collect(w *[]warning) wiring.Warn {
	return func(event string, fields map[string]string) { *w = append(*w, warning{event, fields}) }
}

func TestWire_AC4_devFallsBackToFake(t *testing.T) {
	var warns []warning
	deps, err := wiring.Build(context.Background(), wiring.Options{
		Registry: ports.NewRegistry(), Getenv: env("QA_ENV", "dev"),
		Required: []ports.Kind{ports.KindTracker}, Warn: collect(&warns),
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if _, ok := deps.Tracker.(*fakes.Tracker); !ok {
		t.Fatalf("Deps.Tracker = %T, want *fakes.Tracker", deps.Tracker)
	}
	if got := deps.Missing(); len(got) != 0 {
		t.Errorf("dev left ports nil: %v", got)
	}
	var named bool
	for _, w := range warns {
		if w.event == "port_using_fake" && w.fields["port"] == "tracker" {
			named = true
		}
	}
	if !named {
		t.Errorf("no port_using_fake warning names tracker: %+v", warns)
	}
	if len(warns) != len(ports.Kinds()) {
		t.Errorf("got %d warnings, want one per port (%d)", len(warns), len(ports.Kinds()))
	}
}

func TestWire_AC4_prodWithoutImplementationFails(t *testing.T) {
	for _, qaEnv := range []string{"prod", "staging", ""} {
		var warns []warning
		_, err := wiring.Build(context.Background(), wiring.Options{
			Registry: ports.NewRegistry(), Getenv: env("QA_ENV", qaEnv),
			Required: []ports.Kind{ports.KindTracker}, Warn: collect(&warns),
		})
		if err == nil || !strings.Contains(err.Error(), "tracker") {
			t.Errorf("QA_ENV=%q: err = %v, want a startup error naming tracker", qaEnv, err)
		}
		if len(warns) != 0 {
			t.Errorf("QA_ENV=%q: fakes were used: %+v", qaEnv, warns)
		}
	}
}

func TestWire_AC4_prodLeavesOptionalPortsNil(t *testing.T) {
	deps, err := wiring.Build(context.Background(), wiring.Options{
		Registry: ports.NewRegistry(), Getenv: env("QA_ENV", "prod"),
	})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if deps.Tracker != nil || len(deps.Missing()) != len(ports.Kinds()) {
		t.Errorf("optional ports were filled: missing %d of %d", len(deps.Missing()), len(ports.Kinds()))
	}
}

func TestWire_AC4_registeredImplementationBeatsTheFake(t *testing.T) {
	reg := ports.NewRegistry()
	real := fakes.NewTracker()
	reg.Register(ports.KindTracker, "jira_cloud", func(context.Context, func(string) string) (any, error) { return real, nil })
	var warns []warning
	deps, err := wiring.Build(context.Background(), wiring.Options{Registry: reg, Getenv: env("QA_ENV", "dev"), Warn: collect(&warns)})
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if deps.Tracker != ports.Tracker(real) {
		t.Errorf("Deps.Tracker is not the registered implementation")
	}
	for _, w := range warns {
		if w.fields["port"] == "tracker" {
			t.Errorf("tracker has a registered implementation but logged %s", w.event)
		}
	}
}

func TestWire_AC4_selectionByEnvironment(t *testing.T) {
	reg := ports.NewRegistry()
	a, b := fakes.NewTracker(), fakes.NewTracker()
	reg.Register(ports.KindTracker, "a", func(context.Context, func(string) string) (any, error) { return a, nil })
	reg.Register(ports.KindTracker, "b", func(context.Context, func(string) string) (any, error) { return b, nil })

	if _, err := wiring.Build(context.Background(), wiring.Options{Registry: reg, Getenv: env("QA_ENV", "prod")}); err == nil || !strings.Contains(err.Error(), "QA_PORT_TRACKER") {
		t.Errorf("two implementations and no choice: err = %v, want a message naming QA_PORT_TRACKER", err)
	}
	deps, err := wiring.Build(context.Background(), wiring.Options{Registry: reg, Getenv: env("QA_ENV", "prod", "QA_PORT_TRACKER", "b")})
	if err != nil || deps.Tracker != ports.Tracker(b) {
		t.Errorf("QA_PORT_TRACKER=b: tracker %v err %v", deps.Tracker, err)
	}
	if _, err := wiring.Build(context.Background(), wiring.Options{Registry: reg, Getenv: env("QA_ENV", "prod", "QA_PORT_TRACKER", "zzz")}); err == nil {
		t.Errorf("an unregistered selection did not fail")
	}
}

func TestWire_AC4_fakeNeedsDev(t *testing.T) {
	deps, err := wiring.Build(context.Background(), wiring.Options{Registry: ports.NewRegistry(), Getenv: env("QA_ENV", "dev", "QA_PORT_TRACKER", "fake")})
	if err != nil || deps.Tracker == nil {
		t.Fatalf("dev with QA_PORT_TRACKER=fake: err %v", err)
	}
	_, err = wiring.Build(context.Background(), wiring.Options{Registry: ports.NewRegistry(), Getenv: env("QA_ENV", "prod", "QA_PORT_TRACKER", "fake")})
	if err == nil {
		t.Error("QA_PORT_TRACKER=fake outside dev did not fail")
	}
}

func TestWire_AC4_constructorErrorsAreReportedTogether(t *testing.T) {
	reg := ports.NewRegistry()
	boom := errors.New("vault unreachable")
	reg.Register(ports.KindTracker, "jira_cloud", func(context.Context, func(string) string) (any, error) { return nil, boom })
	reg.Register(ports.KindScm, "bitbucket", func(context.Context, func(string) string) (any, error) { return fakes.NewTracker(), nil })
	_, err := wiring.Build(context.Background(), wiring.Options{Registry: reg, Getenv: env("QA_ENV", "dev")})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want it to wrap the constructor error", err)
	}
	if !strings.Contains(err.Error(), "scm") {
		t.Errorf("err = %v, want the wrong-type scm implementation reported too", err)
	}
}

func TestWire_AC4_everyKindHasAFake(t *testing.T) {
	deps, err := wiring.Build(context.Background(), wiring.Options{Registry: ports.NewRegistry(), Getenv: env("QA_ENV", "dev")})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range ports.Kinds() {
		if deps.Get(k) == nil {
			t.Errorf("no fake for port %s", k)
		}
	}
}
