package scenario

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// TranscriptTextPath is the TRANSCRIPT location of the spoken text of every turn.
const TranscriptTextPath = "elements[].text"

var amountRe = regexp.MustCompile(`\d{1,3}(?:,\d{3})+\.\d{2}\b|\d+\.\d{2}\b`)

var ones = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine",
	"ten", "eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen"}

var tens = []string{"", "", "twenty", "thirty", "forty", "fifty", "sixty", "seventy", "eighty", "ninety"}

// spell writes n (0 to 999,999) in English the way an ASR transcribes it.
func spell(n int) string {
	switch {
	case n < 20:
		return ones[n]
	case n < 100:
		if n%10 == 0 {
			return tens[n/10]
		}
		return tens[n/10] + "-" + ones[n%10]
	case n < 1000:
		if n%100 == 0 {
			return ones[n/100] + " hundred"
		}
		return ones[n/100] + " hundred " + spell(n%100)
	default:
		if n%1000 == 0 {
			return spell(n/1000) + " thousand"
		}
		return spell(n/1000) + " thousand " + spell(n%1000)
	}
}

// AmountAlternates returns the ways ASR may write or speak a money amount such
// as 49.99: the digits as written, the spoken form (forty-nine ninety-nine) and
// the comma-decimal form (49,99). It returns nil when amount is not
// digits.cents.
func AmountAlternates(amount string) []string {
	if !amountRe.MatchString(amount) || amountRe.FindString(amount) != amount {
		return nil
	}
	plain := strings.ReplaceAll(amount, ",", "")
	dot := strings.LastIndex(plain, ".")
	whole, err := strconv.Atoi(plain[:dot])
	if err != nil || whole > 999999 {
		return nil
	}
	cents, err := strconv.Atoi(plain[dot+1:])
	if err != nil {
		return nil
	}
	spoken := spell(whole) + " dollars"
	switch {
	case cents >= 10:
		spoken = spell(whole) + " " + spell(cents)
	case cents > 0:
		spoken = spell(whole) + " oh " + spell(cents)
	}
	out := []string{amount}
	add := func(s string) {
		for _, have := range out {
			if have == s {
				return
			}
		}
		out = append(out, s)
	}
	add(spoken)
	if plain != amount {
		add(plain)
	}
	add(strings.Replace(plain, ".", ",", 1))
	return out
}

// ContainsAnyExpectation builds a TRANSCRIPT expectation that passes when any
// alternate appears in the text, ignoring case.
func ContainsAnyExpectation(location, acID string, alternates []string) common.VoiceExpectation {
	raw, _ := json.Marshal(strings.Join(alternates, "|"))
	return common.VoiceExpectation{Source: "TRANSCRIPT", Location: location, Op: opContainsAny, Expected: raw, ACID: acID}
}

// expectedString returns e.Expected as a string.
func expectedString(e common.VoiceExpectation) (string, bool) {
	var s string
	if err := json.Unmarshal(e.Expected, &s); err != nil {
		return "", false
	}
	return s, true
}

// hardenTranscript rewrites a TRANSCRIPT text expectation so ASR variation does
// not fail it: an amount becomes ContainsAnyI with alternates, and = becomes
// ContainsI. Other expectations are returned unchanged.
func hardenTranscript(e common.VoiceExpectation) common.VoiceExpectation {
	if e.Source != "TRANSCRIPT" || !isTextLocation(e.Location) {
		return e
	}
	text, ok := expectedString(e)
	if !ok {
		return e
	}
	switch e.Op {
	case opEq, opContains, opContainsI:
	default:
		return e
	}
	if amount := amountRe.FindString(text); amount != "" && strings.TrimSpace(text) == amount {
		if alts := AmountAlternates(amount); alts != nil {
			e.Op = opContainsAny
			e.Expected, _ = json.Marshal(strings.Join(alts, "|"))
			return e
		}
	}
	if e.Op == opEq {
		e.Op = opContainsI
	}
	return e
}

// amountExpectations returns one TRANSCRIPT expectation per amount named in an
// expected result, so a spoken amount is always asserted with alternates.
func amountExpectations(acID, expected string) []common.VoiceExpectation {
	var out []common.VoiceExpectation
	seen := map[string]bool{}
	for _, amount := range amountRe.FindAllString(expected, -1) {
		if seen[amount] {
			continue
		}
		seen[amount] = true
		if alts := AmountAlternates(amount); alts != nil {
			out = append(out, ContainsAnyExpectation(TranscriptTextPath, acID, alts))
		}
	}
	return out
}

// coversAmount reports whether an existing expectation already asserts amount.
func coversAmount(exps []common.VoiceExpectation, acID, amount string) bool {
	for _, e := range exps {
		if e.Source != "TRANSCRIPT" || e.ACID != acID {
			continue
		}
		if s, ok := expectedString(e); ok && strings.Contains(s, amount) {
			return true
		}
	}
	return false
}
