package vault

import (
	"errors"
	"fmt"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

var (
	// ErrNotFound is ports.ErrNotFound: no secret under that reference.
	ErrNotFound = ports.ErrNotFound
	// ErrInvalid is ports.ErrInvalid: the reference, name or value is not acceptable.
	ErrInvalid = ports.ErrInvalid
	// ErrDecrypt means a stored value did not open with the master key: the key
	// is wrong, or the row was altered or moved to another name.
	ErrDecrypt = errors.New("vault: value does not decrypt with the master key")
	// ErrInUse means a connector or notification still refers to the secret.
	ErrInUse = errors.New("vault: secret is in use")
	// ErrNoKey means the vault was built without a master key.
	ErrNoKey = errors.New("vault: master key is not configured")
)

// Referrer is one row that points at a stored secret.
type Referrer struct {
	// Kind is "connector" or "notification".
	Kind string
	// Name is the connector name, or "channel/event" of the notification.
	Name string
}

// InUseError is returned by Delete when referrers exist. It names them and
// never carries a value.
type InUseError struct {
	// Name is the secret that was not deleted.
	Name string
	// Referrers are the rows that still use it.
	Referrers []Referrer
}

// Error lists the referrers, for example
// "secret jira is used by connector jira-prod, notification slack/run.failed".
func (e *InUseError) Error() string {
	parts := make([]string, len(e.Referrers))
	for i, r := range e.Referrers {
		parts[i] = r.Kind + " " + r.Name
	}
	return fmt.Sprintf("secret %s is used by %s", e.Name, strings.Join(parts, ", "))
}

// Is makes errors.Is(err, ErrInUse) true.
func (e *InUseError) Is(target error) bool { return target == ErrInUse }

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func notFound(what string) error { return fmt.Errorf("%w: %s", ErrNotFound, what) }
