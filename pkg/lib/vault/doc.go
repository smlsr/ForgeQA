// Package vault is the one place a secret value lives and is read.
//
// A secret is named by a reference, never by its value:
//
//	store:<name>                            encrypted row of qa_secret_values (AES-256-GCM)
//	env:<VAR>                               process environment variable
//	gcpsm:projects/x/secrets/y/versions/z   Google Secret Manager
//	vault:<path#key>                        HashiCorp Vault KV v2
//
// *Vault implements ports.SecretResolver. Every value it resolves is passed to
// redact.RegisterSecret before it is returned, results are cached for five
// minutes, and Store, Delete and Rotate invalidate the cache. The master key
// comes from QA_VAULT_KEY_REF (itself an env:, gcpsm: or vault: reference);
// GenerateKey makes a new one. Values are written only through Store, listed
// only as names, and deleted only when no connector or notification refers to
// them.
//
// Tests use the in-memory MemoryStore, Fake, FakeGCPSM and FakeKV. How it
// works: docs/technical/platform/secret-vault.md.
package vault
