package vault_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports/portstest"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/vault"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/redact"
)

func TestVault_AC1_StoreSealsTheValueAndResolveReturnsIt(t *testing.T) {
	r := newRig(t)
	entry, err := r.v.Store(r.ctx, projectID, "jira", "s3cr3t")
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if entry.Name != "jira" || entry.CreatedAt.IsZero() {
		t.Fatalf("entry = %+v, want name jira and a creation time", entry)
	}
	row, ok := r.store.Row(projectID, "jira")
	if !ok {
		t.Fatal("no row stored")
	}
	if bytes.Contains(row.Ciphertext, []byte("s3cr3t")) || string(row.Ciphertext) == "s3cr3t" {
		t.Fatalf("ciphertext holds the plaintext: %x", row.Ciphertext)
	}
	if len(row.Nonce) != 12 {
		t.Fatalf("nonce is %d bytes, want 12", len(row.Nonce))
	}
	if row.KeyVersion != 1 {
		t.Fatalf("key_version = %d, want 1", row.KeyVersion)
	}
	got, err := r.v.Resolve(r.ctx, "store:jira")
	if err != nil || got != "s3cr3t" {
		t.Fatalf("Resolve(store:jira) = %q, %v; want s3cr3t", got, err)
	}
}

func TestVault_AC1_RewritingAValueUsesAFreshNonce(t *testing.T) {
	r := newRig(t)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "same-value-twice"); err != nil {
		t.Fatalf("Store: %v", err)
	}
	first, _ := r.store.Row(projectID, "jira")
	if _, err := r.v.Store(r.ctx, projectID, "jira", "same-value-twice"); err != nil {
		t.Fatalf("Store: %v", err)
	}
	second, _ := r.store.Row(projectID, "jira")
	if bytes.Equal(first.Nonce, second.Nonce) || bytes.Equal(first.Ciphertext, second.Ciphertext) {
		t.Fatal("two writes of one value share a nonce or a ciphertext")
	}
}

func TestVault_AC1_ARowMovedToAnotherNameDoesNotOpen(t *testing.T) {
	r := newRig(t)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "bound-to-its-name"); err != nil {
		t.Fatal(err)
	}
	row, _ := r.store.Row(projectID, "jira")
	row.Name = "github"
	if _, err := r.store.Put(r.ctx, row); err != nil {
		t.Fatal(err)
	}
	if _, err := r.v.Resolve(r.ctx, "store:github"); !errors.Is(err, vault.ErrDecrypt) {
		t.Fatalf("Resolve of a moved row = %v, want ErrDecrypt", err)
	}
}

func TestVault_AC1_StoreValidatesNameAndValue(t *testing.T) {
	r := newRig(t)
	for _, tc := range []struct{ name, value string }{
		{"", "v"}, {"has space", "v"}, {"-leading", "v"}, {"ok", ""}, {strings.Repeat("a", 129), "v"}, {"ok", strings.Repeat("x", 64<<10+1)},
	} {
		_, err := r.v.Store(r.ctx, projectID, tc.name, tc.value)
		if !errors.Is(err, vault.ErrInvalid) {
			t.Errorf("Store(%q, %d bytes) = %v, want ErrInvalid", tc.name, len(tc.value), err)
		}
	}
	if _, err := r.v.Store(r.ctx, "", "ok", "v"); !errors.Is(err, vault.ErrInvalid) {
		t.Errorf("Store without a project = %v, want ErrInvalid", err)
	}
}

func TestVault_AC1_SecretsAreScopedToTheirProject(t *testing.T) {
	r := newRig(t)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "hos-only-secret"); err != nil {
		t.Fatal(err)
	}
	other := vault.WithProject(context.Background(), "p-loom")
	if _, err := r.v.Resolve(other, "store:jira"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Resolve in another project = %v, want ErrNotFound", err)
	}
	if _, err := r.v.Resolve(context.Background(), "store:jira"); !errors.Is(err, vault.ErrInvalid) {
		t.Fatalf("Resolve without a project = %v, want ErrInvalid", err)
	}
}

