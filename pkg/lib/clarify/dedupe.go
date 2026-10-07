package clarify

import (
	"context"
	"math"
	"regexp"
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// memoryViewTokens is the budget of the MEMORY read; large enough that the
// dedupe sees every active entry of a project.
const memoryViewTokens = 1 << 22

var qaBody = regexp.MustCompile(`(?s)^\s*Q:\s*(.*?)\s*(?:\n|\s)A:\s*(.*?)\s*$`)

// splitQA reads the body of a qa_answers entry written by
// Memory.AnswerFromClarification: "Q: <question> A: <answer>".
func splitQA(body string) (question, answer string, ok bool) {
	m := qaBody.FindStringSubmatch(body)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

type candidate struct {
	entry    common.MemoryEntry
	question string
	answer   string
}

// lookup answers from MEMORY every question it can. The questions it cannot
// answer come back in rest, in their original order.
func (e *Engine) lookup(ctx context.Context, projectID string, qs []common.ClarificationQuestion) (hits []MemoryHit, rest []common.ClarificationQuestion) {
	if e.deps.Memory == nil {
		return nil, qs
	}
	entries, err := e.deps.Memory.View(ctx, projectID, nil, memoryViewTokens)
	if err != nil {
		e.logger.Warn().Err(err).Msg("clarify: MEMORY unavailable, asking every question")
		return nil, qs
	}
	var cands []candidate
	for _, en := range entries {
		if en.Status != common.MemoryStatusActive || strings.TrimSpace(en.Body) == "" {
			continue
		}
		if q, a, ok := splitQA(en.Body); ok {
			cands = append(cands, candidate{entry: en, question: q, answer: a})
			continue
		}
		cands = append(cands, candidate{entry: en, question: en.Body, answer: en.Body})
	}
	sims := e.similarities(ctx, qs, cands)
	for i, q := range qs {
		best, bestSim := -1, 0.0
		for j := range cands {
			if s := sims[i][j]; s >= SimilarityThreshold && s > bestSim {
				best, bestSim = j, s
			}
		}
		if best < 0 {
			rest = append(rest, q)
			continue
		}
		c := cands[best]
		hits = append(hits, MemoryHit{N: q.N, Question: q.Text, Answer: c.answer, EntryID: c.entry.ID,
			Section: string(c.entry.Section), Similarity: round2(bestSim)})
	}
	return hits, rest
}

// similarities returns the similarity of every question to every candidate. It
// embeds with qa-embed; when there is no model, or it fails, it falls back to
// exact equality of the normalized text, which only a recorded answer can meet.
func (e *Engine) similarities(ctx context.Context, qs []common.ClarificationQuestion, cands []candidate) [][]float64 {
	out := make([][]float64, len(qs))
	for i := range out {
		out[i] = make([]float64, len(cands))
	}
	if len(cands) == 0 {
		return out
	}
	if e.deps.Models != nil {
		texts := make([]string, 0, len(qs)+len(cands))
		for _, q := range qs {
			texts = append(texts, q.Text)
		}
		for _, c := range cands {
			texts = append(texts, c.question)
		}
		vecs, err := e.deps.Models.Embed(ctx, EmbedModel, texts)
		if err == nil && len(vecs) == len(texts) {
			for i := range qs {
				for j := range cands {
					out[i][j] = cosine(vecs[i], vecs[len(qs)+j])
				}
			}
			return out
		}
		e.logger.Warn().Err(err).Msg("clarify: embedding unavailable, matching question text")
	}
	for i, q := range qs {
		for j, c := range cands {
			if normalize(q.Text) == normalize(c.question) {
				out[i][j] = 1
			}
		}
	}
	return out
}

func cosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += float64(a[i]) * float64(b[i])
		na += float64(a[i]) * float64(a[i])
		nb += float64(b[i]) * float64(b[i])
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func round2(f float64) float64 { return math.Round(f*100) / 100 }

// normalize lower-cases s and keeps letters and digits, so punctuation and
// spacing never decide whether two questions are the same.
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
