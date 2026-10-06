package sandbox

import (
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	// ErrTimeout means a command ran past the session timeout and was killed.
	// The session is finished: the command's result carries exit code -1.
	ErrTimeout = errors.New("sandbox: command timed out")
	// ErrHostModeInProd means the host sandbox was asked to start while QA_ENV
	// is prod. Host mode has no isolation and is for development only.
	ErrHostModeInProd = errors.New("sandbox: host mode is refused when QA_ENV=prod")
)

// DeniedError is the error behind ports.ErrPolicyDenied: errors.Is matches the
// sentinel and Reasons say why, for example "outside_write_scope: src/main.go".
type DeniedError struct {
	Op      string
	Reasons []string
}

// Error implements error.
func (e *DeniedError) Error() string {
	return fmt.Sprintf("%s: %s denied: %s", ports.ErrPolicyDenied.Error(), e.Op, strings.Join(e.Reasons, "; "))
}

// Is makes errors.Is(err, ports.ErrPolicyDenied) true.
func (e *DeniedError) Is(target error) bool { return target == ports.ErrPolicyDenied }

func asDenied(err error, target **DeniedError) bool { return errors.As(err, target) }