func TestVault_AC1_ProjectComesFromConfigWhenTheContextHasNone(t *testing.T) {
	r := newRig(t, func(c *vault.Config) { c.Project = func(context.Context) string { return projectID } })
	if _, err := r.v.Store(r.ctx, projectID, "jira", "via-config-project"); err != nil {
		t.Fatal(err)
	}
	got, err := r.v.Resolve(context.Background(), "store:jira")
	if err != nil || got != "via-config-project" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
}

func TestVault_AC2_NoLogLineHoldsTheValue(t *testing.T) {
	const value = "leak-canary-value-123"
	r := newRig(t, func(c *vault.Config) {
		c.GCPSM = vault.NewFakeGCPSM().Set("projects/p/secrets/s/versions/latest", value+"-gcp")
		c.KV = vault.NewFakeKV().Set("secret/forge-qa/jira", "token", value+"-kv")
		c.Getenv = func(string) string { return value + "-env" }
	})
	if _, err := r.v.Store(r.ctx, projectID, "jira", value); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{"store:jira", "store:jira", "env:ANY", "gcpsm:projects/p/secrets/s/versions/latest", "vault:secret/forge-qa/jira#token", "store:missing", "env:", "bogus:x"} {
		_, _ = r.v.Resolve(r.ctx, ref)
	}
	_ = r.v.Delete(r.ctx, projectID, "jira")
	if r.logs.Len() == 0 {
		t.Fatal("no log line was captured; the test would pass without checking anything")
	}
	redact.Test_NoLeak(t, r.logs, value, value+"-gcp", value+"-kv", value+"-env")
}

func TestVault_AC2_ErrorsNeverCarryTheReferenceBodyOrValue(t *testing.T) {
	r := newRig(t)
	_, err := r.v.Resolve(r.ctx, "store:no-such-secret")
	if err == nil {
		t.Fatal("want an error")
	}
	_, err2 := r.v.Resolve(r.ctx, "bogus:secret-looking-body")
	if err2 == nil || strings.Contains(err2.Error(), "secret-looking-body") {
		t.Fatalf("scheme error repeats the reference body: %v", err2)
	}
}

func TestVault_AC2_EveryResolvedValueIsRegisteredWithTheRedactor(t *testing.T) {
	const value = "registered-by-resolve-9"
	r := newRig(t, func(c *vault.Config) { c.Getenv = func(string) string { return value } })
	if got := redact.String("x " + value); got != "x "+value {
		t.Fatalf("value masked before it was resolved: %q", got)
	}
	if _, err := r.v.Resolve(r.ctx, "env:ANY"); err != nil {
		t.Fatal(err)
	}
	if got := redact.String("x " + value); strings.Contains(got, value) {
		t.Fatalf("resolved value is not masked: %q", got)
	}
	if _, err := r.v.Store(r.ctx, projectID, "later", "registered-by-store-7"); err != nil {
		t.Fatal(err)
	}
	if got := redact.String("registered-by-store-7"); strings.Contains(got, "registered-by-store-7") {
		t.Fatalf("stored value is not masked: %q", got)
	}
}

func TestVault_AC3_DeleteIsRefusedWhileAConnectorUsesTheSecret(t *testing.T) {
	r := newRig(t)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "guarded-value"); err != nil {
		t.Fatal(err)
	}
	r.store.AddReferrer(projectID, "jira", vault.Referrer{Kind: "connector", Name: "jira-prod"})
	err := r.v.Delete(r.ctx, projectID, "jira")
	var inUse *vault.InUseError
	if !errors.As(err, &inUse) || !errors.Is(err, vault.ErrInUse) {
		t.Fatalf("Delete = %v, want *InUseError", err)
	}
	if !strings.Contains(err.Error(), "connector jira-prod") {
		t.Fatalf("message %q does not name the connector", err)
	}
	if _, err := r.v.Resolve(r.ctx, "store:jira"); err != nil {
		t.Fatalf("secret was removed by a refused delete: %v", err)
	}
	r.store.ClearReferrers(projectID, "jira")
	if err := r.v.Delete(r.ctx, projectID, "jira"); err != nil {
		t.Fatalf("Delete after the connector is gone = %v", err)
	}
	if err := r.v.Delete(r.ctx, projectID, "jira"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("second Delete = %v, want ErrNotFound", err)
	}
}

