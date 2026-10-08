package connectors_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/connectors"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/fakes"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/log"
)

const projectHOS = "p-hos"

type env struct {
	store   *connectors.MemoryStore
	vault   *fakes.SecretResolver
	clock   *clock.Fake
	reg     *connectors.Registry
	tracker *connectors.MockTracker
	scm     *connectors.MockScm
	logs    *bytes.Buffer
	ctx     context.Context
}

func newEnv(t *testing.T, rows ...connectors.Row) *env {
	t.Helper()
	e := &env{
		store:   connectors.NewMemoryStore(rows...),
		vault:   fakes.NewSecretResolver(),
		clock:   clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC)),
		tracker: connectors.NewMockTracker(),
		scm:     connectors.NewMockScm(),
		logs:    &bytes.Buffer{},
	}
	e.reg = connectors.NewRegistry(e.store, e.vault, connectors.WithClock(e.clock))
	connectors.RegisterMocks(e.reg, e.tracker, e.scm)
	lg := log.New("qa-worker", "connectors", log.WithOutput(e.logs), log.WithLevel(zerolog.DebugLevel))
	e.ctx = log.WithCtx(context.Background(), lg)
	return e
}

func row(id, kind, ref string, cfg any) connectors.Row {
	b, err := json.Marshal(cfg)
	if err != nil {
		panic(err)
	}
	return connectors.Row{ID: id, ProjectID: projectHOS, Kind: kind, Name: id, SecretRef: ref, Config: b, Enabled: true}
}

func (e *env) logLines() string { return e.logs.String() }
