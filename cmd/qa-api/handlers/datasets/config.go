package datasets

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/db"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// NewConfig builds the Config of a process from the ports it built at startup.
// With a database the stores are the qa_datasets, qa_custom_verifiers and
// qa_run_cases tables; with nil they are in memory, for a dev run. Verifier
// manifests are read through deps.Scm at ref. The caller sets Auditor,
// MaxRows and DefaultRows.
func NewConfig(deps ports.Deps, database *db.DB, ref string) Config {
	cfg := Config{ObjectStore: deps.ObjectStore}
	if database != nil {
		cfg.Catalog = NewGormCatalog(database)
		cfg.Verifiers = NewGormVerifierStore(database)
		cfg.Usage = NewGormUsage(database)
	} else {
		cfg.Catalog = NewMemCatalog()
		cfg.Verifiers = NewMemVerifierStore()
		cfg.Usage = NewMemUsage()
	}
	if scm := deps.Scm; scm != nil {
		cfg.Repo = func(context.Context, string) (ports.Scm, string, error) { return scm, ref, nil }
	}
	return cfg
}