func TestVault_AC4_RotateReEncryptsEverySecretUnderTheNewKey(t *testing.T) {
	r := newRig(t)
	want := map[string]string{"jira": "jira-value-1", "github": "github-value-2", "slack": "slack-value-3"}
	for name, val := range want {
		if _, err := r.v.Store(r.ctx, projectID, name, val); err != nil {
			t.Fatal(err)
		}
	}
	before, _ := r.store.Row(projectID, "jira")
	newKey := newKey(t)
	rows, version, err := r.v.Rotate(r.ctx, newKey)
	if err != nil || rows != 3 || version != 2 {
		t.Fatalf("Rotate = %d rows, version %d, %v; want 3, 2, nil", rows, version, err)
	}
	for name, val := range want {
		got, err := r.v.Resolve(r.ctx, "store:"+name)
		if err != nil || got != val {
			t.Fatalf("Resolve(%s) after rotate = %q, %v; want %q", name, got, err, val)
		}
		row, _ := r.store.Row(projectID, name)
		if row.KeyVersion != 2 {
			t.Fatalf("%s key_version = %d, want 2", name, row.KeyVersion)
		}
	}
	after, _ := r.store.Row(projectID, "jira")
	if bytes.Equal(before.Ciphertext, after.Ciphertext) {
		t.Fatal("ciphertext did not change")
	}

	old, err := vault.New(vault.Config{Store: r.store, Key: r.key, Clock: r.clock})
	if err != nil {
		t.Fatal(err)
	}
	for name := range want {
		if _, err := old.Resolve(r.ctx, "store:"+name); !errors.Is(err, vault.ErrDecrypt) {
			t.Fatalf("old key resolves %s: %v, want ErrDecrypt", name, err)
		}
	}
	fresh, err := vault.New(vault.Config{Store: r.store, Key: newKey, KeyVersion: 2, Clock: r.clock})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := fresh.Resolve(r.ctx, "store:slack"); err != nil || got != "slack-value-3" {
		t.Fatalf("new key from a fresh vault = %q, %v", got, err)
	}
	if _, err := r.v.Store(r.ctx, projectID, "later", "written-after-rotate"); err != nil {
		t.Fatal(err)
	}
	if row, _ := r.store.Row(projectID, "later"); row.KeyVersion != 2 {
		t.Fatalf("row written after rotate has key_version %d, want 2", row.KeyVersion)
	}
}

func TestVault_AC4_RotateIsAllOrNothing(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"a", "b"} {
		if _, err := r.v.Store(r.ctx, projectID, name, "value-of-"+name); err != nil {
			t.Fatal(err)
		}
	}
	row, _ := r.store.Row(projectID, "b")
	row.Ciphertext[0] ^= 0xff
	if _, err := r.store.Put(r.ctx, row); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.v.Rotate(r.ctx, newKey(t)); !errors.Is(err, vault.ErrDecrypt) {
		t.Fatalf("Rotate over a corrupt row = %v, want ErrDecrypt", err)
	}
	if got, err := r.v.Resolve(r.ctx, "store:a"); err != nil || got != "value-of-a" {
		t.Fatalf("a changed although the rotation failed: %q, %v", got, err)
	}
	if row, _ := r.store.Row(projectID, "a"); row.KeyVersion != 1 {
		t.Fatalf("key_version moved to %d on a failed rotation", row.KeyVersion)
	}
	if _, _, err := r.v.Rotate(r.ctx, []byte("short")); !errors.Is(err, vault.ErrInvalid) {
		t.Fatalf("Rotate with a short key = %v, want ErrInvalid", err)
	}
}

func TestVault_AC5_EnvReferenceReadsTheEnvironment(t *testing.T) {
	r := newRig(t)
	got, err := r.v.Resolve(r.ctx, "env:JIRA_TOKEN")
	if err != nil || got != "env-secret-value-one" {
		t.Fatalf("Resolve(env:JIRA_TOKEN) = %q, %v", got, err)
	}
	if _, err := r.v.Resolve(r.ctx, "env:UNSET_VAR"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Resolve(env:UNSET_VAR) = %v, want ErrNotFound", err)
	}
}

