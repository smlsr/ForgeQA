package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Policy answers whether a write, exec, network or delete operation may happen.
// It denies by default and fails closed.
type Policy interface {
	// Evaluate decides one operation. When evaluation itself fails it returns a
	// denying decision with reason policy_error together with the error.
	Evaluate(ctx context.Context, in common.PolicyInput) (common.PolicyDecision, error)
}
