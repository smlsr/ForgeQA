package ids

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/oklog/ulid/v2"
)

// separator joins a prefix and a ULID.
const separator = "_"

type generator struct {
	mu      sync.Mutex
	now     func() time.Time
	rand    io.Reader
	entropy io.Reader
}

func newGenerator(now func() time.Time, r io.Reader) *generator {
	return &generator{now: now, rand: r, entropy: ulid.Monotonic(r, 0)}
}

var std = newGenerator(time.Now, rand.Reader)

// next returns the next ULID. When the monotonic counter overflows within one
// millisecond it reseeds the entropy and retries once.
func (g *generator) next() (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	ms := ulid.Timestamp(g.now())
	id, err := ulid.New(ms, g.entropy)
	if err != nil {
		g.entropy = ulid.Monotonic(g.rand, 0)
		id, err = ulid.New(ms, g.entropy)
	}
	if err != nil {
		return "", fmt.Errorf("ids: entropy source failed: %w", err)
	}
	return id.String(), nil
}

func (g *generator) mustNext() string {
	id, err := g.next()
	if err != nil {
		panic(err)
	}
	return id
}

// New returns a new ULID. It panics only when the system entropy source fails,
// which leaves the process unable to make safe identifiers.
func New() string { return std.mustNext() }

// NewPrefixed returns prefix + "_" + a new ULID, for example run_01HZX...
func NewPrefixed(prefix string) string { return prefix + separator + New() }

// Validate reports whether id is a canonical (upper-case) ULID.
func Validate(id string) error {
	u, err := ulid.ParseStrict(id)
	if err != nil {
		return fmt.Errorf("ids: invalid ULID %q: %w", id, err)
	}
	if u.String() != id {
		return fmt.Errorf("ids: ULID %q is not in canonical upper case", id)
	}
	return nil
}

// ErrPrefix means an id does not start with the expected prefix.
var ErrPrefix = errors.New("ids: wrong prefix")

// ValidatePrefixed reports whether id is prefix + "_" + a canonical ULID.
func ValidatePrefixed(prefix, id string) error {
	rest, ok := strings.CutPrefix(id, prefix+separator)
	if !ok || prefix == "" {
		return fmt.Errorf("%w: want %q in %q", ErrPrefix, prefix+separator, id)
	}
	return Validate(rest)
}
