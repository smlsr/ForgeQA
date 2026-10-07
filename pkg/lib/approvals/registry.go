package approvals

import (
	"fmt"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Registry maps an approval kind to the Handler that applies its decisions.
type Registry struct {
	mu       sync.RWMutex
	handlers map[common.ApprovalKind]Handler
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{handlers: map[common.ApprovalKind]Handler{}} }

// Default is the registry Register writes to and a Service uses when its Deps
// name none.
var Default = NewRegistry()

// Register sets the handler of kind. A kind that is not declared, a nil
// handler and a second handler for the same kind are errors.
func (r *Registry) Register(kind common.ApprovalKind, h Handler) error {
	switch {
	case !kind.Valid():
		return fmt.Errorf("%w: %q is not an approval kind", ports.ErrInvalid, kind)
	case h == nil:
		return fmt.Errorf("%w: handler of %s is nil", ports.ErrInvalid, kind)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.handlers[kind]; dup {
		return fmt.Errorf("%w: a handler for %s is already registered", ports.ErrConflict, kind)
	}
	r.handlers[kind] = h
	return nil
}

// Lookup returns the handler of kind, or nil when none is registered.
func (r *Registry) Lookup(kind common.ApprovalKind) Handler {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.handlers[kind]
}

// Kinds returns the kinds that have a handler.
func (r *Registry) Kinds() []common.ApprovalKind {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]common.ApprovalKind, 0, len(r.handlers))
	for _, k := range (common.ApprovalKind("")).Values() {
		if _, ok := r.handlers[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

// Register adds the handler of kind to Default. It panics when Registry.Register
// refuses, because a bad registration is a programming error found at start.
func Register(kind common.ApprovalKind, h Handler) {
	if err := Default.Register(kind, h); err != nil {
		panic(err)
	}
}
