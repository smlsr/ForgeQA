package portstest

import "bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"

// ConfigReaderSuite runs the ConfigReader conformance cases.
func ConfigReaderSuite(t T, newReader func() ports.ConfigReader) {
	t.Helper()
	run(t, "unknown_project_is_not_found", func(t T) {
		_, _, err := newReader().Effective(ctx(), "01NOSUCHPROJECT")
		wantErr(t, err, ports.ErrNotFound, "Effective(unknown)")
	})
	run(t, "empty_project_is_invalid", func(t T) {
		_, _, err := newReader().Effective(ctx(), "")
		wantErr(t, err, ports.ErrInvalid, "Effective(\"\")")
	})
}
