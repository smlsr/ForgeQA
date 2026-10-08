package s04scores

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"unicode"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
)

// Rationale limits.
const (
	// LogicalModel is the model route that writes rationales.
	LogicalModel = "qa-planner"
	// MaxRationaleWords is the longest accepted rationale.
	MaxRationaleWords = 120
	// MinFactorMentions is how many distinct factors a rationale must name.
	MinFactorMentions = 3
	// maxAttempts is the first call plus one regeneration.
	maxAttempts = 2
)

const rationaleSystem = "You explain three precomputed complexity scores to a reviewer. " +
	"The numbers are final: never recompute, round or restate them differently. " +
	"Write one paragraph of at most 120 words that names at least three of the listed factors by name " +
	"and says what drives the score."

// normalize lower-cases s and keeps only letters and digits, so "fan-in",
// "Fan In" and "fanIn" compare equal.
func normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// words lower-cases s and splits it into runs of letters and digits.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// containsPhrase reports whether the word list names phrase as whole words:
// a run of consecutive words whose concatenation equals normalize(phrase). So
// "fan-in", "Fan In" and "fanIn" match "fan-in", but "metadata state" does not
// match "dataState".
func containsPhrase(ws []string, phrase string) bool {
	target := normalize(phrase)
	if target == "" {
		return false
	}
	for i := range ws {
		acc := ""
		for j := i; j < len(ws); j++ {
			acc += ws[j]
			if acc == target {
				return true
			}
			if !strings.HasPrefix(target, acc) {
				break
			}
		}
	}
	return false
}

// MentionedFactors returns the factors of score that text names as whole
// words, by factor name or by its label, in factor order.
func MentionedFactors(text string, score common.ComplexityScore) []string {
	ws := words(text)
	var out []string
	for _, f := range score.Factors {
		if containsPhrase(ws, f.Name) || containsPhrase(ws, labelOf(score.Kind, f.Name)) {
			out = append(out, f.Name)
		}
	}
	return out
}

// ValidRationale reports whether text is non-empty, within the word limit and
// names at least [MinFactorMentions] factors of score.
func ValidRationale(text string, score common.ComplexityScore) bool {
	n := len(strings.Fields(text))
	if n == 0 || n > MaxRationaleWords {
		return false
	}
	return len(MentionedFactors(text, score)) >= MinFactorMentions
}

// TemplateRationale lists the three factors with the largest contribution.
func TemplateRationale(score common.ComplexityScore) string {
	top := topFactors(score, 3)
	parts := make([]string, len(top))
	for i, f := range top {
		parts[i] = fmt.Sprintf("%s (weight %.2f, value %.2f, %.0f points)", labelOf(score.Kind, f.Name), f.Weight, f.Value, Contribution(f))
	}
	return fmt.Sprintf("The %s score is %d. The largest contributions come from %s.", kindLabel(score.Kind), score.Score, joinAnd(parts))
}

func kindLabel(kind string) string {
	switch kind {
	case KindTask:
		return "task complexity"
	case KindTesting:
		return "testing complexity"
	default:
		return "blast radius"
	}
}

func joinAnd(parts []string) string {
	switch len(parts) {
	case 0:
		return "no factor"
	case 1:
		return parts[0]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
}

// topFactors returns up to n factors by contribution, then weight, then name.
func topFactors(score common.ComplexityScore, n int) []common.ScoreFactor {
	fs := append([]common.ScoreFactor(nil), score.Factors...)
	sort.SliceStable(fs, func(i, j int) bool {
		ci, cj := Contribution(fs[i]), Contribution(fs[j])
		if ci != cj {
			return ci > cj
		}
		if fs[i].Weight != fs[j].Weight {
			return fs[i].Weight > fs[j].Weight
		}
		return fs[i].Name < fs[j].Name
	})
	if len(fs) > n {
		fs = fs[:n]
	}
	return fs
}

func rationalePrompt(score common.ComplexityScore) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Score kind: %s\nScore: %d of 100\nFactors (name, label, weight, value, evidence):\n", score.Kind, score.Score)
	for _, f := range score.Factors {
		fmt.Fprintf(&b, "- %s (%s): weight %.2f, value %.2f, %s\n", f.Name, labelOf(score.Kind, f.Name), f.Weight, f.Value, f.Detail)
	}
	return b.String()
}

// RationaleRequest is the qa-planner request that explains score. It carries
// the factor table and no ticket text.
func RationaleRequest(runID string, score common.ComplexityScore) common.ModelRequest {
	return common.ModelRequest{
		Logical:   LogicalModel,
		System:    rationaleSystem,
		Messages:  []common.ModelMessage{{Role: "user", Content: rationalePrompt(score)}},
		MaxTokens: 300,
		RunID:     runID,
		Stage:     common.StageS04,
	}
}

// Rationale asks qa-planner to explain score, validates the answer, asks once
// more when it fails, and falls back to [TemplateRationale]. It never changes
// score. spent is the model cost in micro-USD. A nil models or a model error
// uses the template.
func Rationale(ctx context.Context, models ports.Models, runID string, score common.ComplexityScore) (text string, spent int64) {
	if models == nil {
		return TemplateRationale(score), 0
	}
	for attempt := 0; attempt < maxAttempts; attempt++ {
		resp, err := models.Complete(ctx, RationaleRequest(runID, score))
		if err != nil {
			return TemplateRationale(score), spent
		}
		spent += resp.CostUsdMicros
		if t := strings.TrimSpace(resp.Text); ValidRationale(t, score) {
			return t, spent
		}
	}
	return TemplateRationale(score), spent
}
