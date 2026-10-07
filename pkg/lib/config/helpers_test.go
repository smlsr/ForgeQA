package config_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/bus"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/config"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const project = "p-hos"

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

type rig struct {
	engine *config.Engine
	store  *config.MemoryStore
	bus    *bus.FakeBus
	clock  *clock.Fake
	scm    *fakes.Scm
	repo   *config.ScmRepo
	commit string
}

type rigOption func(*config.Options, *rig)

func newRig(t *testing.T, opts ...rigOption) *rig {
	t.Helper()
	r := &rig{
		store: config.NewMemoryStore(project), bus: bus.NewFakeBus("qa-api"),
		clock: clock.NewFake(time.Date(2026, 10, 7, 12, 0, 0, 0, time.UTC)), scm: fakes.NewScm(), commit: "c1",
	}
	r.repo = &config.ScmRepo{Resolve: func(context.Context, string) (config.Repo, error) {
		return config.Repo{Scm: r.scm, Ref: "main", Head: func(context.Context) (string, error) { return r.commit, nil }}, nil
	}}
	o := config.Options{Store: r.store, Repo: r.repo, Bus: r.bus, Clock: r.clock}
	for _, opt := range opts {
		opt(&o, r)
	}
	e, err := config.New(o)
	if err != nil {
		t.Fatal(err)
	}
	r.engine = e
	return r
}

func (r *rig) put(t *testing.T, kind config.Kind, body string) config.PutResult {
	t.Helper()
	res, err := r.engine.Put(context.Background(), project, kind, []byte(body), "user-1")
	if err != nil {
		t.Fatalf("Put %s %s: %v", kind, body, err)
	}
	r.clock.Advance(time.Second)
	return res
}

func value(t *testing.T, doc config.Doc, path ...string) any {
	t.Helper()
	var cur any = doc
	for _, p := range path {
		m, ok := cur.(map[string]any)
		if !ok {
			t.Fatalf("path %v: %v is not an object", path, cur)
		}
		cur = m[p]
	}
	return cur
}

func readExample(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot(t), "examples", ".forge", "qa", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var _ ports.Scm = (*fakes.Scm)(nil)