func TestVault_AC5_GCPSMAndVaultReferencesUseTheirClients(t *testing.T) {
	gcp := vault.NewFakeGCPSM().Set("projects/p/secrets/s/versions/latest", "gcp-secret-value")
	kv := vault.NewFakeKV().Set("secret/forge-qa/jira", "token", "kv-secret-value")
	r := newRig(t, func(c *vault.Config) { c.GCPSM, c.KV = gcp, kv })
	if got, err := r.v.Resolve(r.ctx, "gcpsm:projects/p/secrets/s/versions/latest"); err != nil || got != "gcp-secret-value" {
		t.Fatalf("gcpsm = %q, %v", got, err)
	}
	if got, err := r.v.Resolve(r.ctx, "vault:secret/forge-qa/jira#token"); err != nil || got != "kv-secret-value" {
		t.Fatalf("vault = %q, %v", got, err)
	}
	if _, err := r.v.Resolve(r.ctx, "gcpsm:projects/p/secrets/missing/versions/1"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing gcpsm = %v, want ErrNotFound", err)
	}
	if _, err := r.v.Resolve(r.ctx, "vault:secret/forge-qa/jira#nokey"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("missing kv key = %v, want ErrNotFound", err)
	}
	for _, bad := range []string{"vault:secret/forge-qa/jira", "vault:#key", "vault:path#"} {
		if _, err := r.v.Resolve(r.ctx, bad); !errors.Is(err, vault.ErrInvalid) {
			t.Fatalf("Resolve(%q) = %v, want ErrInvalid", bad, err)
		}
	}
}

func TestVault_AC5_UnconfiguredBackendsAreInvalidNotPanics(t *testing.T) {
	r := newRig(t)
	for _, ref := range []string{"gcpsm:projects/p/secrets/s/versions/1", "vault:a/b#c", "nope:x", "nocolon", "store:"} {
		if _, err := r.v.Resolve(r.ctx, ref); !errors.Is(err, vault.ErrInvalid) {
			t.Errorf("Resolve(%q) = %v, want ErrInvalid", ref, err)
		}
	}
	if _, err := r.v.Resolve(r.ctx, ""); !errors.Is(err, vault.ErrInvalid) {
		t.Errorf("Resolve(\"\") = %v, want ErrInvalid", err)
	}
}

func TestVault_AC5_ResolvedValuesAreCachedForFiveMinutes(t *testing.T) {
	gcp := vault.NewFakeGCPSM().Set("projects/p/secrets/s/versions/latest", "cached-gcp-value")
	r := newRig(t, func(c *vault.Config) { c.GCPSM = gcp })
	const ref = "gcpsm:projects/p/secrets/s/versions/latest"
	for range 3 {
		if _, err := r.v.Resolve(r.ctx, ref); err != nil {
			t.Fatal(err)
		}
	}
	if gcp.Calls() != 1 {
		t.Fatalf("backend called %d times within the TTL, want 1", gcp.Calls())
	}
	r.clock.Advance(4*time.Minute + 59*time.Second)
	_, _ = r.v.Resolve(r.ctx, ref)
	if gcp.Calls() != 1 {
		t.Fatalf("backend called again before 5 minutes: %d", gcp.Calls())
	}
	r.clock.Advance(2 * time.Second)
	_, _ = r.v.Resolve(r.ctx, ref)
	if gcp.Calls() != 2 {
		t.Fatalf("backend calls after expiry = %d, want 2", gcp.Calls())
	}
}

func TestVault_AC5_CacheCanBeTurnedOff(t *testing.T) {
	gcp := vault.NewFakeGCPSM().Set("projects/p/secrets/s/versions/latest", "uncached-value")
	r := newRig(t, func(c *vault.Config) { c.GCPSM = gcp; c.CacheTTL = -1 })
	for range 2 {
		_, _ = r.v.Resolve(r.ctx, "gcpsm:projects/p/secrets/s/versions/latest")
	}
	if gcp.Calls() != 2 {
		t.Fatalf("backend calls = %d, want 2 with the cache off", gcp.Calls())
	}
}

