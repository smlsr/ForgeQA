package fakes

import (
	"context"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// CodeIndex answers from a fixture graph built with AddSymbol and AddReference.
type CodeIndex struct {
	base
	symbols map[string][]common.CodeSymbol
	refs    map[string][]common.CodeSymbol
}

var _ ports.CodeIndex = (*CodeIndex)(nil)

// NewCodeIndex returns an empty graph.
func NewCodeIndex() *CodeIndex {
	return &CodeIndex{symbols: map[string][]common.CodeSymbol{}, refs: map[string][]common.CodeSymbol{}}
}

// AddSymbol defines a symbol at ref.
func (f *CodeIndex) AddSymbol(ref string, s common.CodeSymbol) *CodeIndex {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.symbols[ref] = append(f.symbols[ref], s)
	return f
}

// AddReference records that from refers to the symbol called name.
func (f *CodeIndex) AddReference(name string, from common.CodeSymbol) *CodeIndex {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refs[name] = append(f.refs[name], from)
	return f
}

// Symbols implements ports.CodeIndex.
func (f *CodeIndex) Symbols(_ context.Context, ref string) ([]common.CodeSymbol, error) {
	unlock, err := f.begin("Symbols", ref)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return append([]common.CodeSymbol{}, f.symbols[ref]...), nil
}

// References implements ports.CodeIndex.
func (f *CodeIndex) References(_ context.Context, symbol string) ([]common.CodeSymbol, error) {
	unlock, err := f.begin("References", symbol)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return append([]common.CodeSymbol{}, f.refs[symbol]...), nil
}

// Impact implements ports.CodeIndex. A seed is a symbol name or a file path.
func (f *CodeIndex) Impact(_ context.Context, seeds []string, depth int) (common.ImpactSet, error) {
	unlock, err := f.begin("Impact", fmt.Sprint(depth))
	if err != nil {
		return common.ImpactSet{}, err
	}
	defer unlock()
	if depth < 0 {
		return common.ImpactSet{}, fmt.Errorf("%w: depth must not be negative", ports.ErrInvalid)
	}
	files, symbols := map[string]bool{}, map[string]bool{}
	var frontier []string
	visit := func(s common.CodeSymbol) {
		files[s.File] = true
		if !symbols[s.Name] {
			symbols[s.Name] = true
			frontier = append(frontier, s.Name)
		}
	}
	for _, seed := range seeds {
		for _, all := range f.symbols {
			for _, s := range all {
				if s.Name == seed || s.File == seed {
					visit(s)
				}
			}
		}
		if len(frontier) == 0 && f.refs[seed] != nil {
			symbols[seed] = true
			frontier = append(frontier, seed)
		}
	}
	for hop := 0; hop < depth && len(frontier) > 0; hop++ {
		current := frontier
		frontier = nil
		for _, name := range current {
			for _, r := range f.refs[name] {
				visit(r)
			}
		}
	}
	set := common.ImpactSet{}
	for p := range files {
		set.Files = append(set.Files, p)
	}
	for s := range symbols {
		set.Symbols = append(set.Symbols, s)
	}
	sort.Strings(set.Files)
	sort.Strings(set.Symbols)
	return set, nil
}
