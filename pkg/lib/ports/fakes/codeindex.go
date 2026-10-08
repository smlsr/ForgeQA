package fakes

import (
	"context"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// CodeIndex answers from a fixture graph built with Define and Refer.
type CodeIndex struct {
	base
	byFile    map[string][]common.CodeSymbol
	byName    map[string]common.CodeSymbol
	referrers map[string][]string
}

var _ ports.CodeIndex = (*CodeIndex)(nil)

// NewCodeIndex returns an empty graph.
func NewCodeIndex() *CodeIndex {
	return &CodeIndex{byFile: map[string][]common.CodeSymbol{}, byName: map[string]common.CodeSymbol{}, referrers: map[string][]string{}}
}

// Define adds a symbol to the graph.
func (f *CodeIndex) Define(s common.CodeSymbol) *CodeIndex {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.byFile[s.File] = append(f.byFile[s.File], s)
	f.byName[s.Name] = s
	return f
}

// Refer records that the symbol named from refers to the symbol named to.
func (f *CodeIndex) Refer(from, to string) *CodeIndex {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.referrers[to] = append(f.referrers[to], from)
	return f
}

// Symbols implements ports.CodeIndex. ref is a file path.
func (f *CodeIndex) Symbols(_ context.Context, ref string) ([]common.CodeSymbol, error) {
	unlock, err := f.begin("Symbols", ref)
	if err != nil {
		return nil, err
	}
	defer unlock()
	return append([]common.CodeSymbol{}, f.byFile[ref]...), nil
}

// References implements ports.CodeIndex.
func (f *CodeIndex) References(_ context.Context, symbol string) ([]common.CodeSymbol, error) {
	unlock, err := f.begin("References", symbol)
	if err != nil {
		return nil, err
	}
	defer unlock()
	out := []common.CodeSymbol{}
	for _, name := range f.referrers[symbol] {
		if s, ok := f.byName[name]; ok {
			out = append(out, s)
		}
	}
	return out, nil
}

// Impact implements ports.CodeIndex. A seed is a file path or a symbol name;
// the walk follows "is referred to by" edges for depth hops.
func (f *CodeIndex) Impact(_ context.Context, seeds []string, depth int) (common.ImpactSet, error) {
	unlock, err := f.begin("Impact", fmt.Sprint(len(seeds)), fmt.Sprint(depth))
	if err != nil {
		return common.ImpactSet{}, err
	}
	defer unlock()
	if depth < 0 {
		return common.ImpactSet{}, fmt.Errorf("%w: depth %d is negative", ports.ErrInvalid, depth)
	}
	reached := map[string]bool{}
	var frontier []string
	add := func(name string) {
		if !reached[name] {
			reached[name] = true
			frontier = append(frontier, name)
		}
	}
	for _, seed := range seeds {
		if _, ok := f.byName[seed]; ok {
			add(seed)
		}
		for _, s := range f.byFile[seed] {
			add(s.Name)
		}
	}
	for hop := 0; hop < depth && len(frontier) > 0; hop++ {
		cur := frontier
		frontier = nil
		for _, name := range cur {
			for _, from := range f.referrers[name] {
				add(from)
			}
		}
	}
	files := map[string]bool{}
	var set common.ImpactSet
	for name := range reached {
		set.Symbols = append(set.Symbols, name)
		files[f.byName[name].File] = true
	}
	for file := range files {
		set.Files = append(set.Files, file)
	}
	sort.Strings(set.Symbols)
	sort.Strings(set.Files)
	return set, nil
}
