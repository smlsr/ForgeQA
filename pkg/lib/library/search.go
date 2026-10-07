package library

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// Ranking methods reported in Match.Method.
const (
	MethodEmbedding = "embedding"
	MethodTrigram   = "trigram"
	// MethodNone is reported when the query has no text to rank by.
	MethodNone = "none"
)

// Search finds the assets of a project that pass the filters of q, ranked by
// the similarity of q.ACText to each asset's search document: its name, the
// texts of the criteria it proves and the first 2 KB of its content. Ranking
// uses the qa-embed model; when the model is missing, fails or returns vectors
// of unequal size it falls back to trigram similarity, and Match.Method says
// which one ran. Equal scores order by asset id. Without q.ACText nothing is
// ranked and the filtered assets come back approved first, then by path.
func (l *Library) Search(ctx context.Context, projectID string, q Query) ([]Match, error) {
	recs, err := l.deps.Store.List(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("library: list assets: %w", err)
	}
	recs = filter(recs, q)
	matches, err := l.rank(ctx, q.ACText, recs)
	if err != nil {
		return nil, err
	}
	return limit(matches, q.Limit, defaultSearchLimit), nil
}

// ForReuse is what S05 calls before it authors anything. It returns the
// reusable assets that match the skill, the areas and the criterion text:
// approved ones first, then candidates, flagged Candidate, each group ranked by
// similarity. Retired and non-reusable assets are never returned.
func (l *Library) ForReuse(ctx context.Context, projectID string, areas []string, skillKey, acText string) ([]Match, error) {
	recs, err := l.deps.Store.List(ctx, projectID)
	if err != nil {
		return nil, fmt.Errorf("library: list assets: %w", err)
	}
	q := Query{ACText: acText, Areas: areas, SkillKey: skillKey}
	recs = filter(recs, q)
	reusable := recs[:0]
	for _, r := range recs {
		if r.Asset.Reusable && !r.Asset.Retired && r.Asset.Approval != common.AssetApprovalRetired {
			reusable = append(reusable, r)
		}
	}
	matches, err := l.rank(ctx, acText, reusable)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(matches, func(i, j int) bool {
		return !matches[i].Candidate && matches[j].Candidate
	})
	return limit(matches, 0, defaultReuseLimit), nil
}

func filter(recs []Record, q Query) []Record {
	var out []Record
	for _, r := range recs {
		a := r.Asset
		switch {
		case q.Status != "" && a.Approval != q.Status:
		case q.Status == "" && a.Approval == common.AssetApprovalRetired:
		case q.SkillKey != "" && a.SkillKey != q.SkillKey:
		case len(q.Kinds) > 0 && !containsKind(q.Kinds, a.Kind):
		case len(q.Areas) > 0 && !inAreas(a.Path, q.Areas):
		default:
			out = append(out, r)
		}
	}
	return out
}

func containsKind(kinds []common.AssetKind, k common.AssetKind) bool {
	for _, c := range kinds {
		if c == k {
			return true
		}
	}
	return false
}

func inAreas(path string, areas []string) bool {
	padded := "/" + strings.Trim(path, "/") + "/"
	for _, a := range areas {
		a = strings.Trim(a, "/")
		if a != "" && (strings.HasPrefix(strings.Trim(path, "/"), a) || strings.Contains(padded, "/"+a+"/")) {
			return true
		}
	}
	return false
}

func limit(m []Match, n, def int) []Match {
	if n <= 0 {
		n = def
	}
	if len(m) > n {
		return m[:n]
	}
	return m
}

func document(r Record) string {
	parts := append([]string{r.Asset.Name}, r.ACTexts...)
	if r.Excerpt != "" {
		parts = append(parts, r.Excerpt)
	}
	return strings.Join(parts, "\n")
}

func (l *Library) rank(ctx context.Context, query string, recs []Record) ([]Match, error) {
	out := make([]Match, len(recs))
	for i, r := range recs {
		out[i] = Match{Asset: r.Asset, Candidate: r.Asset.Approval != common.AssetApprovalApproved, Method: MethodNone}
	}
	if strings.TrimSpace(query) == "" {
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Candidate != out[j].Candidate {
				return !out[i].Candidate
			}
			if out[i].Asset.Path != out[j].Asset.Path {
				return out[i].Asset.Path < out[j].Asset.Path
			}
			return out[i].Asset.Name < out[j].Asset.Name
		})
		return out, nil
	}

	scores, method, err := l.similarities(ctx, query, recs)
	if err != nil {
		return nil, err
	}
	qTokens := significantTokens(query)
	for i, r := range recs {
		out[i].Score, out[i].Method = scores[i], method
		out[i].MatchedOn = matchedOn(qTokens, r)
		if len(out[i].MatchedOn) == 0 && method == MethodEmbedding && scores[i] > 0 {
			out[i].MatchedOn = []string{"semantic"}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].Asset.ID < out[j].Asset.ID
	})
	return out, nil
}

