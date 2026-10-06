package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Harness drives a coding agent (opencode, cursor, claude-code, forge) inside a
// sandbox session to author tests.
type Harness interface {
	// Run executes task in session and returns the contents of the RESULT.json the
	// agent wrote.
	Run(ctx context.Context, session Session, task common.HarnessTask) (common.HarnessResult, error)
}
