package vault

import (
	"context"
	"sync"
)

// Fake is an in-memory ports.SecretResolver for tests of other packages.
// Refs map to values exactly as given ("store:jira", "env:TOKEN").
type Fake struct {
	mu      sync.Mutex
	secrets map[string]string
	calls   []string
}

// NewFake returns an empty Fake.
func NewFake() *Fake { return &Fake{secrets: map[string]string{}} }

// Set maps ref to value and returns f.
func (f *Fake) Set(ref, value string) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secrets[ref] = value
	return f
}

// Calls returns the refs Resolve has been asked for, never their values.
func (f *Fake) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

// Resolve implements ports.SecretResolver. Like the vault it registers the
// value with the redactor.
func (f *Fake) Resolve(_ context.Context, ref string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if ref == "" {
		return "", invalid("secret reference is required")
	}
	f.calls = append(f.calls, ref)
	v, ok := f.secrets[ref]
	if !ok {
		return "", notFound("secret " + ref)
	}
	registerSecret(v)
	return v, nil
}

// FakeGCPSM is an in-memory GCPSMClient.
type FakeGCPSM struct {
	mu      sync.Mutex
	secrets map[string]string
	calls   int
}

var _ GCPSMClient = (*FakeGCPSM)(nil)

// NewFakeGCPSM returns an empty FakeGCPSM.
func NewFakeGCPSM() *FakeGCPSM { return &FakeGCPSM{secrets: map[string]string{}} }

// Set stores value under resource.
func (f *FakeGCPSM) Set(resource, value string) *FakeGCPSM {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secrets[resource] = value
	return f
}

// Calls returns how many times Access ran.
func (f *FakeGCPSM) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Access implements GCPSMClient.
func (f *FakeGCPSM) Access(_ context.Context, resource string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	v, ok := f.secrets[resource]
	if !ok {
		return "", notFound("gcpsm secret")
	}
	return v, nil
}

// FakeKV is an in-memory KVClient.
type FakeKV struct {
	mu      sync.Mutex
	secrets map[[2]string]string
	calls   int
}

var _ KVClient = (*FakeKV)(nil)

// NewFakeKV returns an empty FakeKV.
func NewFakeKV() *FakeKV { return &FakeKV{secrets: map[[2]string]string{}} }

// Set stores value under path and key.
func (f *FakeKV) Set(path, key, value string) *FakeKV {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secrets[[2]string{path, key}] = value
	return f
}

// Calls returns how many times Read ran.
func (f *FakeKV) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

// Read implements KVClient.
func (f *FakeKV) Read(_ context.Context, path, key string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	v, ok := f.secrets[[2]string{path, key}]
	if !ok {
		return "", notFound("hashicorp vault key")
	}
	return v, nil
}