func TestVault_AC5_WriteAndDeleteInvalidateTheCache(t *testing.T) {
	r := newRig(t)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "first-version-value"); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.v.Resolve(r.ctx, "store:jira"); got != "first-version-value" {
		t.Fatalf("got %q", got)
	}
	if _, err := r.v.Store(r.ctx, projectID, "jira", "second-version-value"); err != nil {
		t.Fatal(err)
	}
	if got, err := r.v.Resolve(r.ctx, "store:jira"); err != nil || got != "second-version-value" {
		t.Fatalf("after overwrite Resolve = %q, %v; the cache served the old value", got, err)
	}
	if err := r.v.Delete(r.ctx, projectID, "jira"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.v.Resolve(r.ctx, "store:jira"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("after delete Resolve = %v, want ErrNotFound; the cache served a deleted value", err)
	}
}

func TestVault_AC5_InvalidateDropsTheCachedValue(t *testing.T) {
	r := newRig(t)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "cached-then-rotated"); err != nil {
		t.Fatal(err)
	}
	_, _ = r.v.Resolve(r.ctx, "store:jira")
	row, _ := r.store.Row(projectID, "jira")
	row.Ciphertext[0] ^= 0xff
	_, _ = r.store.Put(r.ctx, row)
	if got, err := r.v.Resolve(r.ctx, "store:jira"); err != nil || got != "cached-then-rotated" {
		t.Fatalf("expected the cached value, got %q, %v", got, err)
	}
	r.v.Invalidate(projectID, "jira")
	if _, err := r.v.Resolve(r.ctx, "store:jira"); !errors.Is(err, vault.ErrDecrypt) {
		t.Fatalf("after Invalidate Resolve = %v, want ErrDecrypt", err)
	}
}

func TestVault_AC5_ListShowsNamesAndTimesOnly(t *testing.T) {
	r := newRig(t)
	for _, n := range []string{"zeta", "alpha"} {
		if _, err := r.v.Store(r.ctx, projectID, n, "listed-value-"+n); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.v.Store(r.ctx, "p-loom", "other", "other-project-value"); err != nil {
		t.Fatal(err)
	}
	items, err := r.v.List(r.ctx, projectID)
	if err != nil || len(items) != 2 || items[0].Name != "alpha" || items[1].Name != "zeta" || items[0].CreatedAt.IsZero() {
		t.Fatalf("List = %+v, %v", items, err)
	}
	empty, err := r.v.List(r.ctx, "p-none")
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("List of an empty project = %#v, %v", empty, err)
	}
}

func TestVault_AC5_WithoutAMasterKeyOnlyExternalRefsWork(t *testing.T) {
	r := newRig(t, func(c *vault.Config) { c.Key = nil })
	if _, err := r.v.Store(r.ctx, projectID, "jira", "no-key-value"); !errors.Is(err, vault.ErrNoKey) {
		t.Fatalf("Store without a key = %v, want ErrNoKey", err)
	}
	if _, err := r.v.Resolve(r.ctx, "store:jira"); !errors.Is(err, vault.ErrNoKey) {
		t.Fatalf("Resolve store without a key = %v, want ErrNoKey", err)
	}
	if got, err := r.v.Resolve(r.ctx, "env:JIRA_TOKEN"); err != nil || got == "" {
		t.Fatalf("env ref without a key = %q, %v", got, err)
	}
	if err := r.v.Check(r.ctx); !errors.Is(err, vault.ErrNoKey) {
		t.Fatalf("Check without a key = %v, want ErrNoKey", err)
	}
}