func (l *Library) similarities(ctx context.Context, query string, recs []Record) ([]float64, string, error) {
	if len(recs) == 0 {
		return nil, MethodNone, nil
	}
	if l.deps.Models != nil {
		scores, err := l.embedScores(ctx, query, recs)
		if err == nil {
			return scores, MethodEmbedding, nil
		}
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
	}
	scores := make([]float64, len(recs))
	q := trigrams(query)
	for i, r := range recs {
		scores[i] = containment(q, trigrams(document(r)))
	}
	return scores, MethodTrigram, nil
}

var errEmbedShape = errors.New("library: embedding result has the wrong shape")

// embedScores embeds the query and every document whose vector is not cached
// in one call and returns the cosine similarity of each.
func (l *Library) embedScores(ctx context.Context, query string, recs []Record) ([]float64, error) {
	keys := make([]string, len(recs))
	docs := make([]string, len(recs))
	var texts []string
	texts = append(texts, query)
	l.vecMu.Lock()
	var missing []int
	for i, r := range recs {
		docs[i] = document(r)
		keys[i] = r.Asset.ID + ":" + FingerprintRaw([]byte(docs[i]))[:16]
		if _, ok := l.vecs[keys[i]]; !ok {
			missing = append(missing, i)
			texts = append(texts, docs[i])
		}
	}
	l.vecMu.Unlock()

	vectors, err := l.deps.Models.Embed(ctx, EmbedModel, texts)
	if err != nil {
		return nil, fmt.Errorf("library: embed: %w", err)
	}
	if len(vectors) != len(texts) {
		return nil, errEmbedShape
	}
	qv := vectors[0]
	if len(qv) == 0 {
		return nil, errEmbedShape
	}
	l.vecMu.Lock()
	defer l.vecMu.Unlock()
	if len(l.vecs) > 10000 {
		l.vecs = map[string][]float32{}
	}
	for n, i := range missing {
		l.vecs[keys[i]] = vectors[n+1]
	}
	scores := make([]float64, len(recs))
	for i := range recs {
		dv := l.vecs[keys[i]]
		if len(dv) != len(qv) {
			return nil, errEmbedShape
		}
		scores[i] = cosine(qv, dv)
	}
	return scores, nil
}

func cosine(a, b []float32) float64 {
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	c := dot / (math.Sqrt(na) * math.Sqrt(nb))
	return math.Max(0, math.Min(1, c))
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// trigrams returns the set of three-rune windows of every word, each word
// padded with two spaces in front and one behind.
func trigrams(s string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, w := range words(s) {
		rs := []rune("  " + w + " ")
		for i := 0; i+3 <= len(rs); i++ {
			set[string(rs[i:i+3])] = struct{}{}
		}
	}
	return set
}

// containment is the share of the query's trigrams the document holds.
func containment(q, d map[string]struct{}) float64 {
	if len(q) == 0 {
		return 0
	}
	hit := 0
	for t := range q {
		if _, ok := d[t]; ok {
			hit++
		}
	}
	return float64(hit) / float64(len(q))
}

var stopWords = map[string]bool{
	"the": true, "and": true, "are": true, "was": true, "for": true, "with": true, "that": true, "than": true,
	"then": true, "when": true, "given": true, "from": true, "into": true, "not": true, "has": true,
	"have": true, "its": true, "any": true, "all": true, "one": true, "but": true, "can": true,
	"will": true, "should": true, "must": true, "per": true, "test": true,
}

func stem(w string) string {
	if len(w) <= 4 {
		return w
	}
	for _, suf := range []string{"ing", "ed", "es", "s"} {
		if strings.HasSuffix(w, suf) && len(w)-len(suf) >= 3 {
			return strings.TrimSuffix(w, suf)
		}
	}
	return w
}

func significantTokens(s string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, w := range words(s) {
		if len(w) >= 3 && !stopWords[w] {
			set[stem(w)] = struct{}{}
		}
	}
	return set
}

func overlaps(q map[string]struct{}, text string) bool {
	for t := range significantTokens(text) {
		if _, ok := q[t]; ok {
			return true
		}
	}
	return false
}

// matchedOn names the parts of an asset that share a significant word with the query.
func matchedOn(q map[string]struct{}, r Record) []string {
	var out []string
	if overlaps(q, r.Asset.Name) {
		out = append(out, "name")
	}
	if overlaps(q, r.Asset.Path) {
		out = append(out, "path")
	}
	if overlaps(q, strings.Join(r.ACTexts, " ")) {
		out = append(out, "provenance.acText")
	}
	if overlaps(q, r.Excerpt) {
		out = append(out, "content")
	}
	return out
}
