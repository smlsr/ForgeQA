package ports

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Constructor builds one implementation of a port. getenv reads configuration
// (os.Getenv in production, a map in tests). The result must implement the
// interface of the kind it was registered under.
type Constructor func(ctx context.Context, getenv func(string) string) (any, error)

// Registry holds the constructors implementation tickets register, by port kind
// and implementation name.
type Registry struct {
	mu      sync.RWMutex
	entries map[Kind]map[string]Constructor
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{entries: map[Kind]map[string]Constructor{}}
}

// Default is the process-wide registry that the package-level Register fills.
var Default = NewRegistry()

// Register adds a constructor to the Default registry:
// ports.Register("tracker", "jira_cloud", ctor). It panics on an unknown kind,
// an empty name, a nil constructor or a duplicate, because each of those is a
// programming error found at startup.
func Register(kind Kind, name string, ctor Constructor) { Default.Register(kind, name, ctor) }

// Register adds a constructor to r. See the package-level Register.
func (r *Registry) Register(kind Kind, name string, ctor Constructor) {
	if !kind.Valid() {
		panic(fmt.Sprintf("ports: Register: unknown kind %q", kind))
	}
	if name == "" || ctor == nil {
		panic(fmt.Sprintf("ports: Register(%s): name and constructor are required", kind))
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	byName := r.entries[kind]
	if byName == nil {
		byName = map[string]Constructor{}
		r.entries[kind] = byName
	}
	if _, dup := byName[name]; dup {
		panic(fmt.Sprintf("ports: Register(%s): %q registered twice", kind, name))
	}
	byName[name] = ctor
}

// Names returns the registered implementation names for kind, sorted.
func (r *Registry) Names(kind Kind) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	names := make([]string, 0, len(r.entries[kind]))
	for n := range r.entries[kind] {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// Lookup returns the constructor registered for kind and name.
func (r *Registry) Lookup(kind Kind, name string) (Constructor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ctor, ok := r.entries[kind][name]
	return ctor, ok
}
