package pipeline

import (
	"fmt"
	"sync"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Registry maps a stage id to the Stage that runs it.
type Registry struct {
	mu     sync.RWMutex
	stages map[common.StageID]Stage
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry { return &Registry{stages: map[common.StageID]Stage{}} }

// Register stores s under s.ID(), replacing what was there: a stage ticket
// registers its type from an init function and takes over from the stub.
func (r *Registry) Register(s Stage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.stages[s.ID()] = s
}

// Get returns the stage registered for id.
func (r *Registry) Get(id common.StageID) (Stage, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.stages[id]
	if !ok {
		return nil, fmt.Errorf("pipeline: no stage registered for %s", id)
	}
	return s, nil
}

// Default is the registry the worker runs. It starts with the 13 stub stages.
var Default = NewStubRegistry()

// Register puts s in the Default registry.
func Register(s Stage) { Default.Register(s) }