func TestVault_AC5_NewFromEnvLoadsTheMasterKeyFromItsReference(t *testing.T) {
	keyB64, _ := vault.GenerateKey()
	store := vault.NewMemoryStore(nil)
	ctx := vault.WithProject(context.Background(), projectID)

	t.Run("default env reference", func(t *testing.T) {
		env := map[string]string{"QA_VAULT_MASTER_KEY": keyB64}
		v, err := vault.NewFromEnv(ctx, vault.Config{Store: store, Getenv: func(k string) string { return env[k] }})
		if err != nil {
			t.Fatalf("NewFromEnv: %v", err)
		}
		if _, err := v.Store(ctx, projectID, "jira", "env-keyed-value"); err != nil {
			t.Fatalf("Store: %v", err)
		}
		if err := v.Check(ctx); err != nil {
			t.Fatalf("Check: %v", err)
		}
	})
	t.Run("gcpsm reference and key version", func(t *testing.T) {
		env := map[string]string{"QA_VAULT_KEY_REF": "gcpsm:projects/p/secrets/vault-key/versions/latest", "QA_VAULT_KEY_VERSION": "4"}
		gcp := vault.NewFakeGCPSM().Set("projects/p/secrets/vault-key/versions/latest", keyB64)
		v, err := vault.NewFromEnv(ctx, vault.Config{Store: store, GCPSM: gcp, Getenv: func(k string) string { return env[k] }})
		if err != nil {
			t.Fatalf("NewFromEnv: %v", err)
		}
		if v.KeyVersion() != 4 {
			t.Fatalf("KeyVersion = %d, want 4", v.KeyVersion())
		}
		if got, err := v.Resolve(ctx, "store:jira"); err != nil || got != "env-keyed-value" {
			t.Fatalf("a vault keyed through gcpsm reads %q, %v", got, err)
		}
	})
	t.Run("bad references", func(t *testing.T) {
		for name, env := range map[string]map[string]string{
			"missing key":       {},
			"store reference":   {"QA_VAULT_KEY_REF": "store:key"},
			"not base64":        {"QA_VAULT_MASTER_KEY": "%%%"},
			"short key":         {"QA_VAULT_MASTER_KEY": base64.StdEncoding.EncodeToString([]byte("short"))},
			"bad key version":   {"QA_VAULT_MASTER_KEY": keyB64, "QA_VAULT_KEY_VERSION": "zero"},
			"unreachable gcpsm": {"QA_VAULT_KEY_REF": "gcpsm:projects/p/secrets/x/versions/1"},
		} {
			if _, err := vault.NewFromEnv(ctx, vault.Config{Getenv: func(k string) string { return env[k] }}); err == nil {
				t.Errorf("%s: NewFromEnv succeeded", name)
			}
		}
		if _, err := vault.NewFromEnv(ctx, vault.Config{}); err == nil {
			t.Error("NewFromEnv without Getenv succeeded")
		}
	})
	t.Run("a master key never appears in an error", func(t *testing.T) {
		_, err := vault.ParseKey("not-the-key-but-a-secret-looking-string")
		if err == nil || strings.Contains(err.Error(), "secret-looking") {
			t.Fatalf("ParseKey error = %v", err)
		}
	})
}

func TestVault_AC5_CheckOpensTheCanaryAndPingsTheStore(t *testing.T) {
	r := newRig(t)
	if err := r.v.Check(r.ctx); err != nil {
		t.Fatalf("Check = %v", err)
	}
	if _, _, err := r.v.Rotate(r.ctx, newKey(t)); err != nil {
		t.Fatal(err)
	}
	if err := r.v.Check(r.ctx); err != nil {
		t.Fatalf("Check after rotate = %v", err)
	}
	down := newRig(t, func(c *vault.Config) { c.Store = pingFail{c.Store} })
	if err := down.v.Check(down.ctx); err == nil {
		t.Fatal("Check passed with an unreachable store")
	}
}

type pingFail struct{ vault.Store }

func (pingFail) Ping(context.Context) error {
	return errors.New("connection refused to 10.0.0.1 password=hunter2")
}

func TestVault_AC5_CheckErrorDoesNotRepeatTheStoreError(t *testing.T) {
	r := newRig(t, func(c *vault.Config) { c.Store = pingFail{c.Store} })
	err := r.v.Check(r.ctx)
	if err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("Check = %v", err)
	}
}

func TestVault_AC5_VaultMeetsTheSecretResolverConformanceSuite(t *testing.T) {
	portstest.SecretResolverSuite(t, func() ports.SecretResolver {
		r := newRig(t, func(c *vault.Config) { c.Project = func(context.Context) string { return projectID } })
		return r.v
	})
}

