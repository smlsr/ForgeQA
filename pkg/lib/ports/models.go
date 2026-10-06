package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Models is the model router. Callers name logical models; every call is
// ledgered and checked against the run budget. Prompt and completion bodies are
// never logged.
type Models interface {
	// Complete runs one completion. When req.JSONSchema is set the response JSON
	// is valid against it, or the call returns ErrInvalidJSON.
	Complete(ctx context.Context, req common.ModelRequest) (common.ModelResponse, error)
	// Embed returns one vector per text, all of the same dimension.
	Embed(ctx context.Context, logical string, texts []string) ([][]float32, error)
}
