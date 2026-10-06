package assert

import "strings"

const (
	chrfMaxOrder = 6
	chrfBeta     = 2.0
)

func charNGrams(runes []rune, n int) map[string]int {
	out := map[string]int{}
	for i := 0; i+n <= len(runes); i++ {
		out[string(runes[i:i+n])]++
	}
	return out
}

func stripSpace(s string) []rune {
	return []rune(strings.Join(strings.Fields(s), ""))
}

// ChrF is the chrF score (character n-gram F-score, beta 2, orders 1 to 6,
// whitespace ignored, case kept) of hyp against ref, from 0 to 1. Precision and
// recall are averaged over the orders both strings have n-grams for. Two empty
// strings score 1; one empty string scores 0.
func ChrF(ref, hyp string) float64 {
	r, h := stripSpace(ref), stripSpace(hyp)
	if len(r) == 0 && len(h) == 0 {
		return 1
	}
	if len(r) == 0 || len(h) == 0 {
		return 0
	}
	var sumP, sumR float64
	orders := 0
	for n := 1; n <= chrfMaxOrder; n++ {
		rg, hg := charNGrams(r, n), charNGrams(h, n)
		rTotal, hTotal := max(len(r)-n+1, 0), max(len(h)-n+1, 0)
		if rTotal == 0 || hTotal == 0 {
			continue
		}
		match := 0
		for g, c := range hg {
			match += min(c, rg[g])
		}
		sumP += float64(match) / float64(hTotal)
		sumR += float64(match) / float64(rTotal)
		orders++
	}
	if orders == 0 {
		return 0
	}
	p, rec := sumP/float64(orders), sumR/float64(orders)
	if p == 0 && rec == 0 {
		return 0
	}
	b2 := chrfBeta * chrfBeta
	return (1 + b2) * p * rec / (b2*p + rec)
}
