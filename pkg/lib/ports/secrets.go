package ports

import "context"

// SecretResolver turns a secret reference (store:<name>, env:<VAR>,
// gcpsm:<resource>, vault:<path>) into its value at call time. The value is
// registered with the log redactor and is never cached beyond the request.
type SecretResolver interface {
	// Resolve returns the secret. An unknown reference returns ErrNotFound.
	Resolve(ctx context.Context, ref string) (string, error)
}
