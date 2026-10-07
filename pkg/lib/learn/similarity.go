package learn

import (
	"context"
	"math"
	"sort"
	"strings"
	"unicode"
)

// similarities returns the pairwise cosine similarity of texts. It embeds them
// with the qa-embed model; without a model, or when the model fails or answers
// with vectors of unequal size, it falls back to trigram similarity so the
// nightly job still runs.
func (e *Engine) similarities(ctx context.Context, texts []string) [][]float64 {
	if vecs := e.embed(ctx, texts); vecs != nil {
		return pairwise(len(texts), func(i, j int) float64 { return cosineDense(vecs[i], vecs[j]) })
	}
	grams := make([]map[string]float64, len(texts))
	for i, t := range texts {
		grams[i] = trigramCounts(t)
	}
	return pairwise(len(texts), func(i, j int) float64 { return cosineSparse(grams[i], grams[j]) })
}

func (e *Engine) embed(ctx context.Context, texts []string) [][]float64 {
	if e.deps.Models == nil || len(texts) == 0 {
		return nil
	}
	raw, err := e.deps.Models.Embed(ctx, EmbedModel, texts)
	if err != nil {
		e.log.Warn().Err(err).Msg("embedding failed, comparing by trigrams")
		return nil
	}
	if len(raw) != len(texts) {
		return nil
	}
	out := make([][]float64, len(raw))
	for i, v := range raw {
		if len(v) == 0 || len(v) != len(raw[0]) {
			return nil
		}
		out[i] = make([]float64, len(v))
		for j, x := range v {
			out[i][j] = float64(x)
		}
	}
	return out
}

func pairwise(n int, sim func(i, j int) float64) [][]float64 {
	m := make([][]float64, n)
	for i := range m {
		m[i] = make([]float64, n)
		m[i][i] = 1
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			s := sim(i, j)
			m[i][j], m[j][i] = s, s
		}
	}
	return m
}

func cosineDense(a, b []float64) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func trigramCounts(s string) map[string]float64 {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteRune(' ')
		}
	}
	rs := []rune("  " + strings.Join(strings.Fields(b.String()), " ") + "  ")
	out := map[string]float64{}
	for i := 0; i+3 <= len(rs); i++ {
		out[string(rs[i:i+3])]++
	}
	return out
}

func cosineSparse(a, b map[string]float64) float64 {
	var dot, na, nb float64
	for k, x := range a {
		dot += x * b[k]
		na += x * x
	}
	for _, y := range b {
		nb += y * y
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

// clusters groups indexes whose similarity chains above min (single linkage).
// Groups are ordered by their smallest index, members ascending.
func clusters(sim [][]float64, min float64) [][]int {
	n := len(sim)
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if sim[i][j] >= min {
				if a, b := find(i), find(j); a != b {
					if a < b {
						parent[b] = a
					} else {
						parent[a] = b
					}
				}
			}
		}
	}
	groups := map[int][]int{}
	for i := 0; i < n; i++ {
		r := find(i)
		groups[r] = append(groups[r], i)
	}
	roots := make([]int, 0, len(groups))
	for r := range groups {
		roots = append(roots, r)
	}
	sort.Ints(roots)
	out := make([][]int, 0, len(roots))
	for _, r := range roots {
		out = append(out, groups[r])
	}
	return out
}

// medoid returns the member of group with the highest mean similarity to the
// others; ties go to the lowest index.
func medoid(sim [][]float64, group []int) int {
	best, bestMean := group[0], -1.0
	for _, i := range group {
		var sum float64
		for _, j := range group {
			sum += sim[i][j]
		}
		if mean := sum / float64(len(group)); mean > bestMean+1e-12 {
			best, bestMean = i, mean
		}
	}
	return best
}
