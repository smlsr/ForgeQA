package code

import (
	"context"
	"fmt"
	"sort"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Engine serves an [Index] as the ports.CodeIndex port.
type Engine struct {
	idx    *Index
	commit string
	remote Remote
}

var _ ports.CodeIndex = (*Engine)(nil)

// NewEngine wraps idx, which was built at commit. remote may be nil.
func NewEngine(idx *Index, commit string, remote Remote) *Engine {
	return &Engine{idx: idx, commit: commit, remote: remote}
}

func toCommon(s Symbol) common.CodeSymbol {
	return common.CodeSymbol{Name: s.Qualified(), Kind: s.Kind, File: s.File, Line: s.Line}
}

// Symbols implements ports.CodeIndex. The engine holds one commit; another ref
// returns ErrNotFound.
func (e *Engine) Symbols(_ context.Context, ref string) ([]common.CodeSymbol, error) {
	if ref != "" && e.commit != "" && ref != e.commit {
		return nil, fmt.Errorf("%w: index is for %s, not %s", ports.ErrNotFound, e.commit, ref)
	}
	var out []common.CodeSymbol
	for _, s := range e.idx.Symbols() {
		out = append(out, toCommon(s))
	}
	return out, nil
}

// References implements ports.CodeIndex: the local callers, then the remote's.
func (e *Engine) References(ctx context.Context, symbol string) ([]common.CodeSymbol, error) {
	seen := map[string]bool{}
	var out []common.CodeSymbol
	add := func(s common.CodeSymbol) {
		k := fmt.Sprintf("%s\x00%s\x00%d", s.File, s.Name, s.Line)
		if !seen[k] {
			seen[k] = true
			out = append(out, s)
		}
	}
	for _, s := range e.idx.Callers(symbol) {
		add(toCommon(s))
	}
	if e.remote != nil {
		refs, err := e.remote.References(ctx, symbol)
		if err != nil {
			return out, err
		}
		for _, r := range refs {
			add(r)
		}
	}
	return out, nil
}

// Impact implements ports.CodeIndex. A seed is an indexed file path or a symbol name.
func (e *Engine) Impact(_ context.Context, seeds []string, depth int) (common.ImpactSet, error) {
	if depth < 0 {
		return common.ImpactSet{}, fmt.Errorf("%w: depth %d", ports.ErrInvalid, depth)
	}
	var files []string
	var syms []Symbol
	for _, s := range seeds {
		if _, ok := e.idx.File(s); ok {
			files = append(files, s)
			if f, _ := e.idx.File(s); len(f.Symbols) > 0 {
				syms = append(syms, f.Symbols...)
			}
			continue
		}
		syms = append(syms, e.idx.SymbolsNamed(s)...)
	}
	r := e.idx.Walk(files, syms, depth)
	set := common.ImpactSet{Files: r.Files}
	for _, s := range r.Symbols {
		set.Symbols = append(set.Symbols, s.Qualified())
	}
	sort.Strings(set.Symbols)
	set.Symbols = dedupe(set.Symbols)
	return set, nil
}
