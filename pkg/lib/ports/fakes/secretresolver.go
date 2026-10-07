package fakes

import (
	"context"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// SecretResolver resolves references from a map. Resolved values are collected
// so a test can assert they were handed to the redactor; the call record holds
// the reference only, never the value.
type SecretResolver struct {
	base
	secrets  map[string]string
	revealed map[string]bool
}

var _ ports.SecretResolver = (*SecretResolver)(nil)

// NewSecretResolver returns a resolver with no secrets.
func NewSecretResolver() *SecretResolver {
	return &SecretResolver{secrets: map[string]string{}, revealed: map[string]bool{}}
}

// Set maps ref to value.
func (f *SecretResolver) Set(ref, value string) *SecretResolver {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secrets[ref] = value
	return f
}

// Revealed returns the distinct values Resolve has returned, sorted, for
// registration with a redactor.
func (f *SecretResolver) Revealed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.revealed))
	for v := range f.revealed {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// Resolve implements ports.SecretResolver.
func (f *SecretResolver) Resolve(_ context.Context, ref string) (string, error) {
	unlock, err := f.begin("Resolve", ref)
	if err != nil {
		return "", err
	}
	defer unlock()
	if ref == "" {
		return "", fmt.Errorf("%w: secret reference is required", ports.ErrInvalid)
	}
	v, ok := f.secrets[ref]
	if !ok {
		return "", fmt.Errorf("%w: secret %s", ports.ErrNotFound, ref)
	}
	f.revealed[v] = true
	return v, nil
}