func TestVault_AC5_FakeResolverBehavesLikeTheVault(t *testing.T) {
	redact.ResetSecrets()
	t.Cleanup(redact.ResetSecrets)
	f := vault.NewFake().Set("store:jira", "fake-resolver-value")
	got, err := f.Resolve(context.Background(), "store:jira")
	if err != nil || got != "fake-resolver-value" {
		t.Fatalf("Resolve = %q, %v", got, err)
	}
	if strings.Contains(redact.String(got), "fake-resolver-value") {
		t.Fatal("Fake did not register the value with the redactor")
	}
	if _, err := f.Resolve(context.Background(), "store:none"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("unknown = %v", err)
	}
	if _, err := f.Resolve(context.Background(), ""); !errors.Is(err, ports.ErrInvalid) {
		t.Fatalf("empty = %v", err)
	}
	if calls := f.Calls(); len(calls) != 2 || calls[0] != "store:jira" {
		t.Fatalf("Calls = %v", calls)
	}
}

func TestVault_AC5_KeyHelpers(t *testing.T) {
	a, err := vault.GenerateKey()
	b, _ := vault.GenerateKey()
	if err != nil || a == b {
		t.Fatalf("GenerateKey gave %q and %q, %v", a, b, err)
	}
	key, err := vault.ParseKey(" " + a + "\n")
	if err != nil || len(key) != vault.KeySize {
		t.Fatalf("ParseKey = %d bytes, %v", len(key), err)
	}
	raw := strings.TrimRight(a, "=")
	if _, err := vault.ParseKey(raw); err != nil {
		t.Fatalf("ParseKey without padding: %v", err)
	}
	if err := vault.ValidateName("jira.prod_1-a"); err != nil {
		t.Fatalf("ValidateName: %v", err)
	}
	if _, err := vault.New(vault.Config{Key: []byte("short")}); err == nil {
		t.Fatal("New accepted a short key")
	}
}

// gateStore pauses Get after it has read the row, so a test can run Store or
// Delete while a Resolve already holds the old sealed value.
type gateStore struct {
	*vault.MemoryStore
	gated   atomic.Bool
	read    chan struct{}
	release chan struct{}
}

func (g *gateStore) Get(ctx context.Context, project, name string) (vault.Row, error) {
	row, err := g.MemoryStore.Get(ctx, project, name)
	if g.gated.CompareAndSwap(true, false) {
		g.read <- struct{}{}
		<-g.release
	}
	return row, err
}

// resolveInFlight starts Resolve and returns once it holds the row Get read.
func resolveInFlight(r *rig, g *gateStore) <-chan error {
	g.gated.Store(true)
	done := make(chan error, 1)
	go func() {
		_, err := r.v.Resolve(r.ctx, "store:jira")
		done <- err
	}()
	<-g.read
	return done
}

func TestVault_AC5_InFlightResolveDoesNotRepopulateTheCacheAfterOverwrite(t *testing.T) {
	var g *gateStore
	r := newRig(t, func(c *vault.Config) {
		g = &gateStore{MemoryStore: c.Store.(*vault.MemoryStore), read: make(chan struct{}), release: make(chan struct{})}
		c.Store = g
	})
	if _, err := r.v.Store(r.ctx, projectID, "jira", "old-value-before-overwrite"); err != nil {
		t.Fatal(err)
	}
	done := resolveInFlight(r, g)
	if _, err := r.v.Store(r.ctx, projectID, "jira", "new-value-after-overwrite"); err != nil {
		t.Fatal(err)
	}
	g.release <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := r.v.Resolve(r.ctx, "store:jira"); err != nil || got != "new-value-after-overwrite" {
		t.Fatalf("Resolve after overwrite = %q, %v; an in-flight resolve cached the old value", got, err)
	}
}

func TestVault_AC5_InFlightResolveDoesNotRepopulateTheCacheAfterDelete(t *testing.T) {
	var g *gateStore
	r := newRig(t, func(c *vault.Config) {
		g = &gateStore{MemoryStore: c.Store.(*vault.MemoryStore), read: make(chan struct{}), release: make(chan struct{})}
		c.Store = g
	})
	if _, err := r.v.Store(r.ctx, projectID, "jira", "value-that-gets-deleted"); err != nil {
		t.Fatal(err)
	}
	done := resolveInFlight(r, g)
	if err := r.v.Delete(r.ctx, projectID, "jira"); err != nil {
		t.Fatal(err)
	}
	g.release <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got, err := r.v.Resolve(r.ctx, "store:jira"); !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("Resolve after delete = %q, %v; an in-flight resolve cached the deleted value", got, err)
	}
}
