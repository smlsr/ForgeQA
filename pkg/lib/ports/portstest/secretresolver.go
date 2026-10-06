package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// SecretResolverSuite runs the SecretResolver conformance cases.
func SecretResolverSuite(t T, newResolver func() ports.SecretResolver) {
	t.Helper()
	run(t, "unknown_reference_is_not_found", func(t T) {
		_, err := newResolver().Resolve(ctx(), "store:does-not-exist")
		wantErr(t, err, ports.ErrNotFound, "Resolve(unknown)")
	})
	run(t, "empty_reference_is_invalid", func(t T) {
		_, err := newResolver().Resolve(ctx(), "")
		if err == nil {
			t.Fatalf("Resolve(\"\") returned no error")
		}
	})
}
