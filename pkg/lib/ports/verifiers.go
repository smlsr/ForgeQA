package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Verifiers runs project-authored custom verifiers.
type Verifiers interface {
	// Load reads the verifier manifest at path. A missing manifest returns ErrNotFound.
	Load(ctx context.Context, path string) (common.VerifierManifest, error)
	// Run executes the verifier in session with inputs and returns its results.
	// A manifest without a name returns ErrInvalid.
	Run(ctx context.Context, session Session, manifest common.VerifierManifest, inputs map[string]string) (common.SuiteResult, error)
}
