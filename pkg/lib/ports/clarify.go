package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Clarify asks people numbered questions and resumes the run when they answer.
type Clarify interface {
	// Request opens the questions. When MEMORY already answers every one the
	// request comes back answered with a nil error; otherwise it comes back open
	// together with ErrAwaiting.
	Request(ctx context.Context, run common.Run, stage common.StageID, questions []common.ClarificationQuestion) (common.ClarificationRequest, error)
	// Answer records the answer to question n. An unknown id returns ErrNotFound,
	// an unknown n returns ErrInvalid, and the last answer closes the request.
	Answer(ctx context.Context, id string, n int, text, actor string) (common.ClarificationRequest, error)
}
