package vault_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/vault"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

const projectID = "p-hos"

// rig is a vault over a MemoryStore, a fake clock and a captured debug log.
type rig struct {
	v     *vault.Vault
	store *vault.MemoryStore
	clock *clock.Fake
	logs  *bytes.Buffer
	key   []byte
	ctx   context.Context
}

func newKey(t testing.TB) []byte {
	t.Helper()
	raw, err := vault.GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	key, err := vault.ParseKey(raw)
	if err != nil {
		t.Fatalf("ParseKey: %v", err)
	}
	return key
}

func newRig(t testing.TB, mod ...func(*vault.Config)) *rig {
	t.Helper()
	redact.ResetSecrets()
	t.Cleanup(redact.ResetSecrets)
	clk := clock.NewFake(time.Date(2026, 10, 7, 9, 0, 0, 0, time.UTC))
	store := vault.NewMemoryStore(clk)
	logs := &bytes.Buffer{}
	key := newKey(t)
	cfg := vault.Config{
		Store:  store,
		Key:    key,
		Clock:  clk,
		Logger: zerolog.New(logs).Level(zerolog.DebugLevel),
		Getenv: func(k string) string { return map[string]string{"JIRA_TOKEN": "env-secret-value-one"}[k] },
	}
	for _, m := range mod {
		m(&cfg)
	}
	v, err := vault.New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return &rig{v: v, store: store, clock: clk, logs: logs, key: key, ctx: vault.WithProject(context.Background(), projectID)}
}
